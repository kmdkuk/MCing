package v1alpha1

import (
	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("Minecraft Webhook", func() {
	var minecraft *Minecraft

	BeforeEach(func() {
		minecraft = &Minecraft{
			ObjectMeta: metav1.ObjectMeta{
				Name:      "test-minecraft",
				Namespace: "default",
			},
			Spec: MinecraftSpec{
				VolumeClaimTemplates: []PersistentVolumeClaim{
					{
						ObjectMeta: ObjectMeta{
							Name: constants.DataVolumeName,
						},
						Spec: corev1.PersistentVolumeClaimSpec{
							AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							Resources: corev1.VolumeResourceRequirements{
								//nolint:exhaustive // test data
								Requests: corev1.ResourceList{
									corev1.ResourceStorage: resource.MustParse("1Gi"),
								},
							},
						},
					},
				},
				PodTemplate: PodTemplateSpec{
					Spec: corev1.PodSpec{
						Containers: []corev1.Container{
							{
								Name:  constants.MinecraftContainerName,
								Image: "itzg/minecraft-server",
								Env: []corev1.EnvVar{
									{
										Name:  constants.EulaEnvName,
										Value: "true",
									},
								},
							},
						},
					},
				},
			},
		}
	})

	Context("ValidateCreate", func() {
		It("should validate a valid Minecraft resource", func() {
			warnings, err := minecraft.ValidateCreate(ctx, minecraft)
			Expect(err).NotTo(HaveOccurred())
			Expect(warnings).To(BeEmpty())
		})

		It("should fail if minecraft-data PVC is missing", func() {
			minecraft.Spec.VolumeClaimTemplates = []PersistentVolumeClaim{}
			_, err := minecraft.ValidateCreate(ctx, minecraft)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("required volume claim template minecraft-data is missing"))
		})

		It("should validate a resource with existingDataClaimName and no volume claim template", func() {
			// Given: an existing claim instead of a template
			minecraft.Spec.VolumeClaimTemplates = nil
			minecraft.Spec.ExistingDataClaimName = new("world-data")

			// When: validating it
			warnings, err := minecraft.ValidateCreate(ctx, minecraft)

			// Then: it is accepted
			Expect(err).NotTo(HaveOccurred())
			Expect(warnings).To(BeEmpty())
		})

		It("should fail if existingDataClaimName is set together with a volume claim template", func() {
			// Given: both an existing claim and a template
			minecraft.Spec.ExistingDataClaimName = new("world-data")

			// When: validating it
			_, err := minecraft.ValidateCreate(ctx, minecraft)

			// Then: it is rejected
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("must be empty when existingDataClaimName is set"))
		})

		It("should fail if existingDataClaimName is not a valid name", func() {
			// Given: an invalid claim name
			minecraft.Spec.VolumeClaimTemplates = nil
			minecraft.Spec.ExistingDataClaimName = new("Invalid_Name")

			// When: validating it
			_, err := minecraft.ValidateCreate(ctx, minecraft)

			// Then: it is rejected
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("spec.existingDataClaimName"))
		})

		It("should fail if existingDataClaimName is set and the pod template has a minecraft-data volume", func() {
			// Given: a pod volume that would clash with the data volume
			minecraft.Spec.VolumeClaimTemplates = nil
			minecraft.Spec.ExistingDataClaimName = new("world-data")
			minecraft.Spec.PodTemplate.Spec.Volumes = []corev1.Volume{{Name: constants.DataVolumeName}}

			// When: validating it
			_, err := minecraft.ValidateCreate(ctx, minecraft)

			// Then: it is rejected
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("reserved volume name"))
		})

		It("should fail if minecraft container is missing", func() {
			minecraft.Spec.PodTemplate.Spec.Containers[0].Name = "invalid-name"
			_, err := minecraft.ValidateCreate(ctx, minecraft)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("required container minecraft is missing"))
		})

		It("should fail if EULA is missing", func() {
			minecraft.Spec.PodTemplate.Spec.Containers[0].Env = []corev1.EnvVar{}
			_, err := minecraft.ValidateCreate(ctx, minecraft)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("EULA is required"))
		})

		It("should fail if reserved port 25565 is used", func() {
			minecraft.Spec.PodTemplate.Spec.Containers[0].Ports = []corev1.ContainerPort{
				{
					ContainerPort: constants.ServerPort,
				},
			}
			_, err := minecraft.ValidateCreate(ctx, minecraft)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("reserved port"))
		})

		It("should fail if reserved port 25575 is used", func() {
			minecraft.Spec.PodTemplate.Spec.Containers[0].Ports = []corev1.ContainerPort{
				{
					ContainerPort: constants.RconPort,
				},
			}
			_, err := minecraft.ValidateCreate(ctx, minecraft)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("reserved port"))
		})

		It("should fail if reserved port name minecraft is used", func() {
			minecraft.Spec.PodTemplate.Spec.Containers[0].Ports = []corev1.ContainerPort{
				{
					Name: constants.ServerPortName,
				},
			}
			_, err := minecraft.ValidateCreate(ctx, minecraft)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("reserved port name"))
		})

		It("should fail if reserved port name rcon is used", func() {
			minecraft.Spec.PodTemplate.Spec.Containers[0].Ports = []corev1.ContainerPort{
				{
					Name: constants.RconPortName,
				},
			}
			_, err := minecraft.ValidateCreate(ctx, minecraft)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("reserved port name"))
		})
	})

	Context("ValidateUpdate", func() {
		var oldMinecraft *Minecraft

		BeforeEach(func() {
			oldMinecraft = minecraft.DeepCopy()
		})

		It("should validate a valid update", func() {
			minecraft.Spec.PodTemplate.Spec.Containers[0].Image = "itzg/minecraft-server:latest"
			warnings, err := minecraft.ValidateUpdate(ctx, oldMinecraft, minecraft)
			Expect(err).NotTo(HaveOccurred())
			Expect(warnings).To(BeEmpty())
		})

		It("should fail if existingDataClaimName is added", func() {
			// Given: a resource created with a volume claim template
			minecraft.Spec.VolumeClaimTemplates = nil
			minecraft.Spec.ExistingDataClaimName = new("world-data")

			// When: switching to an existing claim
			_, err := minecraft.ValidateUpdate(ctx, oldMinecraft, minecraft)

			// Then: it is rejected
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("cannot be set, changed or removed after creation"))
		})

		It("should fail if existingDataClaimName is changed", func() {
			// Given: a resource created with an existing claim
			oldMinecraft.Spec.VolumeClaimTemplates = nil
			oldMinecraft.Spec.ExistingDataClaimName = new("world-data")
			minecraft = oldMinecraft.DeepCopy()
			minecraft.Spec.ExistingDataClaimName = new("other-data")

			// When: changing the claim
			_, err := minecraft.ValidateUpdate(ctx, oldMinecraft, minecraft)

			// Then: it is rejected
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("cannot be set, changed or removed after creation"))
		})

		It("should fail if existingDataClaimName is removed", func() {
			// Given: a resource created with an existing claim
			templates := oldMinecraft.Spec.VolumeClaimTemplates
			oldMinecraft.Spec.VolumeClaimTemplates = nil
			oldMinecraft.Spec.ExistingDataClaimName = new("world-data")
			minecraft = oldMinecraft.DeepCopy()
			minecraft.Spec.ExistingDataClaimName = nil
			minecraft.Spec.VolumeClaimTemplates = templates

			// When: switching back to a volume claim template
			_, err := minecraft.ValidateUpdate(ctx, oldMinecraft, minecraft)

			// Then: it is rejected
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("cannot be set, changed or removed after creation"))
		})

		It("should allow an update that keeps existingDataClaimName", func() {
			// Given: a resource created with an existing claim
			oldMinecraft.Spec.VolumeClaimTemplates = nil
			oldMinecraft.Spec.ExistingDataClaimName = new("world-data")
			minecraft = oldMinecraft.DeepCopy()
			minecraft.Spec.PodTemplate.Spec.Containers[0].Image = "itzg/minecraft-server:latest"

			// When: updating another field
			_, err := minecraft.ValidateUpdate(ctx, oldMinecraft, minecraft)

			// Then: it is accepted
			Expect(err).NotTo(HaveOccurred())
		})

		It("should allow an update that keeps volumeClaimTemplates", func() {
			// Given: the same storage request written in another unit
			requests := minecraft.Spec.VolumeClaimTemplates[0].Spec.Resources.Requests
			requests[corev1.ResourceStorage] = resource.MustParse("1024Mi")
			minecraft.Spec.PodTemplate.Spec.Containers[0].Image = "itzg/minecraft-server:latest"

			// When: updating another field
			_, err := minecraft.ValidateUpdate(ctx, oldMinecraft, minecraft)

			// Then: it is accepted
			Expect(err).NotTo(HaveOccurred())
		})

		DescribeTable("should fail if volumeClaimTemplates is changed",
			func(change func(oldSpec, newSpec *MinecraftSpec)) {
				// Given: an update that changes the templates
				change(&oldMinecraft.Spec, &minecraft.Spec)

				// When: validating it
				_, err := minecraft.ValidateUpdate(ctx, oldMinecraft, minecraft)

				// Then: it is rejected
				Expect(err).To(MatchError(ContainSubstring("spec.volumeClaimTemplates: Forbidden: cannot be changed")))
			},
			Entry("storage request", func(_, newSpec *MinecraftSpec) {
				requests := newSpec.VolumeClaimTemplates[0].Spec.Resources.Requests
				requests[corev1.ResourceStorage] = resource.MustParse("2Gi")
			}),
			Entry("added template", func(_, newSpec *MinecraftSpec) {
				newSpec.VolumeClaimTemplates = append(newSpec.VolumeClaimTemplates, PersistentVolumeClaim{})
			}),
			Entry("removed template", func(oldSpec, _ *MinecraftSpec) {
				oldSpec.VolumeClaimTemplates = append(oldSpec.VolumeClaimTemplates, PersistentVolumeClaim{})
			}),
		)

		It("should fail if update creates an invalid state (missing EULA)", func() {
			minecraft.Spec.PodTemplate.Spec.Containers[0].Env = []corev1.EnvVar{}
			_, err := minecraft.ValidateUpdate(ctx, oldMinecraft, minecraft)
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("EULA is required"))
		})
	})
})
