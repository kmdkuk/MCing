package e2e

import (
	_ "embed"
	"encoding/json"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

//go:embed testdata/restart.yaml.tmpl
var restartYAML string

const restartName = "restart"

// expectCondition checks a condition of the Minecraft resource for its current generation.
func expectCondition(g Gomega, conditionType string, status metav1.ConditionStatus) {
	stdout, stderr, err := kubectl("get", "minecrafts.mcing.kmdkuk.com", restartName, "-o", "json")
	g.Expect(err).NotTo(HaveOccurred(), "stderr: %s", stderr)
	mc := &mcingv1alpha1.Minecraft{}
	g.Expect(json.Unmarshal(stdout, mc)).To(Succeed())

	cond := meta.FindStatusCondition(mc.Status.Conditions, conditionType)
	g.Expect(cond).NotTo(BeNil())
	g.Expect(cond.Status).To(Equal(status), "reason: %s", cond.Reason)
	g.Expect(cond.ObservedGeneration).To(Equal(mc.Generation))
}

func testRestart() {
	It("should restart a server and apply the changed configuration", func() {
		podName := "mcing-" + restartName + "-0"
		manifest := renderTemplate(restartYAML, nil)
		kubectlSafeWithInput(manifest, "apply", "-f", "-")

		By("Waiting for the server to be ready")
		Eventually(func(g Gomega) {
			expectCondition(g, mcingv1alpha1.ConditionReady, metav1.ConditionTrue)
		}).Should(Succeed())
		oldUID := string(kubectlSafe("get", "pod", podName, "-o", "jsonpath={.metadata.uid}"))

		By("Changing server.properties")
		kubectlSafe("patch", "configmap", "restart-props", "--type", "merge",
			"-p", `{"data":{"motd":"after restart"}}`)
		Eventually(func(g Gomega) {
			expectCondition(g, mcingv1alpha1.ConditionRestartRequired, metav1.ConditionTrue)
		}).Should(Succeed())

		By("Restarting the server")
		kubectlMcingSafe("restart", restartName, "--namespace", "default")

		By("Waiting for the restarted server")
		Eventually(func(g Gomega) {
			expectCondition(g, mcingv1alpha1.ConditionReady, metav1.ConditionTrue)
			expectCondition(g, mcingv1alpha1.ConditionRestartRequired, metav1.ConditionFalse)
			stdout, stderr, err := kubectl("get", "pod", podName, "-o", "jsonpath={.metadata.uid}")
			g.Expect(err).NotTo(HaveOccurred(), "stderr: %s", stderr)
			g.Expect(string(stdout)).NotTo(Equal(oldUID))
		}).Should(Succeed())

		// Cleanup
		kubectlSafeWithInput(manifest, "delete", "-f", "-")
	})
}
