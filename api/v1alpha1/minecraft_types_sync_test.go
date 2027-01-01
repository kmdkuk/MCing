package v1alpha1

import (
	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/kmdkuk/mcing/pkg/constants"
)

var _ = Describe("Minecraft ops and whitelist", func() {
	var minecraft *Minecraft

	BeforeEach(func() {
		minecraft = &Minecraft{
			ObjectMeta: metav1.ObjectMeta{GenerateName: "sync-", Namespace: "default"},
			Spec: MinecraftSpec{
				VolumeClaimTemplates: []PersistentVolumeClaim{
					{
						ObjectMeta: ObjectMeta{Name: constants.DataVolumeName},
						Spec: corev1.PersistentVolumeClaimSpec{
							AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
							Resources: corev1.VolumeResourceRequirements{
								//nolint:exhaustive // test data
								Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("1Gi")},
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
								Env:   []corev1.EnvVar{{Name: constants.EulaEnvName, Value: "true"}},
							},
						},
					},
				},
			},
		}
	})

	create := func() *Minecraft {
		GinkgoHelper()
		Expect(k8sClient.Create(ctx, minecraft)).To(Succeed())
		DeferCleanup(func() {
			Expect(k8sClient.Delete(ctx, minecraft)).To(Succeed())
		})
		got := &Minecraft{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(minecraft), got)).To(Succeed())
		return got
	}

	It("should keep ops and whitelist unset", func() {
		// When: creating without ops and whitelist
		got := create()

		// Then: they stay unset
		Expect(got.Spec.Ops).To(BeNil())
		Expect(got.Spec.Whitelist).To(BeNil())
	})

	It("should default the mode to Merge", func() {
		// Given: ops and whitelist without a mode
		minecraft.Spec.Ops = &Ops{}
		minecraft.Spec.Whitelist = &Whitelist{}

		// When: creating
		got := create()

		// Then: the mode is Merge
		Expect(got.Spec.Ops).NotTo(BeNil())
		Expect(got.Spec.Ops.Mode).To(Equal(SyncModeMerge))
		Expect(got.Spec.Whitelist).NotTo(BeNil())
		Expect(got.Spec.Whitelist.Mode).To(Equal(SyncModeMerge))
	})

	It("should unset ops and whitelist with a null patch", func() {
		// Given: stored ops and whitelist, as previous versions wrote them
		minecraft.Spec.Ops = &Ops{}
		minecraft.Spec.Whitelist = &Whitelist{}
		got := create()

		// When: patching them to null
		patch := []byte(`{"spec":{"ops":null,"whitelist":null}}`)
		Expect(k8sClient.Patch(ctx, got, client.RawPatch(types.MergePatchType, patch))).To(Succeed())

		// Then: they are unset
		stored := &Minecraft{}
		Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(minecraft), stored)).To(Succeed())
		Expect(stored.Spec.Ops).To(BeNil())
		Expect(stored.Spec.Whitelist).To(BeNil())
	})

	It("should reject an invalid mode of ops", func() {
		minecraft.Spec.Ops = &Ops{Mode: "Replace"}
		Expect(k8sClient.Create(ctx, minecraft)).To(MatchError(ContainSubstring("spec.ops.mode")))
	})

	It("should reject an invalid mode of whitelist", func() {
		minecraft.Spec.Whitelist = &Whitelist{Mode: "Replace"}
		Expect(k8sClient.Create(ctx, minecraft)).To(MatchError(ContainSubstring("spec.whitelist.mode")))
	})
})
