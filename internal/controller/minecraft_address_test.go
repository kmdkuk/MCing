package controller

import (
	"context"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	"github.com/kmdkuk/mcing/pkg/constants"
)

// addressService returns a Service with one port, exposed to the ingress points.
func addressService(
	svcType corev1.ServiceType,
	port corev1.ServicePort,
	ingress ...corev1.LoadBalancerIngress,
) *corev1.Service {
	svc := &corev1.Service{}
	svc.Spec.Type = svcType
	svc.Spec.Ports = []corev1.ServicePort{{Name: "other", Port: 1, NodePort: 30999}, port}
	svc.Status.LoadBalancer.Ingress = ingress
	return svc
}

var _ = Describe("serviceAddress", func() {
	port := corev1.ServicePort{Name: constants.ServerPortName, Port: constants.ServerPort, NodePort: 30001}

	DescribeTable("reading the address from the Service of a server",
		func(svc *corev1.Service, want *mcingv1alpha1.ServerAddress) {
			// When: the address is derived from the Service
			got := serviceAddress(svc)

			// Then: it matches the expectation
			Expect(got).To(Equal(want))
		},
		Entry(
			"LoadBalancer with a hostname",
			addressService(
				corev1.ServiceTypeLoadBalancer,
				port,
				corev1.LoadBalancerIngress{Hostname: "lb.example.com"},
			),
			&mcingv1alpha1.ServerAddress{
				Type: mcingv1alpha1.AddressTypeLoadBalancer, Host: "lb.example.com", Port: constants.ServerPort,
			},
		),
		Entry("LoadBalancer with an IP address",
			addressService(corev1.ServiceTypeLoadBalancer, port, corev1.LoadBalancerIngress{IP: "192.0.2.1"}),
			&mcingv1alpha1.ServerAddress{
				Type: mcingv1alpha1.AddressTypeLoadBalancer, Host: "192.0.2.1", Port: constants.ServerPort,
			}),
		Entry("LoadBalancer without an assigned address",
			addressService(corev1.ServiceTypeLoadBalancer, port), nil),
		Entry("NodePort leaves the host out",
			addressService(corev1.ServiceTypeNodePort, port),
			&mcingv1alpha1.ServerAddress{Type: mcingv1alpha1.AddressTypeNodePort, Host: "", Port: 30001}),
		Entry("NodePort without an assigned port",
			addressService(corev1.ServiceTypeNodePort,
				corev1.ServicePort{Name: constants.ServerPortName, Port: constants.ServerPort}), nil),
		Entry("ClusterIP", addressService(corev1.ServiceTypeClusterIP, port), nil),
		Entry("no server port",
			addressService(corev1.ServiceTypeNodePort,
				corev1.ServicePort{Name: constants.RconPortName, Port: constants.RconPort, NodePort: 30002}), nil),
	)
})

var _ = Describe("mcRouterAddress", func() {
	port := corev1.ServicePort{Name: constants.MCRouterPortName, Port: constants.MCRouterPort, NodePort: 30001}

	DescribeTable("reading the port from the Service of mc-router",
		func(svc *corev1.Service, want *mcingv1alpha1.ServerAddress) {
			// When: the address is derived from the hostname and the Service
			got := mcRouterAddress("test.example.com", svc)

			// Then: it matches the expectation
			Expect(got).To(Equal(want))
		},
		Entry("LoadBalancer, even before its address is assigned",
			addressService(corev1.ServiceTypeLoadBalancer, port),
			&mcingv1alpha1.ServerAddress{
				Type: mcingv1alpha1.AddressTypeMCRouter, Host: "test.example.com", Port: constants.MCRouterPort,
			}),
		Entry("NodePort",
			addressService(corev1.ServiceTypeNodePort, port),
			&mcingv1alpha1.ServerAddress{
				Type: mcingv1alpha1.AddressTypeMCRouter, Host: "test.example.com", Port: 30001,
			}),
		Entry("NodePort without an assigned port",
			addressService(corev1.ServiceTypeNodePort,
				corev1.ServicePort{Name: constants.MCRouterPortName, Port: constants.MCRouterPort}), nil),
	)
})

// expectAddress waits until the status of mc has the address.
func expectAddress(ctx context.Context, mc *mcingv1alpha1.Minecraft, want *mcingv1alpha1.ServerAddress) {
	GinkgoHelper()

	Eventually(func(g Gomega) {
		got := &mcingv1alpha1.Minecraft{}
		g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), got)).To(Succeed())
		// The Ready condition is written together with the address, so it tells that the address was considered.
		g.Expect(meta.FindStatusCondition(got.Status.Conditions, mcingv1alpha1.ConditionReady)).NotTo(BeNil())
		g.Expect(got.Status.Address).To(Equal(want))
	}).Should(Succeed())
}

