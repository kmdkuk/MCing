package controller

import (
	"context"
	"fmt"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("Minecraft controller with mc-router", func() {
	const (
		mcRouterNamespace = "test-mcrouter"
		defaultDomain     = "minecraft.local"
	)

	ctx := context.Background()
	runMinecraftController(mcRouterNamespace, GatewayConfig{
		Enabled:           true,
		DefaultDomain:     defaultDomain,
		Namespace:         "test-mcrouter-gateway",
		ServiceAccount:    "mc-router",
		ServiceType:       corev1.ServiceTypeLoadBalancer,
		Image:             "itzg/mc-router:latest",
		ReconcileInterval: 3 * time.Minute,
	})

	It("should add mc-router annotation to service", func() {
		mc := makeMinecraft("mc-router-test", mcRouterNamespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		svc := &corev1.Service{}
		Eventually(func(g Gomega) {
			err := k8sClient.Get(ctx, types.NamespacedName{
				Name:      mc.PrefixedName(),
				Namespace: mcRouterNamespace,
			}, svc)
			g.Expect(err).ShouldNot(HaveOccurred())
			g.Expect(svc.Annotations).To(HaveKeyWithValue(
				constants.MCRouterAnnotation,
				fmt.Sprintf("%s.%s.%s", mc.Name, mcRouterNamespace, defaultDomain),
			))
		}).Should(Succeed())
	})

	It("should force service type to ClusterIP when mc-router is enabled", func() {
		mc := makeMinecraft("mc-router-clusterip", mcRouterNamespace)
		// Try to set LoadBalancer type via ServiceTemplate
		mc.Spec.ServiceTemplate = &mcingv1alpha1.ServiceTemplate{
			Spec: &corev1.ServiceSpec{
				Type: corev1.ServiceTypeLoadBalancer,
			},
		}
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		svc := &corev1.Service{}
		Eventually(func(g Gomega) {
			err := k8sClient.Get(ctx, types.NamespacedName{
				Name:      mc.PrefixedName(),
				Namespace: mcRouterNamespace,
			}, svc)
			g.Expect(err).ShouldNot(HaveOccurred())
			// Service should be ClusterIP despite template specifying LoadBalancer
			g.Expect(svc.Spec.Type).To(Equal(corev1.ServiceTypeClusterIP))
		}).Should(Succeed())
	})

	It("should clear NodePort when forcing ClusterIP", func() {
		mc := makeMinecraft("mc-router-nodeport", mcRouterNamespace)
		svc := &corev1.Service{
			ObjectMeta: metav1.ObjectMeta{
				Name:      mc.PrefixedName(),
				Namespace: mcRouterNamespace,
			},
			Spec: corev1.ServiceSpec{
				Type: corev1.ServiceTypeNodePort,
				Ports: []corev1.ServicePort{
					{
						Name:     constants.ServerPortName,
						Protocol: corev1.ProtocolTCP,
						Port:     constants.ServerPort,
						NodePort: 30001,
					},
					{
						Name:     constants.RconPortName,
						Protocol: corev1.ProtocolTCP,
						Port:     constants.RconPort,
						NodePort: 30002,
					},
				},
			},
		}
		Expect(k8sClient.Create(ctx, svc)).To(Succeed())
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		Eventually(func(g Gomega) {
			err := k8sClient.Get(ctx, types.NamespacedName{
				Name:      mc.PrefixedName(),
				Namespace: mcRouterNamespace,
			}, svc)
			g.Expect(err).ShouldNot(HaveOccurred())
			g.Expect(svc.Spec.Type).To(Equal(corev1.ServiceTypeClusterIP))
			for _, port := range svc.Spec.Ports {
				g.Expect(port.NodePort).To(BeZero())
			}
		}).Should(Succeed())
	})

	It("should use custom ExternalHostname when specified", func() {
		customHostname := "my-custom-server.example.com"
		mc := makeMinecraft("mc-router-custom", mcRouterNamespace)
		mc.Spec.ExternalHostname = &customHostname
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		svc := &corev1.Service{}
		Eventually(func(g Gomega) {
			err := k8sClient.Get(ctx, types.NamespacedName{
				Name:      mc.PrefixedName(),
				Namespace: mcRouterNamespace,
			}, svc)
			g.Expect(err).ShouldNot(HaveOccurred())
			g.Expect(svc.Annotations).To(HaveKeyWithValue(
				constants.MCRouterAnnotation,
				customHostname,
			))
		}).Should(Succeed())
	})

	It("should preserve other annotations from ServiceTemplate", func() {
		mc := makeMinecraft("mc-router-annotations", mcRouterNamespace)
		mc.Spec.ServiceTemplate = &mcingv1alpha1.ServiceTemplate{
			ObjectMeta: mcingv1alpha1.ObjectMeta{
				Annotations: map[string]string{
					"custom-annotation": "custom-value",
				},
			},
		}
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		svc := &corev1.Service{}
		Eventually(func(g Gomega) {
			err := k8sClient.Get(ctx, types.NamespacedName{
				Name:      mc.PrefixedName(),
				Namespace: mcRouterNamespace,
			}, svc)
			g.Expect(err).ShouldNot(HaveOccurred())
			// Should have both mc-router annotation and custom annotation
			expectedFQDN := fmt.Sprintf("%s.%s.%s", mc.Name, mcRouterNamespace, defaultDomain)
			g.Expect(svc.Annotations).To(HaveKeyWithValue(constants.MCRouterAnnotation, expectedFQDN))
			g.Expect(svc.Annotations).To(HaveKeyWithValue("custom-annotation", "custom-value"))
		}).Should(Succeed())
	})

	It("should preserve ServiceTemplate.Spec settings with mc-router enabled", func() {
		mc := makeMinecraft("mc-router-spec", mcRouterNamespace)
		mc.Spec.ServiceTemplate = &mcingv1alpha1.ServiceTemplate{
			Spec: &corev1.ServiceSpec{
				// Type should be overridden to ClusterIP, but other settings should be preserved
				Type:            corev1.ServiceTypeLoadBalancer,
				SessionAffinity: corev1.ServiceAffinityClientIP,
			},
		}
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		svc := &corev1.Service{}
		Eventually(func(g Gomega) {
			err := k8sClient.Get(ctx, types.NamespacedName{
				Name:      mc.PrefixedName(),
				Namespace: mcRouterNamespace,
			}, svc)
			g.Expect(err).ShouldNot(HaveOccurred())
			// Type should be forced to ClusterIP
			g.Expect(svc.Spec.Type).To(Equal(corev1.ServiceTypeClusterIP))
			// But other Spec settings should be preserved
			g.Expect(svc.Spec.SessionAffinity).To(Equal(corev1.ServiceAffinityClientIP))
		}).Should(Succeed())
	})
})
