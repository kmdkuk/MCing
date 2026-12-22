package controller

import (
	"context"
	"fmt"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("Minecraft status", func() {
	const namespace = "test-status"

	ctx := context.Background()
	runMinecraftController(namespace, GatewayConfig{}) //nolint:exhaustruct_v5 // mc-router disabled

	// generatedConfigHash returns the hash of the ConfigMap that the controller generated.
	generatedConfigHash := func(mc *mcingv1alpha1.Minecraft) string {
		GinkgoHelper()
		cm := &corev1.ConfigMap{}
		Expect(k8sClient.Get(ctx, types.NamespacedName{Namespace: namespace, Name: mc.PrefixedName()}, cm)).
			To(Succeed())
		return config.HashConfigData(cm.Data)
	}

	// createPod creates the Pod of the server as the StatefulSet controller would, and reports
	// the state of mcing-init as the kubelet would. envtest runs neither of them.
	createPod := func(mc *mcingv1alpha1.Minecraft, initState corev1.ContainerState) {
		GinkgoHelper()
		pod := &corev1.Pod{}
		pod.Namespace = namespace
		pod.Name = mc.PodName()
		pod.Labels = map[string]string{
			constants.LabelAppInstance:  mc.Name,
			constants.LabelAppName:      constants.AppName,
			constants.LabelAppComponent: constants.AppComponentServer,
			constants.LabelAppCreatedBy: constants.ControllerName,
		}
		pod.Spec.Containers = []corev1.Container{{Name: constants.MinecraftContainerName, Image: "dummy"}}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())

		pod.Status.InitContainerStatuses = []corev1.ContainerStatus{{
			Name:  constants.InitContainerName,
			State: initState,
		}}
		Expect(k8sClient.Status().Update(ctx, pod)).To(Succeed())
	}

	// startPod creates the Pod with mcing-init finished and the given termination message.
	startPod := func(mc *mcingv1alpha1.Minecraft, message string) {
		GinkgoHelper()
		createPod(mc, corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{ExitCode: 0, Message: message},
		})
	}

	deletePod := func(mc *mcingv1alpha1.Minecraft) {
		GinkgoHelper()
		pod := &corev1.Pod{}
		pod.Namespace = namespace
		pod.Name = mc.PodName()
		Expect(k8sClient.Delete(ctx, pod, client.GracePeriodSeconds(0))).To(Succeed())
		Eventually(func() bool {
			err := k8sClient.Get(ctx, client.ObjectKeyFromObject(pod), pod)
			return err != nil
		}).Should(BeTrue())
	}

	expectCondition := func(mc *mcingv1alpha1.Minecraft, status metav1.ConditionStatus, reason string) {
		GinkgoHelper()
		Eventually(func() error {
			got := &mcingv1alpha1.Minecraft{}
			if err := k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), got); err != nil {
				return err
			}
			cond := meta.FindStatusCondition(got.Status.Conditions, mcingv1alpha1.ConditionRestartRequired)
			if cond == nil {
				return fmt.Errorf("condition %s is not set", mcingv1alpha1.ConditionRestartRequired)
			}
			if cond.Status != status || cond.Reason != reason {
				return fmt.Errorf("condition is %s/%s, want %s/%s", cond.Status, cond.Reason, status, reason)
			}
			if cond.ObservedGeneration != got.Generation {
				return fmt.Errorf("observedGeneration is %d, want %d", cond.ObservedGeneration, got.Generation)
			}
			return nil
		}).Should(Succeed())
	}

	AfterEach(func() {
		Expect(k8sClient.DeleteAllOf(ctx, &corev1.Pod{}, client.InNamespace(namespace),
			client.GracePeriodSeconds(0))).To(Succeed())
	})

	It("should report RestartRequired from the configuration the Pod started with", func() {
		// Given: a Minecraft resource whose server.properties comes from a user ConfigMap
		userCm := &corev1.ConfigMap{}
		userCm.Namespace = namespace
		userCm.Name = "restart-props"
		userCm.Data = map[string]string{"motd": "before"}
		Expect(k8sClient.Create(ctx, userCm)).To(Succeed())
		mc := makeMinecraft("restart", namespace)
		mc.Spec.ServerPropertiesConfigMapName = new(userCm.Name)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		By("checking the condition before the Pod exists")
		// Then: no restart is required, because the Pod will start with the current configuration
		expectCondition(mc, metav1.ConditionFalse, mcingv1alpha1.ReasonPodNotStarted)

		By("starting the Pod with the current configuration")
		// When: mcing-init records the hash of the current configuration
		startPod(mc, generatedConfigHash(mc))
		// Then: no restart is required
		expectCondition(mc, metav1.ConditionFalse, mcingv1alpha1.ReasonConfigUpToDate)

		By("changing the user ConfigMap")
		// When: server.properties changes after the Pod started
		oldHash := generatedConfigHash(mc)
		userCm.Data = map[string]string{"motd": "after"}
		Expect(k8sClient.Update(ctx, userCm)).To(Succeed())
		Eventually(func() string { return generatedConfigHash(mc) }).ShouldNot(Equal(oldHash))
		// Then: a restart is required
		expectCondition(mc, metav1.ConditionTrue, mcingv1alpha1.ReasonConfigChanged)

		By("restarting the Pod")
		// When: the Pod is recreated and mcing-init records the hash of the new configuration
		deletePod(mc)
		startPod(mc, generatedConfigHash(mc))
		// Then: no restart is required any more
		expectCondition(mc, metav1.ConditionFalse, mcingv1alpha1.ReasonConfigUpToDate)
	})

	It("should report Unknown when mcing-init did not record the hash", func() {
		// Given: a Minecraft resource
		mc := makeMinecraft("no-hash", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		expectCondition(mc, metav1.ConditionFalse, mcingv1alpha1.ReasonPodNotStarted)

		// When: the Pod started with an mcing-init that leaves no termination message
		startPod(mc, "")

		// Then: the controller cannot tell whether a restart is required
		expectCondition(mc, metav1.ConditionUnknown, mcingv1alpha1.ReasonConfigHashUnknown)
	})

	It("should not require a restart while mcing-init is running", func() {
		// Given: a Minecraft resource whose Pod has a stale hash
		mc := makeMinecraft("init-running", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		startPod(mc, "sha256:stale")
		expectCondition(mc, metav1.ConditionTrue, mcingv1alpha1.ReasonConfigChanged)

		// When: the Pod is recreated and mcing-init is running
		deletePod(mc)
		createPod(mc, corev1.ContainerState{Running: &corev1.ContainerStateRunning{}})

		// Then: mcing-init will copy the current configuration, so no restart is required
		expectCondition(mc, metav1.ConditionFalse, mcingv1alpha1.ReasonPodNotStarted)
	})
})

