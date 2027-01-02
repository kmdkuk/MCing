package e2e

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests

	"github.com/kmdkuk/mcing/pkg/config"
	"github.com/kmdkuk/mcing/pkg/constants"
)

//go:embed testdata/add-ops-whitelist.yaml.tmpl
var addOpsWhitelistYAML string

//go:embed testdata/no-ops-whitelist.yaml.tmpl
var noOpsWhitelistYAML string

//go:embed testdata/empty-ops-whitelist.yaml.tmpl
var emptyOpsWhitelistYAML string

//go:embed testdata/seed-ops-whitelist.yaml.tmpl
var seedOpsWhitelistYAML string

// readDataFile returns the content of a file in the data directory of the server.
func readDataFile(g Gomega, podName, fileName string) []byte {
	stdout, stderr, err := kubectl("exec", podName, "--", "cat", filepath.Join(constants.DataPath, fileName))
	g.Expect(err).ShouldNot(HaveOccurred(), "stderr: %s", stderr)
	return stdout
}

// userNames returns the names in ops.json or whitelist.json.
func userNames(g Gomega, podName, fileName string) []string {
	var users []struct {
		Name string `json:"name"`
	}
	g.Expect(json.Unmarshal(readDataFile(g, podName, fileName), &users)).To(Succeed())
	names := make([]string, 0, len(users))
	for _, u := range users {
		names = append(names, u.Name)
	}
	return names
}

// whitelistProp returns white-list of server.properties.
func whitelistProp(g Gomega, podName string) string {
	props, err := config.ParseServerProps(bytes.NewBuffer(readDataFile(g, podName, constants.ServerPropsName)))
	g.Expect(err).ShouldNot(HaveOccurred())
	return props[constants.WhitelistProps]
}

//nolint:funlen // long test case
func testOpsWhitelist() {
	// expectFiles checks the users of both files and white-list.
	expectFiles := func(g Gomega, podName string, users []string, enabled string) {
		g.Expect(userNames(g, podName, constants.OpsName)).Should(ConsistOf(users))
		g.Expect(userNames(g, podName, constants.WhiteListName)).Should(ConsistOf(users))
		g.Expect(whitelistProp(g, podName)).Should(Equal(enabled))
	}
	waitDeleted := func(stsName string) {
		GinkgoHelper()
		Eventually(func(g Gomega) {
			stdout, _, err := kubectl("get", "pod", "-o", "json", "--ignore-not-found", stsName+"-0")
			g.Expect(err).ShouldNot(HaveOccurred())
			g.Expect(stdout).Should(BeEmpty())
		}).Should(Succeed())
	}

	It("should create no ops and whitelist", func() {
		name := "ops-whitelist-no-ops"
		data := map[string]any{
			"Name": name,
		}
		stsName := "mcing-" + name
		manifest := renderTemplate(noOpsWhitelistYAML, data)
		kubectlSafeWithInput(manifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)

		Eventually(func(g Gomega) {
			g.Expect(userNames(g, stsName+"-0", constants.OpsName)).Should(BeEmpty())
			g.Expect(whitelistProp(g, stsName+"-0")).Should(Equal("false"))
		}).Should(Succeed())

		kubectlSafeWithInput(manifest, "delete", "-f", "-")
	})

	It("should handle ops and whitelist lifecycle", func() {
		name := "ops-whitelist-lifecycle"
		data := map[string]any{
			"Name": name,
		}
		stsName := "mcing-" + name
		podName := stsName + "-0"
		noOpsManifest := renderTemplate(noOpsWhitelistYAML, data)
		addOpsManifest := renderTemplate(addOpsWhitelistYAML, data)
		emptyManifest := func(mode string, whitelistEnabled bool) []byte {
			return renderTemplate(emptyOpsWhitelistYAML, map[string]any{
				"Name":             name,
				"Mode":             mode,
				"WhitelistEnabled": whitelistEnabled,
			})
		}

		By("apply no ops and whitelist")
		kubectlSafeWithInput(noOpsManifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)

		By("apply 1 ops and whitelist")
		kubectlSafeWithInput(addOpsManifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)
		Eventually(func(g Gomega) {
			expectFiles(g, podName, []string{"kmdkuk"}, "true")
		}).Should(Succeed())

		By("apply no ops and whitelist again, which stops managing them")
		kubectlSafeWithInput(noOpsManifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)
		Consistently(func(g Gomega) {
			expectFiles(g, podName, []string{"kmdkuk"}, "true")
		}).WithTimeout(30 * time.Second).WithPolling(2 * time.Second).Should(Succeed())

		By("apply the merge mode without users, which removes nobody")
		kubectlSafeWithInput(emptyManifest("Merge", true), "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)
		Consistently(func(g Gomega) {
			expectFiles(g, podName, []string{"kmdkuk"}, "true")
		}).WithTimeout(30 * time.Second).WithPolling(2 * time.Second).Should(Succeed())

		By("apply the strict mode without users")
		kubectlSafeWithInput(emptyManifest("Strict", true), "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)
		Eventually(func(g Gomega) {
			expectFiles(g, podName, []string{}, "true")
		}).Should(Succeed())

		By("disable the whitelist")
		kubectlSafeWithInput(emptyManifest("Strict", false), "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)
		Eventually(func(g Gomega) {
			expectFiles(g, podName, []string{}, "false")
		}).Should(Succeed())

		By("delete ops-whitelist instance")
		kubectlSafeWithInput(noOpsManifest, "delete", "-f", "-")
		waitDeleted(stsName)
	})

	It("should keep the files of otherConfigMapName when ops and whitelist are not set", func() {
		name := "ops-whitelist-seed"
		stsName := "mcing-" + name
		podName := stsName + "-0"
		manifest := renderTemplate(seedOpsWhitelistYAML, map[string]any{"Name": name})

		By("apply the files without ops and whitelist")
		kubectlSafeWithInput(manifest, "apply", "-f", "-")
		waitStatefullSet("default", stsName, 1)

		By("check that the files are kept")
		Consistently(func(g Gomega) {
			expectFiles(g, podName, []string{"Notch"}, "true")
		}).WithTimeout(30 * time.Second).WithPolling(2 * time.Second).Should(Succeed())

		By(fmt.Sprintf("delete %s", name))
		kubectlSafeWithInput(manifest, "delete", "-f", "-")
		waitDeleted(stsName)
	})
}
