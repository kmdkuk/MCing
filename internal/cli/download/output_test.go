package download

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/util/exec"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
)

func newTestOptions(output string) *Options {
	opts := NewOptions()
	opts.Namespace = "default"
	opts.MinecraftName = "test-mc"
	opts.Output = output
	return opts
}

// requireNoTempFiles checks that dir contains nothing but the file named keep, if it exists.
func requireNoTempFiles(t *testing.T, dir, keep string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	for _, e := range entries {
		require.Equal(t, keep, e.Name(), "a temporary file is left behind")
	}
}

// expectSleepingTar makes the server look paused by auto-pause, so that only tar runs,
// and makes tar write content to its stdout and return err.
func expectSleepingTar(mk *MockKubeExecutor, content string, err error) {
	expectPgrep(mk, &exec.CodeExitError{Err: errFailed, Code: 1})
	mk.On("Exec", mock.Anything, "default", "mcing-test-mc-0", "minecraft",
		[]string{"tar", "czf", "-", "-C", "/data", "--exclude", "session.lock", "."},
		mock.Anything, mock.Anything, mock.Anything).
		Run(func(args mock.Arguments) {
			out, ok := args.Get(6).(io.Writer)
			if ok {
				_, _ = io.WriteString(out, content)
			}
		}).
		Return(err)
}

func TestDownloader_FailedDownloadKeepsExistingFile(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "test-output.tar.gz")
	require.NoError(t, os.WriteFile(output, []byte("old"), 0o600))

	mockKube := new(MockKubeExecutor)
	expectSleepingTar(mockKube, "partial", errFailed)

	d := NewDownloader(newTestOptions(output), newFakeClient(t, withAutoPause(newMinecraft(nil)), nil), mockKube)
	require.ErrorIs(t, d.Run(context.Background()), errFailed)

	got, err := os.ReadFile(output)
	require.NoError(t, err)
	require.Equal(t, "old", string(got), "a failed download must not touch an existing file")
	requireNoTempFiles(t, dir, "test-output.tar.gz")
	mockKube.AssertExpectations(t)
}

func TestDownloader_SuccessfulDownloadReplacesExistingFile(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "test-output.tar.gz")
	require.NoError(t, os.WriteFile(output, []byte("old"), 0o600))

	mockKube := new(MockKubeExecutor)
	expectSleepingTar(mockKube, "new", nil)

	d := NewDownloader(newTestOptions(output), newFakeClient(t, withAutoPause(newMinecraft(nil)), nil), mockKube)
	require.NoError(t, d.Run(context.Background()))

	got, err := os.ReadFile(output)
	require.NoError(t, err)
	require.Equal(t, "new", string(got))
	requireNoTempFiles(t, dir, "test-output.tar.gz")
	mockKube.AssertExpectations(t)
}

func TestDownloader_StatefulSetNotFound(t *testing.T) {
	scheme := runtime.NewScheme()
	require.NoError(t, mcingv1alpha1.AddToScheme(scheme))
	require.NoError(t, appsv1.AddToScheme(scheme))
	k8sClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(newMinecraft(nil)).Build()

	dir := t.TempDir()
	mockKube := new(MockKubeExecutor)
	d := NewDownloader(newTestOptions(filepath.Join(dir, "test-output.tar.gz")), k8sClient, mockKube)

	err := d.Run(context.Background())
	require.ErrorContains(t, err, "StatefulSet default/mcing-test-mc is not found")
	requireNoTempFiles(t, dir, "")
	// Nothing is executed in the Pod.
	mockKube.AssertExpectations(t)
}