var _ = Describe("startedConfigHash", func() {
	DescribeTable("reading the termination message of mcing-init",
		func(statuses []corev1.ContainerStatus, wantHash string, wantOK bool) {
			// Given: a Pod with the init container statuses
			pod := &corev1.Pod{}
			pod.Status.InitContainerStatuses = statuses

			// When: the hash is read
			hash, ok := startedConfigHash(pod)

			// Then: it matches the expectation
			Expect(hash).To(Equal(wantHash))
			Expect(ok).To(Equal(wantOK))
		},
		Entry("no init container status", nil, "", false),
		Entry("another init container finished", []corev1.ContainerStatus{{
			Name:  "user-init",
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: "sha256:x"}},
		}}, "", false),
		Entry("mcing-init failed", []corev1.ContainerStatus{{
			Name: constants.InitContainerName,
			State: corev1.ContainerState{
				Terminated: &corev1.ContainerStateTerminated{ExitCode: 1, Message: "sha256:x"},
			},
		}}, "", false),
		Entry("mcing-init succeeded", []corev1.ContainerStatus{{
			Name:  constants.InitContainerName,
			State: corev1.ContainerState{Terminated: &corev1.ContainerStateTerminated{Message: "sha256:x\n"}},
		}}, "sha256:x", true),
	)
})
