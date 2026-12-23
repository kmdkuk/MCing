package controller

import (
	"context"
	"time"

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

const (
	testRestartRequest = "2026-12-24T01:02:03Z"
	testOlderRequest   = "2026-12-23T01:02:03Z"
)

func restartRequestTime(value string) *metav1.Time {
	GinkgoHelper()
	t, err := time.Parse(time.RFC3339, value)
	Expect(err).NotTo(HaveOccurred())
	return new(metav1.NewTime(t))
}

func requestedPod(value string) *corev1.Pod {
	pod := &corev1.Pod{}
	pod.Annotations = map[string]string{constants.AnnotationRestartRequestedAt: value}
	return pod
}

var _ = DescribeTable(
	"restartPending",
	func(request string, pod *corev1.Pod, want bool) {
		// Given: a Minecraft resource with the restart request and its Pod
		mc := makeMinecraft("test", "default")
		if request != "" {
			mc.Spec.RestartRequestedAt = restartRequestTime(request)
		}

		// When: restartPending is called
		got := restartPending(mc, pod)

		// Then: it matches the expectation
		Expect(got).To(Equal(want))
	},
	Entry("no request", "", &corev1.Pod{}, false),
	Entry("no Pod", testRestartRequest, nil, false),
	Entry("Pod without the annotation", testRestartRequest, &corev1.Pod{}, true),
	Entry("Pod with another value", testRestartRequest, requestedPod(testOlderRequest), true),
	Entry("Pod with the same value", testRestartRequest, requestedPod(testRestartRequest), false),
	Entry("same instant in another time zone", "2026-12-24T10:02:03+09:00", requestedPod(testRestartRequest), false),
	Entry("request removed", "", requestedPod(testRestartRequest), false),
)

var _ = DescribeTable(
	"desiredReplicas",
	func(suspend bool, pod *corev1.Pod, want int32) {
		// Given: a Minecraft resource with a restart request
		mc := makeMinecraft("test", "default")
		mc.Spec.Suspend = suspend
		mc.Spec.RestartRequestedAt = restartRequestTime(testRestartRequest)

		// When: the replicas are computed
		got := desiredReplicas(mc, pod)

		// Then: they match the expectation
		Expect(got).To(Equal(want))
	},
	Entry("suspended and pending", true, &corev1.Pod{}, int32(0)),
	Entry("pending", false, &corev1.Pod{}, int32(0)),
	Entry("not pending", false, requestedPod(testRestartRequest), int32(1)),
)

var _ = Describe("Minecraft restart", func() {
	const namespace = "test-restart"

	ctx := context.Background()
	runMinecraftController(namespace, GatewayConfig{}) //nolint:exhaustruct_v5 // mc-router disabled

	getStatefulSet := func(mc *mcingv1alpha1.Minecraft) (*appsv1.StatefulSet, error) {
		sts := &appsv1.StatefulSet{}
		err := k8sClient.Get(ctx, client.ObjectKey{Namespace: namespace, Name: mc.PrefixedName()}, sts)
		return sts, err
	}
	getReplicas := func(mc *mcingv1alpha1.Minecraft) func() (int32, error) {
		return func() (int32, error) {
			sts, err := getStatefulSet(mc)
			if err != nil {
				return -1, err
			}
			return *sts.Spec.Replicas, nil
		}
	}
	getTemplateAnnotations := func(mc *mcingv1alpha1.Minecraft) func() (map[string]string, error) {
		return func() (map[string]string, error) {
			sts, err := getStatefulSet(mc)
			if err != nil {
				return nil, err
			}
			return sts.Spec.Template.Annotations, nil
		}
	}
	getCondition := func(mc *mcingv1alpha1.Minecraft, conditionType string) func() *metav1.Condition {
		return func() *metav1.Condition {
			got := &mcingv1alpha1.Minecraft{}
			if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), got); err != nil {
				return nil
			}
			return meta.FindStatusCondition(got.Status.Conditions, conditionType)
		}
	}
	patchSpec := func(mc *mcingv1alpha1.Minecraft, mutate func(*mcingv1alpha1.MinecraftSpec)) {
		GinkgoHelper()
		got := &mcingv1alpha1.Minecraft{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), got)).To(Succeed())
		base := got.DeepCopy()
		mutate(&got.Spec)
		Expect(k8sClient.Patch(ctx, got, client.MergeFrom(base))).To(Succeed())
	}
	requestRestart := func(mc *mcingv1alpha1.Minecraft) {
		GinkgoHelper()
		patchSpec(mc, func(spec *mcingv1alpha1.MinecraftSpec) {
			spec.RestartRequestedAt = restartRequestTime(testRestartRequest)
		})
	}
	// createPod creates the Pod of mc with the labels by which the Pod watch finds mc.
	createPod := func(mc *mcingv1alpha1.Minecraft, annotations map[string]string) *corev1.Pod {
		GinkgoHelper()
		pod := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{
				Namespace:   namespace,
				Name:        mc.PodName(),
				Labels:      labelSet(mc, constants.AppComponentServer),
				Annotations: annotations,
			},
			Spec: corev1.PodSpec{
				Containers: []corev1.Container{{Name: "minecraft", Image: "dummy"}},
			},
		}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		DeferCleanup(func() error {
			return client.IgnoreNotFound(k8sClient.Delete(ctx, pod, client.GracePeriodSeconds(0)))
		})
		return pod
	}
	requestAnnotations := map[string]string{constants.AnnotationRestartRequestedAt: testRestartRequest}

	It("should restart a running server", func() {
		// Given: a running server whose Pod started without a request
		mc := makeMinecraft("running", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		Eventually(getReplicas(mc)).Should(Equal(int32(1)))
		pod := createPod(mc, nil)

		// When: a restart is requested
		requestRestart(mc)

		// Then: the server is scaled down, the template records the request and Ready is Restarting
		Eventually(getReplicas(mc)).Should(Equal(int32(0)))
		Eventually(getTemplateAnnotations(mc)).Should(
			HaveKeyWithValue(constants.AnnotationRestartRequestedAt, testRestartRequest))
		Eventually(getCondition(mc, mcingv1alpha1.ConditionReady)).Should(And(
			Not(BeNil()),
			HaveField("Status", metav1.ConditionFalse),
			HaveField("Reason", mcingv1alpha1.ReadyReasonRestarting),
		))
		Expect(getCondition(mc, mcingv1alpha1.ConditionSuspended)()).To(And(
			Not(BeNil()),
			HaveField("Status", metav1.ConditionFalse),
			HaveField("Reason", mcingv1alpha1.SuspendedReasonNotSuspended),
		))

		// When: the Pod is gone
		Expect(k8sClient.Delete(ctx, pod, client.GracePeriodSeconds(0))).To(Succeed())

		// Then: the server is scaled up
		Eventually(getReplicas(mc)).Should(Equal(int32(1)))

		// When: the Pod starts with the request
		createPod(mc, requestAnnotations)

		// Then: the controller sees the new Pod, and the server keeps running
		Eventually(getCondition(mc, mcingv1alpha1.ConditionReady)).Should(And(
			Not(BeNil()),
			HaveField("Reason", mcingv1alpha1.ReadyReasonPodStarting),
		))
		Consistently(getReplicas(mc), "2s").Should(Equal(int32(1)))
	})

	It("should apply a request made while suspended when resumed", func() {
		// Given: a suspended server
		mc := makeMinecraft("suspended", namespace)
		mc.Spec.Suspend = true
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		Eventually(getReplicas(mc)).Should(Equal(int32(0)))

		// When: a restart is requested
		requestRestart(mc)

		// Then: the server stays stopped
		Eventually(getTemplateAnnotations(mc)).Should(
			HaveKeyWithValue(constants.AnnotationRestartRequestedAt, testRestartRequest))
		Consistently(getReplicas(mc), "2s").Should(Equal(int32(0)))

		// When: it is resumed and the Pod starts with the request
		patchSpec(mc, func(spec *mcingv1alpha1.MinecraftSpec) { spec.Suspend = false })
		Eventually(getReplicas(mc)).Should(Equal(int32(1)))
		createPod(mc, requestAnnotations)

		// Then: the server is not restarted again
		Consistently(getReplicas(mc), "2s").Should(Equal(int32(1)))
	})

	It("should not restart when the request is removed", func() {
		// Given: a server whose Pod started with a request
		mc := makeMinecraft("removed", namespace)
		mc.Spec.RestartRequestedAt = restartRequestTime(testRestartRequest)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		Eventually(getReplicas(mc)).Should(Equal(int32(1)))
		createPod(mc, requestAnnotations)
		Eventually(getCondition(mc, mcingv1alpha1.ConditionReady)).Should(And(
			Not(BeNil()),
			HaveField("Reason", mcingv1alpha1.ReadyReasonPodStarting),
		))

		// When: the field is removed and the controller has seen it
		patchSpec(mc, func(spec *mcingv1alpha1.MinecraftSpec) { spec.RestartRequestedAt = nil })
		got := &mcingv1alpha1.Minecraft{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), got)).To(Succeed())
		Eventually(getCondition(mc, mcingv1alpha1.ConditionReady)).Should(
			HaveField("ObservedGeneration", got.Generation))

		// Then: the server keeps running and the template keeps the annotation
		Consistently(getReplicas(mc), "2s").Should(Equal(int32(1)))
		Expect(getTemplateAnnotations(mc)()).To(
			HaveKeyWithValue(constants.AnnotationRestartRequestedAt, testRestartRequest))
	})
})
