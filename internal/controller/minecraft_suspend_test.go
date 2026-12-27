package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = DescribeTable(
	"suspendedCondition",
	func(suspend, podExists bool, wantStatus metav1.ConditionStatus, wantReason string, wantReplicas int32) {
		// Given: a Minecraft resource with spec.suspend set
		mc := makeMinecraft("test", "default")
		mc.Generation = 3
		mc.Spec.Suspend = suspend

		// When: the condition and the replicas are computed
		cond := suspendedCondition(mc, podExists)

		// Then: they follow spec.suspend
		Expect(cond.Type).To(Equal(mcingv1alpha1.ConditionSuspended))
		Expect(cond.Status).To(Equal(wantStatus))
		Expect(cond.Reason).To(Equal(wantReason))
		Expect(cond.ObservedGeneration).To(Equal(int64(3)))
		Expect(desiredReplicas(mc, nil)).To(Equal(wantReplicas))
	},
	Entry(
		"not suspended, pod exists",
		false,
		true,
		metav1.ConditionFalse,
		mcingv1alpha1.SuspendedReasonNotSuspended,
		int32(1),
	),
	Entry(
		"not suspended, no pod",
		false,
		false,
		metav1.ConditionFalse,
		mcingv1alpha1.SuspendedReasonNotSuspended,
		int32(1),
	),
	Entry(
		"suspended by spec, pod exists",
		true,
		true,
		metav1.ConditionFalse,
		mcingv1alpha1.SuspendedReasonSuspending,
		int32(0),
	),
	Entry(
		"suspended by spec, no pod",
		true,
		false,
		metav1.ConditionTrue,
		mcingv1alpha1.SuspendedReasonManual,
		int32(0),
	),
)

