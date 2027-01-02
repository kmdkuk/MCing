package download

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	mcingv1alpha1 "github.com/kmdkuk/mcing/api/v1alpha1"
	agent "github.com/kmdkuk/mcing/pkg/proto"
)

type downloadCase struct {
	name       string
	minecraft  *mcingv1alpha1.Minecraft
	setupMocks func(*MockKubeExecutor, *MockAgentClient)
	// replicas of the StatefulSet. nil means 1.
	replicas *int32
	options  func(*Options)
	// cancelAfterFlush cancels the context once SaveAllFlush has succeeded, as a signal would.
	cancelAfterFlush bool
	expectedErr      bool
	// errIs is checked with errors.Is when set.
	errIs error
	// fileExists tells whether the output file must exist after Run.
	fileExists bool
}

func TestDownloader_Run(t *testing.T) {
	for _, tt := range downloadCases() {
		t.Run(tt.name, func(t *testing.T) {
			runDownloadCase(t, tt)
		})
	}
}

func runDownloadCase(t *testing.T, tt downloadCase) {
	t.Helper()

	mockKube := new(MockKubeExecutor)
	mockAgent := new(MockAgentClient)
	tt.setupMocks(mockKube, mockAgent)
	// Every tar of the cases writes a complete archive, also the ones that fail.
	for _, c := range mockKube.ExpectedCalls {
		if c.Method == "Exec" {
			c.Run(writeStdout(newArchive(t)))
		}
	}

	output := filepath.Join(t.TempDir(), "test-output.tar.gz")
	opts := NewOptions()
	opts.Namespace = "default"
	opts.MinecraftName = "test-mc"
	opts.Output = output
	if tt.options != nil {
		tt.options(opts)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if tt.cancelAfterFlush {
		for _, c := range mockAgent.ExpectedCalls {
			if c.Method == "SaveAllFlush" {
				c.Run(func(_ mock.Arguments) { cancel() })
			}
		}
	}

	d := NewDownloader(opts, newFakeClient(t, tt.minecraft, tt.replicas), mockKube)
	closeCount := 0
	d.agentFactory = func(_ int) (agent.AgentClient, func() error, error) {
		return mockAgent, func() error { closeCount++; return nil }, nil
	}

	err := d.Run(ctx)
	if tt.expectedErr {
		require.Error(t, err)
	} else {
		require.NoError(t, err)
	}
	if tt.errIs != nil {
		require.ErrorIs(t, err, tt.errIs)
	}

	_, statErr := os.Stat(output)
	if tt.fileExists {
		require.NoError(t, statErr, "the archive must be kept")
	} else {
		require.ErrorIs(t, statErr, os.ErrNotExist, "a failed download must not leave a partial archive")
	}
	requireNoTempFiles(t, filepath.Dir(output), filepath.Base(output))

	mockKube.AssertExpectations(t)
	mockAgent.AssertExpectations(t)
	if stopCh := portForwardStopCh(mockKube); stopCh != nil {
		require.Equal(t, 1, closeCount, "the connection to the agent must be closed once")
		requireStopped(t, stopCh)
	}
}

// portForwardStopCh returns the channel of the port-forward, or nil if none was made.
func portForwardStopCh(mk *MockKubeExecutor) chan struct{} {
	for _, c := range mk.ExpectedCalls {
		if c.Method != "PortForward" {
			continue
		}
		if stopCh, ok := c.ReturnArguments.Get(1).(chan struct{}); ok {
			return stopCh
		}
	}
	return nil
}

func requireStopped(t *testing.T, stopCh <-chan struct{}) {
	t.Helper()
	select {
	case <-stopCh:
	default:
		t.Error("the port-forward is not stopped")
	}
}

func TestDownloader_AgentConnectionFailureStopsPortForward(t *testing.T) {
	mockKube := new(MockKubeExecutor)
	expectPortForward(mockKube, nil)
	output := filepath.Join(t.TempDir(), "test-output.tar.gz")
	d := NewDownloader(newTestOptions(output), newFakeClient(t, newMinecraft(nil), nil), mockKube)
	d.agentFactory = func(_ int) (agent.AgentClient, func() error, error) {
		return nil, nil, errFailed
	}

	require.ErrorIs(t, d.Run(context.Background()), errFailed)

	requireStopped(t, portForwardStopCh(mockKube))
	mockKube.AssertExpectations(t)
}

func newFakeClient(t *testing.T, mc *mcingv1alpha1.Minecraft, replicas *int32) client.Client {
	t.Helper()

	scheme := runtime.NewScheme()
	require.NoError(t, mcingv1alpha1.AddToScheme(scheme))
	require.NoError(t, corev1.AddToScheme(scheme))
	require.NoError(t, appsv1.AddToScheme(scheme))

	r := int32(1)
	if replicas != nil {
		r = *replicas
	}
	sts := &appsv1.StatefulSet{
		ObjectMeta: metav1.ObjectMeta{Name: mc.PrefixedName(), Namespace: mc.Namespace},
		Spec:       appsv1.StatefulSetSpec{Replicas: &r},
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(mc, sts).Build()
}