var _ = Describe("Address in the status without mc-router", func() {
	const namespace = "test-address"

	ctx := context.Background()
	runMinecraftController(namespace, GatewayConfig{}) //nolint:exhaustruct_v5 // mc-router disabled

	It("should follow the Service of the server", func() {
		// Given: a server with the default Service, which is reachable only in the cluster
		mc := makeMinecraft("address", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		// Then: there is no address
		expectAddress(ctx, mc, nil)

		// When: the Service becomes a NodePort
		setServiceType(ctx, mc, corev1.ServiceTypeNodePort)

		// Then: the address has the assigned port
		svc := &corev1.Service{}
		svcKey := types.NamespacedName{Namespace: namespace, Name: mc.PrefixedName()}
		var nodePort int32
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, svcKey, svc)).To(Succeed())
			nodePort = servicePort(svc, constants.ServerPortName)
			g.Expect(svc.Spec.Type).To(Equal(corev1.ServiceTypeNodePort))
			g.Expect(nodePort).NotTo(BeZero())
		}).Should(Succeed())
		expectAddress(ctx, mc, &mcingv1alpha1.ServerAddress{
			Type: mcingv1alpha1.AddressTypeNodePort, Host: "", Port: nodePort,
		})

		// When: the Service becomes a LoadBalancer that has no address yet
		setServiceType(ctx, mc, corev1.ServiceTypeLoadBalancer)

		// Then: the address is removed
		expectAddress(ctx, mc, nil)

		// When: the load balancer gets its address
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, svcKey, svc)).To(Succeed())
			g.Expect(svc.Spec.Type).To(Equal(corev1.ServiceTypeLoadBalancer))
			svc.Status.LoadBalancer.Ingress = []corev1.LoadBalancerIngress{{IP: "192.0.2.1"}}
			g.Expect(k8sClient.Status().Update(ctx, svc)).To(Succeed())
		}).Should(Succeed())

		// Then: the address has it
		expectAddress(ctx, mc, &mcingv1alpha1.ServerAddress{
			Type: mcingv1alpha1.AddressTypeLoadBalancer, Host: "192.0.2.1", Port: constants.ServerPort,
		})

		// When: the Service becomes a NodePort again
		setServiceType(ctx, mc, corev1.ServiceTypeNodePort)

		// Then: the host is removed
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), mc)).To(Succeed())
			g.Expect(mc.Status.Address).NotTo(BeNil())
			g.Expect(mc.Status.Address.Type).To(Equal(mcingv1alpha1.AddressTypeNodePort))
			g.Expect(mc.Status.Address.Host).To(BeEmpty())
		}).Should(Succeed())
	})
})

// setServiceType changes the type of the Service in the spec of mc.
func setServiceType(ctx context.Context, mc *mcingv1alpha1.Minecraft, svcType corev1.ServiceType) {
	GinkgoHelper()

	Eventually(func(g Gomega) {
		g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), mc)).To(Succeed())
		mc.Spec.ServiceTemplate = &mcingv1alpha1.ServiceTemplate{Spec: &corev1.ServiceSpec{Type: svcType}}
		g.Expect(k8sClient.Update(ctx, mc)).To(Succeed())
	}).Should(Succeed())
}

var _ = Describe("Address in the status with mc-router", func() {
	const (
		namespace        = "test-address-router"
		gatewayNamespace = "test-address-gateway"
	)

	ctx := context.Background()
	runMinecraftController(namespace, GatewayConfig{
		Enabled:           true,
		DefaultDomain:     "minecraft.local",
		Namespace:         gatewayNamespace,
		ServiceAccount:    "mc-router",
		ServiceType:       corev1.ServiceTypeNodePort,
		Image:             "itzg/mc-router:latest",
		ReconcileInterval: 3 * time.Minute,
	})

	It("should have the hostname of the server and the port of mc-router", func() {
		// Given: a server, while mc-router has no Service yet
		mc := makeMinecraft("address", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		expectAddress(ctx, mc, nil)

		// When: the Service of mc-router is created
		svc := &corev1.Service{}
		svc.Namespace = gatewayNamespace
		svc.Name = constants.MCRouterAppName
		svc.Spec.Type = corev1.ServiceTypeNodePort
		svc.Spec.Ports = []corev1.ServicePort{{Name: constants.MCRouterPortName, Port: constants.MCRouterPort}}
		Expect(k8sClient.Create(ctx, svc)).To(Succeed())

		// Then: the address has the default hostname and the node port
		want := &mcingv1alpha1.ServerAddress{
			Type: mcingv1alpha1.AddressTypeMCRouter,
			Host: "address." + namespace + ".minecraft.local",
			Port: svc.Spec.Ports[0].NodePort,
		}
		expectAddress(ctx, mc, want)

		// When: another hostname is set
		Eventually(func(g Gomega) {
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(mc), mc)).To(Succeed())
			mc.Spec.ExternalHostname = new("survival.example.com")
			g.Expect(k8sClient.Update(ctx, mc)).To(Succeed())
		}).Should(Succeed())

		// Then: the address has it
		want.Host = "survival.example.com"
		expectAddress(ctx, mc, want)

		// When: the Service of mc-router becomes a LoadBalancer
		svc.Spec.Type = corev1.ServiceTypeLoadBalancer
		Expect(k8sClient.Update(ctx, svc)).To(Succeed())

		// Then: the address has the port of the Service
		want.Port = constants.MCRouterPort
		expectAddress(ctx, mc, want)

		// When: the Service of mc-router is deleted
		Expect(k8sClient.Delete(ctx, svc)).To(Succeed())

		// Then: the address is removed
		expectAddress(ctx, mc, nil)
	})
})
