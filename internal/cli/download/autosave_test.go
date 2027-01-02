package download

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	agent "github.com/kmdkuk/mcing/pkg/proto"
)

const staysDisabled = "auto-save of the server stays disabled"

// runWithAgent runs a download from a running server and returns its error.
// It fails the test if tar runs, or if the connections are not closed once.
func runWithAgent(t *testing.T, ma *MockAgentClient) error {
	t.Helper()
	mk := new(MockKubeExecutor)
	expectPortForward(mk, nil)
	expectServerState(ma, agent.ServerState_SERVER_STATE_RUNNING, nil)
	d := NewDownloader(
		newTestOptions(filepath.Join(t.TempDir(), "test-output.tar.gz")),
		newFakeClient(t, newMinecraft(nil), nil),
		mk,
	)
	closeCount := 0
	d.agentFactory = func(_ int) (agent.AgentClient, func() error, error) {
		return ma, func() error { closeCount++; return nil }, nil
	}

	err := d.Run(context.Background())

	require.Equal(t, 1, closeCount, "the connection to the agent must be closed once")
	requireStopped(t, portForwardStopCh(mk))
	mk.AssertExpectations(t)
	ma.AssertExpectations(t)
	return err
}

func TestDownloader_SaveOffNotSent(t *testing.T) {
	// Given: an agent that could not send save-off. A call of SaveOn would panic.
	errNotSent := status.Error(codes.FailedPrecondition, "connection refused")
	ma := new(MockAgentClient)
	ma.On("SaveOff", mock.Anything, mock.Anything, mock.Anything).Return(nil, errNotSent)

	// When: a download runs
	err := runWithAgent(t, ma)

	// Then: the error tells the cause and that auto-save is unchanged
	require.ErrorIs(t, err, ErrNotAcceptingCommands)
	require.ErrorIs(t, err, errNotSent)
	require.ErrorContains(t, err, "auto-save is unchanged")
	require.ErrorContains(t, err, "try again later")
	require.NotContains(t, err.Error(), "save-on")
}

func TestDownloader_SaveOffMayHaveBeenSent(t *testing.T) {
	tests := []struct {
		name string
		// saveOff and flush are the errors of the RPCs. SaveAllFlush is only called if saveOff is nil.
		saveOff error
		flush   error
	}{
		{name: "older agent", saveOff: status.Error(codes.Unknown, "not connected to the rcon server"), flush: nil},
		{name: "connection to the agent is lost", saveOff: status.Error(codes.Unavailable, "EOF"), flush: nil},
		{name: "cancelled", saveOff: status.Error(codes.Canceled, "context canceled"), flush: nil},
		{name: "failure after save-off", saveOff: nil, flush: status.Error(codes.FailedPrecondition, "refused")},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: an agent whose SaveOff or SaveAllFlush fails, and then also SaveOn
			ma := new(MockAgentClient)
			if tt.saveOff != nil {
				ma.On("SaveOff", mock.Anything, mock.Anything, mock.Anything).Return(nil, tt.saveOff)
			} else {
				ma.On("SaveOff", mock.Anything, mock.Anything, mock.Anything).Return(&agent.SaveOffResponse{}, nil)
				ma.On("SaveAllFlush", mock.Anything, mock.Anything, mock.Anything).Return(nil, tt.flush)
			}
			expectSaveOn(ma, errFailed)

			// When: a download runs
			err := runWithAgent(t, ma)

			// Then: save-on was sent and its failure is reported
			require.ErrorIs(t, err, errFailed)
			require.ErrorContains(t, err, staysDisabled)
			require.NotErrorIs(t, err, ErrNotAcceptingCommands)
		})
	}
}
