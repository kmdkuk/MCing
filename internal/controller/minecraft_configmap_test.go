package controller

import (
	"context"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("Minecraft controller", func() {
	const namespace = "test-configmap"

	ctx := context.Background()
	runMinecraftController(namespace, GatewayConfig{}) //nolint:exhaustruct_v5 // mc-router disabled

	It("should update generated ConfigMap, when update specified ConfigMap", func() {
		By("deploying ConfigMap and Minecraft resource")
		testCmName := "test-configmap"
		cm := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      testCmName,
				Namespace: namespace,
			},
			Data: map[string]string{
				"motd":       "A vanila",
				"difficulty": "hard",
				"pvp":        "false",
			},
		}
		mc := makeMinecraft("test", namespace)
		mc.Spec.ServerPropertiesConfigMapName = &cm.Name
		Expect(k8sClient.Create(ctx, cm)).To(Succeed())
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		By("waiting for the generated ConfigMap to reflect the initial values")
		Eventually(func(g Gomega) {
			generatedCm := &corev1.ConfigMap{}
			g.Expect(k8sClient.Get(
				ctx,
				types.NamespacedName{Namespace: mc.Namespace, Name: mc.PrefixedName()},
				generatedCm,
			)).To(Succeed())
			props, err := config.ParseServerProps(strings.NewReader(generatedCm.Data[constants.ServerPropsName]))
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(props).To(HaveKeyWithValue("motd", "A vanila"))
			g.Expect(props).To(HaveKeyWithValue("difficulty", "hard"))
			g.Expect(props).To(HaveKeyWithValue("pvp", "false"))
		}).Should(Succeed())

		By("waiting for the StatefulSet so that the update is not picked up by the initial reconciliation")
		Eventually(func() error {
			return k8sClient.Get(
				ctx,
				types.NamespacedName{Namespace: mc.Namespace, Name: mc.PrefixedName()},
				&appsv1.StatefulSet{},
			)
		}).Should(Succeed())

		By("updating ConfigMap")
		cm.Data = map[string]string{
			"motd":       "updated",
			"difficulty": "easy",
			"pvp":        "true",
		}
		Expect(k8sClient.Update(ctx, cm)).To(Succeed())

		By("waiting for the generated ConfigMap to reflect the updated values")
		Eventually(func(g Gomega) {
			generatedCm := &corev1.ConfigMap{}
			g.Expect(k8sClient.Get(
				ctx,
				types.NamespacedName{Namespace: mc.Namespace, Name: mc.PrefixedName()},
				generatedCm,
			)).To(Succeed())
			props, err := config.ParseServerProps(strings.NewReader(generatedCm.Data[constants.ServerPropsName]))
			g.Expect(err).NotTo(HaveOccurred())
			g.Expect(props).To(HaveKeyWithValue("motd", "updated"))
			g.Expect(props).To(HaveKeyWithValue("difficulty", "easy"))
			g.Expect(props).To(HaveKeyWithValue("pvp", "true"))
		}).Should(Succeed())
	})

	It("should not generate ConfigMap until the ConfigMap in otherConfigMapName can be read", func() {
		By("deploying Minecraft resource that refers to a missing ConfigMap")
		otherCmName := "test-other-configmap"
		mc := makeMinecraft("test-other", namespace)
		mc.Spec.OtherConfigMapName = &otherCmName
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		By("checking that the generated ConfigMap is not created")
		key := types.NamespacedName{Namespace: mc.Namespace, Name: mc.PrefixedName()}
		Consistently(func(g Gomega) {
			err := k8sClient.Get(ctx, key, &corev1.ConfigMap{})
			g.Expect(apierrors.IsNotFound(err)).To(BeTrue(), "expected NotFound, got %v", err)
		}, 2*time.Second).Should(Succeed())

		By("deploying the ConfigMap in otherConfigMapName")
		otherCm := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      otherCmName,
				Namespace: namespace,
			},
			Data: map[string]string{
				constants.OpsName: `[{"name":"test"}]`,
			},
		}
		Expect(k8sClient.Create(ctx, otherCm)).To(Succeed())

		By("checking that the generated ConfigMap has the files after the retry")
		// The ConfigMap in otherConfigMapName is not watched, so this depends on the retry with backoff.
		Eventually(func(g Gomega) {
			cm := &corev1.ConfigMap{}
			g.Expect(k8sClient.Get(ctx, key, cm)).To(Succeed())
			g.Expect(cm.Data).To(HaveKeyWithValue(constants.OpsName, otherCm.Data[constants.OpsName]))
		}, 30*time.Second).Should(Succeed())

		By("deleting the ConfigMap in otherConfigMapName")
		Expect(k8sClient.Delete(ctx, otherCm)).To(Succeed())

		By("triggering a reconcile")
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), mc)).To(Succeed())
		// Patch without the resource version, because the controller may update the Minecraft at the same time.
		base := mc.DeepCopy()
		if mc.Annotations == nil {
			mc.Annotations = map[string]string{}
		}
		mc.Annotations["test"] = "trigger"
		Expect(k8sClient.Patch(ctx, mc, client.MergeFrom(base))).To(Succeed())

		By("checking that the generated ConfigMap keeps ops.json")
		Consistently(func(g Gomega) {
			cm := &corev1.ConfigMap{}
			g.Expect(k8sClient.Get(ctx, key, cm)).To(Succeed())
			g.Expect(cm.Data).To(HaveKeyWithValue(constants.OpsName, otherCm.Data[constants.OpsName]))
		}, 3*time.Second).Should(Succeed())
	})
})
