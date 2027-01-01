package controller

import (
	"context"
	"strings"

	. "github.com/onsi/ginkgo/v2"      //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"         //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega/gstruct" //nolint:revive // dot imports for tests
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/version"
)

var _ = Describe("Minecraft controller", func() {
	const namespace = "test-controller"

	ctx := context.Background()
	minecraftMgr := runMinecraftController(namespace, GatewayConfig{}) //nolint:exhaustruct_v5 // mc-router disabled

	It("should create and delete minecrafts", func() {
		By("deploying Minecraft resource")
		mc := makeMinecraft("test", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		By("getting the created StatefulSet")
		s := new(appsv1.StatefulSet)
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Name: mc.PrefixedName(), Namespace: namespace}, s)
		}).Should(Succeed())

		// labels
		Expect(s.Labels).To(MatchAllKeys(Keys{
			constants.LabelAppName:      Equal(constants.AppName),
			constants.LabelAppComponent: Equal(constants.AppComponentServer),
			constants.LabelAppInstance:  Equal(mc.Name),
			constants.LabelAppCreatedBy: Equal(constants.ControllerName),
		}))
		Expect(s.Spec.Selector.MatchLabels).To(MatchAllKeys(Keys{
			constants.LabelAppName:      Equal(constants.AppName),
			constants.LabelAppComponent: Equal(constants.AppComponentServer),
			constants.LabelAppInstance:  Equal(mc.Name),
			constants.LabelAppCreatedBy: Equal(constants.ControllerName),
		}))
		Expect(s.Spec.Template.Labels).To(MatchAllKeys(Keys{
			constants.LabelAppName:      Equal(constants.AppName),
			constants.LabelAppComponent: Equal(constants.AppComponentServer),
			constants.LabelAppInstance:  Equal(mc.Name),
			constants.LabelAppCreatedBy: Equal(constants.ControllerName),
		}))

		// statefulset/pod spec
		Expect(s.Spec.Replicas).To(PointTo(BeNumerically("==", 1)))
		Expect(s.Spec.Template.Spec.Containers).To(HaveLen(2))
		Expect(s.Spec.Template.Spec.Containers[0]).To(MatchFields(IgnoreExtras, Fields{
			"Name":  Equal(constants.MinecraftContainerName),
			"Image": Equal(constants.DefaultServerImage),
			"Ports": MatchAllElementsWithIndex(IndexIdentity, Elements{
				"0": MatchFields(IgnoreExtras, Fields{
					"Name":          Equal(constants.ServerPortName),
					"ContainerPort": Equal(constants.ServerPort),
					"Protocol":      Equal(corev1.ProtocolTCP),
				}),
				"1": MatchFields(IgnoreExtras, Fields{
					"Name":          Equal(constants.RconPortName),
					"ContainerPort": Equal(constants.RconPort),
					"Protocol":      Equal(corev1.ProtocolTCP),
				}),
			}),
			"VolumeMounts": MatchAllElementsWithIndex(IndexIdentity, Elements{
				"0": MatchFields(IgnoreExtras, Fields{
					"Name":      Equal(constants.DataVolumeName),
					"MountPath": Equal(constants.DataPath),
				}),
				"1": MatchFields(IgnoreExtras, Fields{
					"Name":      Equal(constants.ConfigVolumeName),
					"MountPath": Equal(constants.ConfigPath),
				}),
				"2": MatchFields(IgnoreExtras, Fields{
					"Name":      Equal(constants.ToolsVolumeName),
					"MountPath": Equal(constants.ToolsPath),
					"ReadOnly":  BeTrue(),
				}),
				"3": MatchFields(IgnoreExtras, Fields{
					"Name":      Equal(constants.LazymcVolumeName),
					"MountPath": Equal(constants.LazymcPath),
				}),
			}),
			"Lifecycle": PointTo(MatchFields(IgnoreExtras, Fields{
				"PreStop": PointTo(MatchFields(IgnoreExtras, Fields{
					"Exec": PointTo(MatchFields(IgnoreExtras, Fields{
						"Command": Equal([]string{
							"/mcing-tools/mcing-agent",
							"client",
							"stop",
							"--ignore-unavailable",
						}),
					})),
				})),
			})),
		}))
		Expect(s.Spec.Template.Spec.Containers[1]).To(MatchFields(IgnoreExtras, Fields{
			"Name":  Equal(constants.AgentContainerName),
			"Image": Equal("ghcr.io/kmdkuk/mcing-agent:" + strings.TrimPrefix(version.Version, "v")),
			"Ports": MatchAllElementsWithIndex(IndexIdentity, Elements{
				"0": MatchFields(IgnoreExtras, Fields{
					"Name":          Equal(constants.AgentPortName),
					"ContainerPort": Equal(constants.AgentPort),
					"Protocol":      Equal(corev1.ProtocolTCP),
				}),
			}),
			"VolumeMounts": MatchAllElementsWithIndex(IndexIdentity, Elements{
				"0": MatchFields(IgnoreExtras, Fields{
					"Name":      Equal(constants.DataVolumeName),
					"MountPath": Equal(constants.DataPath),
				}),
				"1": MatchFields(IgnoreExtras, Fields{
					"Name":      Equal(constants.ConfigVolumeName),
					"MountPath": Equal(constants.ConfigPath),
				}),
				"2": MatchFields(IgnoreExtras, Fields{
					"Name":      Equal(constants.AgentTLSVolumeName),
					"MountPath": Equal(constants.AgentTLSPath),
					"ReadOnly":  BeTrue(),
				}),
			}),
			"Args": Equal([]string{"--tls-cert-dir=" + constants.AgentTLSPath, "--auto-pause"}),
		}))
		Expect(s.Spec.Template.Spec.InitContainers).To(MatchAllElementsWithIndex(IndexIdentity, Elements{
			"0": MatchFields(IgnoreExtras, Fields{
				"Name": Equal(constants.InitContainerName),
			}),
			"1": MatchFields(IgnoreExtras, Fields{
				"Name":  Equal(constants.InstallToolsContainerName),
				"Image": Equal("ghcr.io/kmdkuk/mcing-agent:" + strings.TrimPrefix(version.Version, "v")),
				"Args":  Equal([]string{"install-tools", "--dest", constants.ToolsPath}),
				"VolumeMounts": MatchAllElementsWithIndex(IndexIdentity, Elements{
					"0": MatchFields(IgnoreExtras, Fields{
						"Name":      Equal(constants.ToolsVolumeName),
						"MountPath": Equal(constants.ToolsPath),
					}),
				}),
			}),
		}))
		Expect(s.Spec.Template.Spec.Volumes).To(ContainElement(MatchFields(IgnoreExtras, Fields{
			"Name": Equal(constants.ToolsVolumeName),
			"VolumeSource": MatchFields(IgnoreExtras, Fields{
				"EmptyDir": Not(BeNil()),
			}),
		})))
		Expect(s.Spec.Template.Spec.TerminationGracePeriodSeconds).To(PointTo(BeNumerically("==", 30)))
		Expect(s.Spec.Template.Spec.Volumes).To(ContainElement(MatchFields(IgnoreExtras, Fields{
			"Name": Equal(constants.AgentTLSVolumeName),
			"VolumeSource": MatchFields(IgnoreExtras, Fields{
				"Secret": PointTo(MatchFields(IgnoreExtras, Fields{
					"SecretName": Equal(mc.AgentTLSSecretName()),
				})),
			}),
		})))
		Expect(s.Spec.VolumeClaimTemplates).To(HaveLen(1))
		Expect(s.Spec.VolumeClaimTemplates[0].ObjectMeta.Name).To(Equal("minecraft-data"))
	})

	It("should stop syncing a Minecraft after it is deleted", func() {
		By("deploying Minecraft resource")
		mc := makeMinecraft("test-stop", namespace)
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		key := types.NamespacedName{Name: mc.Name, Namespace: namespace}

		By("waiting for the manager to track the resource")
		Eventually(func() bool {
			return minecraftMgr.has(key)
		}).Should(BeTrue())

		By("deleting Minecraft resource")
		Expect(k8sClient.Delete(ctx, mc)).To(Succeed())

		By("waiting for the manager to stop tracking the resource")
		Eventually(func() bool {
			return minecraftMgr.has(key)
		}).Should(BeFalse())
	})

	It("should stop syncing a Minecraft while it is being deleted", func() {
		By("deploying Minecraft resource with a finalizer that holds the deletion")
		mc := makeMinecraft("test-stop-finalizing", namespace)
		mc.Finalizers = []string{"test.mcing.kmdkuk.com/hold"}
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())
		key := types.NamespacedName{Name: mc.Name, Namespace: namespace}

		By("waiting for the manager to track the resource")
		Eventually(func() bool {
			return minecraftMgr.has(key)
		}).Should(BeTrue())

		By("deleting Minecraft resource")
		Expect(k8sClient.Delete(ctx, mc)).To(Succeed())

		By("waiting for the manager to stop tracking the resource while it still exists")
		Eventually(func() bool {
			return minecraftMgr.has(key)
		}).Should(BeFalse())
		Expect(k8sClient.Get(ctx, key, mc)).To(Succeed())
		Expect(mc.DeletionTimestamp).NotTo(BeNil())

		By("removing the finalizer")
		// Patch without the resource version, because the controller removes its own finalizer at the same time.
		base := mc.DeepCopy()
		mc.Finalizers = nil
		Expect(k8sClient.Patch(ctx, mc, client.MergeFrom(base))).To(Succeed())
	})

	It("should mount an existing PVC as the data volume", func() {
		// Given: a Minecraft resource that uses an existing claim
		mc := makeMinecraft("existing-pvc", namespace)
		mc.Spec.VolumeClaimTemplates = nil
		mc.Spec.ExistingDataClaimName = new("world-data")

		// When: it is created
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		// Then: the StatefulSet has no claim template and mounts the claim as minecraft-data
		s := new(appsv1.StatefulSet)
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Name: mc.PrefixedName(), Namespace: namespace}, s)
		}).Should(Succeed())
		Expect(s.Spec.VolumeClaimTemplates).To(BeEmpty())
		Expect(s.Spec.Template.Spec.Volumes).To(ContainElement(MatchFields(IgnoreExtras, Fields{
			"Name": Equal(constants.DataVolumeName),
			"VolumeSource": MatchFields(IgnoreExtras, Fields{
				"PersistentVolumeClaim": PointTo(MatchFields(IgnoreExtras, Fields{
					"ClaimName": Equal("world-data"),
				})),
			}),
		})))
	})

	It("should keep the termination grace period and init containers of the pod template", func() {
		// Given: a Minecraft resource with a longer grace period and an init container of the user
		mc := makeMinecraft("test-grace-period", namespace)
		mc.Spec.PodTemplate.Spec.TerminationGracePeriodSeconds = new(int64(300))
		mc.Spec.PodTemplate.Spec.InitContainers = []corev1.Container{
			{Name: "user-init", Image: "busybox"},
		}

		// When: the resource is created
		Expect(k8sClient.Create(ctx, mc)).To(Succeed())

		// Then: the StatefulSet keeps both, and the init container of the user runs last
		s := new(appsv1.StatefulSet)
		Eventually(func() error {
			return k8sClient.Get(ctx, types.NamespacedName{Name: mc.PrefixedName(), Namespace: namespace}, s)
		}).Should(Succeed())
		Expect(s.Spec.Template.Spec.TerminationGracePeriodSeconds).To(PointTo(BeNumerically("==", 300)))
		Expect(s.Spec.Template.Spec.InitContainers).To(MatchAllElementsWithIndex(IndexIdentity, Elements{
			"0": MatchFields(IgnoreExtras, Fields{"Name": Equal(constants.InitContainerName)}),
			"1": MatchFields(IgnoreExtras, Fields{"Name": Equal(constants.InstallToolsContainerName)}),
			"2": MatchFields(IgnoreExtras, Fields{"Name": Equal("user-init")}),
		}))
	})
})
