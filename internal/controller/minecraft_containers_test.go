package controller

import (
	"strconv"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"

	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("makeMinecraftContainer and setEnvVar", func() {
	internalPortStr := strconv.Itoa(int(constants.InternalServerPort))
	serverPortStr := strconv.Itoa(int(constants.ServerPort))

	Context("makeMinecraftContainer", func() {
		It("should set SERVER_PORT to InternalServerPort when AutoPause is enabled and unset", func() {
			// Given: AutoPause enabled and minecraft container without SERVER_PORT
			mc := makeMinecraft("unit-autopause-unset", "default")
			mc.Spec.AutoPause.Enabled = new(true)
			desired := []corev1.Container{
				{
					Name:  constants.MinecraftContainerName,
					Image: constants.DefaultServerImage,
					Env: []corev1.EnvVar{
						{Name: constants.EulaEnvName, Value: "true"},
					},
				},
			}

			// When: makeMinecraftContainer is called
			got, err := makeMinecraftContainer(mc, desired, nil)

			// Then: SERVER_PORT is set to InternalServerPort and existing env vars are preserved
			Expect(err).NotTo(HaveOccurred())
			Expect(got.Env).To(ContainElement(corev1.EnvVar{Name: constants.EulaEnvName, Value: "true"}))
			Expect(got.Env).To(ContainElement(corev1.EnvVar{Name: constants.ServerPortEnvName, Value: internalPortStr}))
		})

		It("should override existing SERVER_PORT ValueFrom when AutoPause is enabled", func() {
			// Given: AutoPause enabled and SERVER_PORT specified via ValueFrom
			mc := makeMinecraft("unit-autopause-valuefrom", "default")
			mc.Spec.AutoPause.Enabled = new(true)
			desired := []corev1.Container{
				{
					Name:  constants.MinecraftContainerName,
					Image: constants.DefaultServerImage,
					Env: []corev1.EnvVar{
						{
							Name: constants.ServerPortEnvName,
							ValueFrom: &corev1.EnvVarSource{
								ConfigMapKeyRef: &corev1.ConfigMapKeySelector{
									LocalObjectReference: corev1.LocalObjectReference{Name: "custom-cm"},
									Key:                  "port",
								},
							},
						},
					},
				},
			}

			// When: makeMinecraftContainer is called
			got, err := makeMinecraftContainer(mc, desired, nil)

			// Then: SERVER_PORT is replaced with literal InternalServerPort and ValueFrom is cleared
			Expect(err).NotTo(HaveOccurred())
			Expect(got.Env).To(ContainElement(corev1.EnvVar{
				Name:      constants.ServerPortEnvName,
				Value:     internalPortStr,
				ValueFrom: nil,
			}))
		})

		It("should set mc-health probes with a generous startup probe when AutoPause is disabled", func() {
			// Given: AutoPause disabled and no probes in the pod template
			mc := makeMinecraft("unit-probes-default", "default")
			mc.Spec.AutoPause.Enabled = new(false)
			desired := []corev1.Container{{Name: constants.MinecraftContainerName}}

			// When: makeMinecraftContainer is called
			got, err := makeMinecraftContainer(mc, desired, nil)

			// Then: all probes run mc-health, and the startup probe allows a slow first start
			Expect(err).NotTo(HaveOccurred())
			for _, p := range []*corev1.Probe{got.StartupProbe, got.ReadinessProbe, got.LivenessProbe} {
				Expect(p).NotTo(BeNil())
				Expect(p.Exec).NotTo(BeNil())
				Expect(p.Exec.Command).To(Equal([]string{constants.HealthCommand}))
				Expect(p.TimeoutSeconds).To(BeEquivalentTo(probeTimeoutSeconds))
			}
			Expect(got.StartupProbe.PeriodSeconds * got.StartupProbe.FailureThreshold).To(BeNumerically(">=", 600))
		})

		It("should use tcpSocket probes on the public port when AutoPause is enabled", func() {
			// Given: AutoPause enabled and no probes in the pod template
			mc := makeMinecraft("unit-probes-autopause", "default")
			mc.Spec.AutoPause.Enabled = new(true)
			desired := []corev1.Container{{Name: constants.MinecraftContainerName}}

			// When: makeMinecraftContainer is called
			got, err := makeMinecraftContainer(mc, desired, nil)

			// Then: all probes connect to the lazymc port instead of running mc-health
			Expect(err).NotTo(HaveOccurred())
			for _, p := range []*corev1.Probe{got.StartupProbe, got.ReadinessProbe, got.LivenessProbe} {
				Expect(p).NotTo(BeNil())
				Expect(p.Exec).To(BeNil())
				Expect(p.TCPSocket).NotTo(BeNil())
				Expect(p.TCPSocket.Port.IntVal).To(Equal(constants.ServerPort))
			}
		})

		It("should keep probes set by the user", func() {
			// Given: a readiness probe in the pod template, and no other probes
			mc := makeMinecraft("unit-probes-user", "default")
			mc.Spec.AutoPause.Enabled = new(false)
			userProbe := &corev1.Probe{
				ProbeHandler: corev1.ProbeHandler{
					Exec: &corev1.ExecAction{Command: []string{"true"}},
				},
				PeriodSeconds: 42,
			}
			desired := []corev1.Container{{
				Name:           constants.MinecraftContainerName,
				ReadinessProbe: userProbe,
			}}

			// When: makeMinecraftContainer is called
			got, err := makeMinecraftContainer(mc, desired, nil)

			// Then: the user probe is kept, and the others get defaults
			Expect(err).NotTo(HaveOccurred())
			Expect(got.ReadinessProbe).To(Equal(userProbe))
			Expect(got.StartupProbe.Exec.Command).To(Equal([]string{constants.HealthCommand}))
			Expect(got.LivenessProbe.Exec.Command).To(Equal([]string{constants.HealthCommand}))
		})

		It("should preserve user-specified SERVER_PORT when AutoPause is disabled", func() {
			// Given: AutoPause disabled and user-specified SERVER_PORT
			mc := makeMinecraft("unit-no-autopause-preserve", "default")
			mc.Spec.AutoPause.Enabled = new(false)
			desired := []corev1.Container{
				{
					Name:  constants.MinecraftContainerName,
					Image: constants.DefaultServerImage,
					Env: []corev1.EnvVar{
						{Name: constants.ServerPortEnvName, Value: serverPortStr},
					},
				},
			}

			// When: makeMinecraftContainer is called
			got, err := makeMinecraftContainer(mc, desired, nil)

			// Then: User-specified SERVER_PORT is preserved
			Expect(err).NotTo(HaveOccurred())
			Expect(got.Env).To(ContainElement(corev1.EnvVar{
				Name:  constants.ServerPortEnvName,
				Value: serverPortStr,
			}))
		})

		DescribeTable("should return error when minecraft container is missing",
			func(autoPauseEnabled bool, desired []corev1.Container) {
				// Given: Desired containers without the minecraft container
				mc := makeMinecraft("unit-missing-container", "default")
				mc.Spec.AutoPause.Enabled = new(autoPauseEnabled)

				// When: makeMinecraftContainer is called
				got, err := makeMinecraftContainer(mc, desired, nil)

				// Then: Returns minecraft container not found error and zero Container
				Expect(err).To(HaveOccurred())
				Expect(err.Error()).To(Equal("minecraft container not found"))
				Expect(got).To(Equal(corev1.Container{}))
			},
			Entry("nil desired containers with AutoPause enabled", true, nil),
			Entry("empty desired containers with AutoPause enabled", true, []corev1.Container{}),
			Entry("other container only with AutoPause enabled", true, []corev1.Container{{Name: "sidecar"}}),
			Entry("other container only with AutoPause disabled", false, []corev1.Container{{Name: "sidecar"}}),
		)
	})

	Context("setEnvVar", func() {
		It("should handle nil and empty slices", func() {
			// Given: nil and empty env slices
			target := corev1.EnvVar{Name: constants.ServerPortEnvName, Value: internalPortStr}

			// When / Then: setEnvVar appends the env var cleanly
			Expect(setEnvVar(nil, target)).To(Equal([]corev1.EnvVar{target}))
			Expect(setEnvVar([]corev1.EnvVar{}, target)).To(Equal([]corev1.EnvVar{target}))
		})

		It("should deduplicate existing entries and not mutate input slice", func() {
			// Given: Input slice containing duplicate SERVER_PORT entries including empty value
			orig := []corev1.EnvVar{
				{Name: constants.EulaEnvName, Value: "true"},
				{Name: constants.ServerPortEnvName, Value: ""},
				{Name: "FOO", Value: "bar"},
				{Name: constants.ServerPortEnvName, Value: serverPortStr},
			}
			snapshot := make([]corev1.EnvVar, len(orig))
			copy(snapshot, orig)

			// When: setEnvVar replaces SERVER_PORT
			got := setEnvVar(orig, corev1.EnvVar{Name: constants.ServerPortEnvName, Value: internalPortStr})

			// Then: Duplicates are collapsed into one entry and original slice is untouched
			Expect(got).To(Equal([]corev1.EnvVar{
				{Name: constants.EulaEnvName, Value: "true"},
				{Name: constants.ServerPortEnvName, Value: internalPortStr},
				{Name: "FOO", Value: "bar"},
			}))
			Expect(orig).To(Equal(snapshot))
		})
	})

	Context("graceful shutdown", func() {
		It("should stop the server through mcing-agent in the preStop hook", func() {
			// Given: AutoPause disabled and a minecraft container with its own preStop hook
			mc := makeMinecraft("unit-prestop", "default")
			mc.Spec.AutoPause.Enabled = new(false)
			desired := []corev1.Container{
				{
					Name:  constants.MinecraftContainerName,
					Image: constants.DefaultServerImage,
					Lifecycle: &corev1.Lifecycle{
						PreStop: &corev1.LifecycleHandler{
							Exec: &corev1.ExecAction{Command: []string{"true"}},
						},
					},
				},
			}

			// When: makeMinecraftContainer is called
			got, err := makeMinecraftContainer(mc, desired, nil)

			// Then: the preStop hook runs mcing-agent from the tools volume, which is mounted read-only
			Expect(err).NotTo(HaveOccurred())
			Expect(got.Lifecycle.PreStop.Exec.Command).To(Equal(
				[]string{"/mcing-tools/mcing-agent", "client", "stop"},
			))
			Expect(got.VolumeMounts).To(ContainElement(corev1.VolumeMount{
				Name:      constants.ToolsVolumeName,
				MountPath: constants.ToolsPath,
				ReadOnly:  true,
			}))
		})
	})
})