var _ = Describe("Minecraft suspend", func() {
	const namespace = "test-suspend"

	ctx := context.Background()
	mockMgr := runMinecraftController(namespace, GatewayConfig{}) //nolint:exhaustruct_v5 // mc-router disabled

	getReplicas := func(mc *mcingv1alpha1.Minecraft) func() (int32, error) {
		return func() (int32, error) {
			sts := &appsv1.StatefulSet{}
			key := client.ObjectKey{Namespace: namespace, Name: mc.PrefixedName()}
			if err := k8sClient.Get(ctx, key, sts); err != nil {
				return -1, err
			}
			return *sts.Spec.Replicas, nil
		}
	}
	getCondition := func(mc *mcingv1alpha1.Minecraft) func() *metav1.Condition {
		return func() *metav1.Condition {
			got := &mcingv1alpha1.Minecraft{}
			if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), got); err != nil {
				return nil
			}
			return meta.FindStatusCondition(got.Status.Conditions, mcingv1alpha1.ConditionSuspended)
		}
	}
	setSuspend := func(mc *mcingv1alpha1.Minecraft, suspend bool) {
		GinkgoHelper()
		got := &mcingv1alpha1.Minecraft{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), got)).To(Succeed())
		base := got.DeepCopy()
		got.Spec.Suspend = suspend
		Expect(k8sClient.Patch(ctx, got, client.MergeFrom(base))).To(Succeed())
	}

	// createPod creates the Pod of mc with the labels by which the Pod watch finds mc.
	createPod := func(mc *mcingv1alpha1.Minecraft) *corev1.Pod {
		GinkgoHelper()
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Namespace: namespace,
				Name:      mc.PodName(),
				Labels:    labelSet(mc, constants.AppComponentServer),
			},
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{{Name: "minecraft", Image: "dummy"}},
			},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		DeferCleanup(func() error {
			return client.IgnoreNotFound(k8sClient.Delete(ctx, pod))
		})
		return pod
	}

	It("should run the server when spec.suspend is not set", func() {
		// Given: a Minecraft resource without spec.suspend
		mc := makeMinecraft("default", namespace)

		// When: it is created
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		// Then: the field defaults to false, the server runs and the condition is False
		got := &mcingv1alpha1.Minecraft{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), got)).To(Succeed())
		Expect(got.Spec.Suspend).To(BeFalse())
		Eventually(getReplicas(mc)).Should(Equal(int32(1)))
		Eventually(getCondition(mc)).Should(And(
			Not(BeNil()),
			HaveField("Status", metav1.ConditionFalse),
			HaveField("Reason", mcingv1alpha1.SuspendedReasonNotSuspended),
		))
		Eventually(func() bool { return mockMgr.has(client.ObjectKeyFromObject(mc)) }).Should(BeTrue())
	})

	It("should create a suspended server with zero replicas", func() {
		// Given: a Minecraft resource with spec.suspend true
		mc := makeMinecraft("suspended", namespace)
		mc.Spec.Suspend = true

		// When: it is created
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		// Then: the StatefulSet has no replicas, the condition is True with reason Manual and no sync runs
		Eventually(getReplicas(mc)).Should(Equal(int32(0)))
		Eventually(getCondition(mc)).Should(And(
			Not(BeNil()),
			HaveField("Status", metav1.ConditionTrue),
			HaveField("Reason", mcingv1alpha1.SuspendedReasonManual),
		))
		Consistently(func() bool { return mockMgr.has(client.ObjectKeyFromObject(mc)) }, "2s").Should(BeFalse())
	})

	It("should suspend and resume a running server", func() {
		// Given: a running server
		mc := makeMinecraft("toggle", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		Eventually(getReplicas(mc)).Should(Equal(int32(1)))
		Eventually(func() bool { return mockMgr.has(client.ObjectKeyFromObject(mc)) }).Should(BeTrue())

		// Given: the Pod of the server exists
		pod := createPod(mc)

		// When: spec.suspend is set to true
		setSuspend(mc, true)

		// Then: the server is scaled down, the condition stays Suspending while the Pod exists and the sync stops
		Eventually(getReplicas(mc)).Should(Equal(int32(0)))
		Eventually(getCondition(mc)).Should(And(
			Not(BeNil()),
			HaveField("Status", metav1.ConditionFalse),
			HaveField("Reason", mcingv1alpha1.SuspendedReasonSuspending),
		))
		Consistently(getCondition(mc), "2s").Should(HaveField("Reason", mcingv1alpha1.SuspendedReasonSuspending))
		Eventually(func() bool { return mockMgr.has(client.ObjectKeyFromObject(mc)) }).Should(BeFalse())

		// When: the Pod is gone
		Expect(k8sClient.Delete(ctx, pod)).To(Succeed())

		// Then: the condition becomes True
		Eventually(getCondition(mc)).Should(And(
			Not(BeNil()),
			HaveField("Status", metav1.ConditionTrue),
			HaveField("Reason", mcingv1alpha1.SuspendedReasonManual),
		))

		// When: spec.suspend is set back to false
		setSuspend(mc, false)

		// Then: the server is scaled up and the sync starts again
		Eventually(getReplicas(mc)).Should(Equal(int32(1)))
		Eventually(getCondition(mc)).Should(And(
			Not(BeNil()),
			HaveField("Status", metav1.ConditionFalse),
			HaveField("Reason", mcingv1alpha1.SuspendedReasonNotSuspended),
		))
		Eventually(func() bool { return mockMgr.has(client.ObjectKeyFromObject(mc)) }).Should(BeTrue())
	})

	It("should resume a server while its Pod is stopping", func() {
		// Given: a running server that is asked to suspend while its Pod still exists
		mc := makeMinecraft("resume-stopping", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		Eventually(getReplicas(mc)).Should(Equal(int32(1)))
		Eventually(func() bool { return mockMgr.has(client.ObjectKeyFromObject(mc)) }).Should(BeTrue())
		createPod(mc)
		setSuspend(mc, true)
		Eventually(getCondition(mc)).Should(And(
			Not(BeNil()),
			HaveField("Reason", mcingv1alpha1.SuspendedReasonSuspending),
		))
		Eventually(func() bool { return mockMgr.has(client.ObjectKeyFromObject(mc)) }).Should(BeFalse())

		// When: spec.suspend is set back to false
		setSuspend(mc, false)

		// Then: the condition is False with reason NotSuspended, the server is scaled up and the sync runs
		Eventually(getCondition(mc)).Should(And(
			Not(BeNil()),
			HaveField("Status", metav1.ConditionFalse),
			HaveField("Reason", mcingv1alpha1.SuspendedReasonNotSuspended),
		))
		Eventually(getReplicas(mc)).Should(Equal(int32(1)))
		Eventually(func() bool { return mockMgr.has(client.ObjectKeyFromObject(mc)) }).Should(BeTrue())
	})

	It("should scale a StatefulSet changed by hand back to zero", func() {
		// Given: a suspended server
		mc := makeMinecraft("drift", namespace)
		mc.Spec.Suspend = true
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		Eventually(getReplicas(mc)).Should(Equal(int32(0)))

		// When: someone scales the StatefulSet up directly
		sts := &appsv1.StatefulSet{}
		Expect(k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: mc.PrefixedName()}, sts)).To(Succeed())
		base := sts.DeepCopy()
		sts.Spec.Replicas = new(int32(1))
		Expect(k8sClient.Patch(ctx, sts, client.MergeFrom(base))).To(Succeed())

		// Then: the controller restores zero replicas
		Eventually(getReplicas(mc)).Should(Equal(int32(0)))
	})
})
