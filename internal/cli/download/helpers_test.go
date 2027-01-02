package download

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"io"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	agent "github.com/kmdkuk/mcing/pkg/proto"
)

func newMinecraft(excludes []string) *mcingv1alpha1.Minecraft {
	return &mcingv1alpha1.Minecraft{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "test-mc",
			Namespace: "default",
		},
		Spec: mcingv1alpha1.MinecraftSpec{
			Backup: mcingv1alpha1.Backup{
				Excludes: excludes,
			},
		},
	}
}

func expectServerState(ma *MockAgentClient, state agent.ServerState, err error) {
	var resp *agent.GetServerStateResponse
	if err == nil {
		resp = &agent.GetServerStateResponse{State: state}
	}
	ma.On("GetServerState", mock.Anything, mock.Anything, mock.Anything).Return(resp, err)
}

func expectPortForward(mk *MockKubeExecutor, err error) {
	var stopCh chan struct{}
	port := 0
	if err == nil {
		stopCh = make(chan struct{})
		port = 12345
	}
	mk.On("PortForward", "default", "mcing-test-mc-0", 9081, mock.Anything, mock.Anything).
		Return(port, stopCh, err)
}

// expectSaveOn expects save-on exactly once.
func expectSaveOn(ma *MockAgentClient, err error) *mock.Call {
	var resp *agent.SaveOnResponse
	if err == nil {
		resp = &agent.SaveOnResponse{}
	}
	return ma.On("SaveOn", mock.Anything, mock.Anything, mock.Anything).Return(resp, err).Once()
}

func expectSaveOffAndFlush(ma *MockAgentClient) {
	ma.On("SaveOff", mock.Anything, mock.Anything, mock.Anything).
		Return(&agent.SaveOffResponse{}, nil)
	ma.On("SaveAllFlush", mock.Anything, mock.Anything, mock.Anything).
		Return(&agent.SaveAllFlushResponse{}, nil)
}

func expectTar(mk *MockKubeExecutor, excludes []string, err error) *mock.Call {
	cmd := []string{"tar", "czf", "-", "-C", "/data"}
	for _, ex := range excludes {
		cmd = append(cmd, "--exclude", ex)
	}
	cmd = append(cmd, ".")
	return mk.On("Exec", mock.Anything, "default", "mcing-test-mc-0", "minecraft",
		cmd, mock.Anything, mock.Anything, mock.Anything).
		Return(err)
}

func withAutoPause(mc *mcingv1alpha1.Minecraft) *mcingv1alpha1.Minecraft {
	enabled := true
	mc.Spec.AutoPause.Enabled = &enabled
	return mc
}

// tarRecordSize is the size to which GNU tar pads an archive with zero blocks.
const tarRecordSize = 10240

// newTar returns a tar archive of one file, padded to a full record.
func newTar(t *testing.T) []byte {
	t.Helper()
	content := bytes.Repeat([]byte("mcing"), 1000)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	header := new(tar.Header)
	header.Name = "./world/level.dat"
	header.Mode = 0o600
	header.Size = int64(len(content))
	require.NoError(t, tw.WriteHeader(header))
	_, err := tw.Write(content)
	require.NoError(t, err)
	require.NoError(t, tw.Close())
	buf.Write(make([]byte, tarRecordSize-buf.Len()))
	return buf.Bytes()
}

func gzipBytes(t *testing.T, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	_, err := zw.Write(data)
	require.NoError(t, err)
	require.NoError(t, zw.Close())
	return buf.Bytes()
}

// newArchive returns a complete archive, as `tar czf -` writes it to stdout.
func newArchive(t *testing.T) []byte {
	t.Helper()
	return gzipBytes(t, newTar(t))
}

// writeStdout makes a mocked Exec write content to its stdout.
func writeStdout(content []byte) func(mock.Arguments) {
	return func(args mock.Arguments) {
		out, ok := args.Get(6).(io.Writer)
		if ok {
			_, _ = out.Write(content)
		}
	}
}
