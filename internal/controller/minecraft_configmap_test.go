package controller

import (
	"context"
	"strings"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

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
})
