package e2e

import (
	"os"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2" //nolint:revive // dot imports for tests
	. "github.com/onsi/gomega"    //nolint:revive // dot imports for tests
)

const (
	controllerNS = "mcing-system"
)

//nolint:gochecknoglobals // test setup
var binDir = os.Getenv("BIN_DIR")

func TestE2e(t *testing.T) {
	RegisterFailHandler(Fail)
	SetDefaultEventuallyTimeout(5 * time.Minute)
	SetDefaultEventuallyPollingInterval(1 * time.Second)
	RunSpecs(t, "E2e Suite")
}

var _ = SynchronizedBeforeSuite(func() []byte {
	setupCluster()
	return nil
}, func(_ []byte) {})

var _ = Describe("mcing", func() {
	// "make bootstrap" focuses on this spec. Ginkgo skips BeforeSuite when no spec
	// is selected, so at least one spec must match "bootstrap" for setupCluster to deploy MCing.
	Context("bootstrap", testBootstrap)
	Context("opsWhitelist", testOpsWhitelist)
	Context("rcon", testRcon)
	Context("autopause", testAutoPause)
	Context("download", testDownload)
	Context("mcRouter", testMCRouter)
	Context("metrics", testMetrics)
	Context("restart", testRestart)
	Context("gracefulShutdown", testGracefulShutdown)
	Context("agentClient", testAgentClient)
})
