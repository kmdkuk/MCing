package controller

import (
	"context"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("Sleeping condition in the status", func() {
	const namespace = "test-sleeping"

	ctx := context.Background()
	runMinecraftController(namespace, GatewayConfig{}) //nolint:exhaustruct_v5 // mc-router disabled

	It("should be initialized, and then left to the periodic sync", func() {
		get := func(g Gomega, mc *mcingv1alpha1.Minecraft, condType string) *metav1.Condition {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), mc)).To(Succeed())
			cond := meta.FindStatusCondition(mc.Status.Conditions, condType)
			g.Expect(cond).NotTo(BeNil())
			return cond
		}

		// Given: a Minecraft resource without a Pod
		mc := makeMinecraft("sleeping", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		// Then: the state is unknown
		Eventually(func(g Gomega) {
			cond := get(g, mc, mcingv1alpha1.ConditionSleeping)
			g.Expect(cond.Status).To(Equal(metav1.ConditionUnknown))
			g.Expect(cond.Reason).To(Equal(mcingv1alpha1.SleepingReasonAgentUnavailable))
		}).Should(Succeed())

		// Given: the Pod exists, and the periodic sync has written that the server sleeps
		pod := &corev1.Pod{}
		pod.Namespace = namespace
		pod.Name = mc.PodName()
		pod.Labels = labelSet(mc, constants.AppComponentServer)
		pod.Spec.Containers = []corev1.Container{{Name: constants.MinecraftContainerName, Image: "dummy"}}
		Expect(k8sClient.Create(ctx, pod)).To(Succeed())
		DeferCleanup(func() {
			Expect(k8sClient.Delete(ctx, pod, client.GracePeriodSeconds(0))).To(Succeed())
		})
		Eventually(func(g Gomega) {
			g.Expect(get(g, mc, mcingv1alpha1.ConditionReady).Reason).To(Equal(mcingv1alpha1.ReadyReasonPodStarting))
		}).Should(Succeed())
		var written metav1.Condition
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), mc)).To(Succeed())
			meta.SetStatusCondition(&mc.Status.Conditions, metav1.Condition{
				Type:               mcingv1alpha1.ConditionSleeping,
				Status:             metav1.ConditionTrue,
				Reason:             mcingv1alpha1.SleepingReasonAutoPaused,
				Message:            "written by the test",
				ObservedGeneration: mc.Generation,
			})
			g.Expect(k8sClient.Status().Update(ctx, mc)).To(Succeed())
			written = *meta.FindStatusCondition(mc.Status.Conditions, mcingv1alpha1.ConditionSleeping)
		}).Should(Succeed())

		// When: the controller reconciles a new generation
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), mc)).To(Succeed())
			mc.Spec.Ops = &mcingv1alpha1.Ops{Users: []string{"kmdkuk"}}
			g.Expect(k8sClient.Update(ctx, mc)).To(Succeed())
		}).Should(Succeed())
		Expect(mc.Generation).To(BeNumerically(">", written.ObservedGeneration))
		Eventually(func(g Gomega) {
			g.Expect(get(g, mc, mcingv1alpha1.ConditionReady).ObservedGeneration).To(Equal(mc.Generation))
		}).Should(Succeed())

		// Then: the condition is not touched, including its generation
		Expect(*get(Default, mc, mcingv1alpha1.ConditionSleeping)).To(Equal(written))
	})
})
