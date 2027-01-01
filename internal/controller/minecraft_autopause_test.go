package controller

import (
	"context"
	"fmt"
	"strconv"

	. "github.com/onsi/ginkgo/v2"      //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"         //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega/gstruct" //nolint:revive // dot imports for tests
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("Minecraft controller", func() {
	const namespace = "test-autopause"

	ctx := context.Background()
	runMinecraftController(namespace, GatewayConfig{}) //nolint:exhaustruct_v5 // mc-router disabled

	It("should enable auto-pause configurations", func() {
		By("creating ConfigMap with custom port")
		cm := &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "autopause-config",
				Namespace: namespace,
			},
			Data: map[string]string{
				"server-port": "12345", // This property setting is ignored.
				"motd":        "AutoPause Test",
			},
		}
		Expect(k8sClient.Create(ctx, cm)).To(Succeed())

		By("deploying Minecraft resource with AutoPause enabled")
		mc := makeMinecraft("autopause-test", namespace)
		mc.Spec.ServerPropertiesConfigMapName = &cm.Name
		mc.Spec.AutoPause = mcingv1alpha1.AutoPause{
			TimeoutSeconds: 600,
		}
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		By("getting the created StatefulSet")
		s := new(appsv1.StatefulSet)
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Name: mc.PrefixedName(), Namespace: namespace}, s)
		}).Should(Succeed())

		// Verify ConfigMap content for lazymc.toml
		generatedCm := &corev1.ConfigMap{}
		Eventually(func() error {
			return k8sClient.Get(
				ctx,
				types.NamespacedName{Namespace: mc.Namespace, Name: mc.PrefixedName()},
				generatedCm,
			)
		}).Should(Succeed())
		val, ok := generatedCm.Data[constants.LazymcConfigName]
		Expect(ok).To(BeTrue())
		Expect(val).To(ContainSubstring(fmt.Sprintf("address = \"0.0.0.0:%d\"", constants.ServerPort)))
		Expect(val).To(ContainSubstring(fmt.Sprintf("address = \"127.0.0.1:%d\"", constants.InternalServerPort)))
		Expect(val).To(ContainSubstring("sleep_after = 600"))

		// Verify Main Container Command
		Expect(s.Spec.Template.Spec.Containers[0].Command).To(
			Equal([]string{"/mcing-tools/mcing-agent", "run-lazymc", "--", "/opt/lazymc/lazymc"}),
		)
		Expect(s.Spec.Template.Spec.Containers[0].Args).To(
			Equal([]string{"--config", "/opt/lazymc/lazymc.toml"}),
		)
		Expect(s.Spec.Template.Spec.Containers[0].Env).To(ContainElement(corev1.EnvVar{
			Name:  constants.ServerPortEnvName,
			Value: strconv.Itoa(int(constants.InternalServerPort)),
		}))

		Expect(s.Spec.Template.Spec.Containers[0].Lifecycle.PreStop.Exec.Command).To(
			Equal([]string{"/mcing-tools/mcing-agent", "client", "stop", "--ignore-unavailable"}),
		)
		Expect(s.Spec.Template.Spec.Containers[1].Args).To(ContainElement("--auto-pause"))

		// Verify Probes use tcpSocket
		Expect(s.Spec.Template.Spec.Containers[0].LivenessProbe.TCPSocket).NotTo(BeNil())
		Expect(
			s.Spec.Template.Spec.Containers[0].LivenessProbe.TCPSocket.Port.IntVal,
		).To(Equal(constants.ServerPort))
		Expect(s.Spec.Template.Spec.Containers[0].ReadinessProbe.TCPSocket).NotTo(BeNil())
		Expect(
			s.Spec.Template.Spec.Containers[0].ReadinessProbe.TCPSocket.Port.IntVal,
		).To(Equal(constants.ServerPort))
		Expect(s.Spec.Template.Spec.Containers[0].StartupProbe.TCPSocket).NotTo(BeNil())
		Expect(
			s.Spec.Template.Spec.Containers[0].StartupProbe.TCPSocket.Port.IntVal,
		).To(Equal(constants.ServerPort))

		// Verify ConfigMap override
		generatedCm = &corev1.ConfigMap{}
		Eventually(func() error {
			return k8sClient.Get(
				ctx,
				types.NamespacedName{Namespace: mc.Namespace, Name: mc.PrefixedName()},
				generatedCm,
			)
		}).Should(Succeed())
		val, ok = generatedCm.Data[constants.ServerPropsName]
		Expect(ok).To(BeTrue())
		Expect(val).To(ContainSubstring(fmt.Sprintf("server-port=%d", constants.InternalServerPort)))
		Expect(val).To(ContainSubstring("motd=AutoPause Test"))
	})

	It("should disable auto-pause configurations", func() {
		By("deploying Minecraft resource with AutoPause disabled")
		mc := makeMinecraft("no-autopause-test", namespace)
		mc.Spec.AutoPause = mcingv1alpha1.AutoPause{
			Enabled:        new(false),
			TimeoutSeconds: 600,
		}
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		By("getting the created StatefulSet")
		s := new(appsv1.StatefulSet)
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Name: mc.PrefixedName(), Namespace: namespace}, s)
		}).Should(Succeed())

		// Verify ConfigMap content for lazymc.toml
		generatedCm := &corev1.ConfigMap{}
		Eventually(func(g Gomega) {
			err := k8sClient.Get(
				ctx,
				types.NamespacedName{Namespace: mc.Namespace, Name: mc.PrefixedName()},
				generatedCm,
			)
			g.Expect(err).NotTo(HaveOccurred())
			_, ok := generatedCm.Data[constants.LazymcConfigName]
			g.Expect(ok).To(BeFalse(), fmt.Sprintf("lazymc.toml found in %s", generatedCm.Name))
		}).Should(Succeed())

		// Verify Main Container Command what don't use lazymc
		Expect(s.Spec.Template.Spec.Containers[0].Command).To(BeEmpty())
		Expect(s.Spec.Template.Spec.Containers[0].Args).To(BeEmpty())
		Expect(s.Spec.Template.Spec.Containers[1].Args).NotTo(ContainElement("--auto-pause"))
		Expect(s.Spec.Template.Spec.Containers[0].Env).NotTo(ContainElement(MatchFields(IgnoreExtras, Fields{
			"Name": Equal(constants.ServerPortEnvName),
		})))

		// Verify Probes use mc-health
		Expect(s.Spec.Template.Spec.Containers[0].LivenessProbe.Exec).To(PointTo(MatchFields(IgnoreExtras, Fields{
			"Command": Equal([]string{"mc-health"}),
		})))
		Expect(s.Spec.Template.Spec.Containers[0].ReadinessProbe.Exec).To(PointTo(MatchFields(IgnoreExtras, Fields{
			"Command": Equal([]string{"mc-health"}),
		})))
		Expect(s.Spec.Template.Spec.Containers[0].StartupProbe.Exec).To(PointTo(MatchFields(IgnoreExtras, Fields{
			"Command": Equal([]string{"mc-health"}),
		})))
	})

	It("should override existing SERVER_PORT when auto-pause is enabled", func() {
		// Given: A Minecraft resource with AutoPause enabled and a user-specified SERVER_PORT env var
		mc := makeMinecraft("autopause-override-port", namespace)
		mc.Spec.PodTemplate.Spec.Containers[0].Env = append(
			mc.Spec.PodTemplate.Spec.Containers[0].Env,
			corev1.EnvVar{
				Name:  constants.ServerPortEnvName,
				Value: strconv.Itoa(int(constants.ServerPort)),
			},
		)

		// When: The Minecraft resource is created and reconciled
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		// Then: The StatefulSet minecraft container has a single SERVER_PORT env var set to InternalServerPort
		s := new(appsv1.StatefulSet)
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Name: mc.PrefixedName(), Namespace: namespace}, s)
		}).Should(Succeed())

		var serverPortEnvs []corev1.EnvVar
		for _, env := range s.Spec.Template.Spec.Containers[0].Env {
			if env.Name == constants.ServerPortEnvName {
				serverPortEnvs = append(serverPortEnvs, env)
			}
		}
		Expect(serverPortEnvs).To(Equal([]corev1.EnvVar{
			{
				Name:  constants.ServerPortEnvName,
				Value: strconv.Itoa(int(constants.InternalServerPort)),
			},
		}))
	})
})
