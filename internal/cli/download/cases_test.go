package download

import (
	"context"
	"errors"

	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	agent "github.com/kmdkuk/mcing/pkg/proto"
)

var errFailed = errors.New("failed")

//nolint:funlen // table of cases
func downloadCases() []downloadCase {
	return []downloadCase{
		{
			name:      "Success",
			minecraft: newMinecraft([]string{"logs"}),
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				expectServerState(ma, agent.ServerState_SERVER_STATE_RUNNING, nil)
				expectSaveOffAndFlush(ma)
				expectTar(mk, []string{"session.lock", "logs"}, nil)
				expectSaveOn(ma, nil)
			},
			fileExists:       true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
			expectedErr:      false,
			errIs:            nil,
		},
		{
			name:      "PortForward Failure",
			minecraft: newMinecraft([]string{"logs"}),
			setupMocks: func(mk *MockKubeExecutor, _ *MockAgentClient) {
				expectPortForward(mk, errFailed)
			},
			expectedErr:      true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
			errIs:            nil,
			fileExists:       false,
		},
		{
			name:      "Sleeping Server (AutoPause Enabled)",
			minecraft: withAutoPause(newMinecraft([]string{"logs"})),
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				expectServerState(ma, agent.ServerState_SERVER_STATE_SLEEPING, nil)
				// No save-off or save-on: only tar runs.
				expectTar(mk, []string{"session.lock", "logs"}, nil)
			},
			fileExists:       true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
			expectedErr:      false,
			errIs:            nil,
		},
		{
			name:      "Not Sleeping Server (Connection Error)",
			minecraft: withAutoPause(newMinecraft([]string{"logs"})),
			setupMocks: func(mk *MockKubeExecutor, _ *MockAgentClient) {
				expectPortForward(mk, errFailed)
			},
			expectedErr:      true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
			errIs:            nil,
			fileExists:       false,
		},
		{
			name:      "Older Agent Is Treated As Running",
			minecraft: withAutoPause(newMinecraft(nil)),
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				expectServerState(ma, 0, status.Error(codes.Unimplemented, "unknown method"))
				expectSaveOffAndFlush(ma)
				expectTar(mk, []string{"session.lock"}, nil)
				expectSaveOn(ma, nil)
			},
			fileExists:       true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
			expectedErr:      false,
			errIs:            nil,
		},
		{
			name:      "Unknown Server State",
			minecraft: withAutoPause(newMinecraft(nil)),
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				// Neither save-off nor tar runs.
				expectServerState(ma, 0, status.Error(codes.Unavailable, "connection refused"))
			},
			expectedErr:      true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
			errIs:            nil,
			fileExists:       false,
		},
		{
			name:      "Unspecified Server State",
			minecraft: newMinecraft(nil),
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				expectServerState(ma, agent.ServerState_SERVER_STATE_UNSPECIFIED, nil)
			},
			expectedErr:      true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
			errIs:            nil,
			fileExists:       false,
		},
		{
			name:      "Suspended Server",
			minecraft: newMinecraft(nil),
			replicas:  new(int32),
			setupMocks: func(_ *MockKubeExecutor, _ *MockAgentClient) {
				// Nothing is executed in the Pod.
			},
			expectedErr:      true,
			errIs:            ErrSuspended,
			options:          nil,
			cancelAfterFlush: false,
			fileExists:       false,
		},
		{
			name:      "SaveOff Failure Re-enables Auto-save",
			minecraft: newMinecraft(nil),
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				expectServerState(ma, agent.ServerState_SERVER_STATE_RUNNING, nil)
				ma.On("SaveOff", mock.Anything, mock.Anything, mock.Anything).Return(nil, errFailed)
				// save-off may have reached the server, so save-on is sent anyway.
				expectSaveOn(ma, nil)
			},
			expectedErr:      true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
			errIs:            nil,
			fileExists:       false,
		},
		{
			name:      "SaveAllFlush Failure Re-enables Auto-save",
			minecraft: newMinecraft(nil),
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				expectServerState(ma, agent.ServerState_SERVER_STATE_RUNNING, nil)
				ma.On("SaveOff", mock.Anything, mock.Anything, mock.Anything).
					Return(&agent.SaveOffResponse{}, nil)
				ma.On("SaveAllFlush", mock.Anything, mock.Anything, mock.Anything).Return(nil, errFailed)
				expectSaveOn(ma, nil)
			},
			expectedErr:      true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
			errIs:            nil,
			fileExists:       false,
		},
		{
			name:      "Tar Failure Re-enables Auto-save",
			minecraft: newMinecraft([]string{"logs"}),
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				expectServerState(ma, agent.ServerState_SERVER_STATE_RUNNING, nil)
				expectSaveOffAndFlush(ma)
				expectTar(mk, []string{"session.lock", "logs"}, errFailed)
				expectSaveOn(ma, nil)
			},
			expectedErr:      true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
			errIs:            nil,
			fileExists:       false,
		},
		{
			name:      "SaveOn Failure Is Reported",
			minecraft: newMinecraft(nil),
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				expectServerState(ma, agent.ServerState_SERVER_STATE_RUNNING, nil)
				expectSaveOffAndFlush(ma)
				expectTar(mk, []string{"session.lock"}, nil)
				expectSaveOn(ma, errFailed)
			},
			expectedErr:      true,
			errIs:            errFailed,
			fileExists:       true,
			replicas:         nil,
			options:          nil,
			cancelAfterFlush: false,
		},
		{
			name:      "Flag Excludes And Container",
			minecraft: newMinecraft([]string{"logs", "cache"}),
			options: func(o *Options) {
				o.Container = "backup"
				o.Excludes = []string{"cache", "*.jar"}
			},
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				expectServerState(ma, agent.ServerState_SERVER_STATE_RUNNING, nil)
				expectSaveOffAndFlush(ma)
				mk.On("Exec", mock.Anything, "default", "mcing-test-mc-0", "backup",
					[]string{
						"tar", "czf", "-", "-C", "/data",
						"--exclude", "session.lock", "--exclude", "logs", "--exclude", "cache", "--exclude", "*.jar",
						".",
					},
					mock.Anything, mock.Anything, mock.Anything).
					Return(nil)
				expectSaveOn(ma, nil)
			},
			fileExists:       true,
			replicas:         nil,
			cancelAfterFlush: false,
			expectedErr:      false,
			errIs:            nil,
		},
		{
			name:      "Interrupted Download Re-enables Auto-save",
			minecraft: newMinecraft(nil),
			setupMocks: func(mk *MockKubeExecutor, ma *MockAgentClient) {
				expectPortForward(mk, nil)
				expectServerState(ma, agent.ServerState_SERVER_STATE_RUNNING, nil)
				expectSaveOffAndFlush(ma)
				// tar is cut off by the signal.
				expectTar(mk, []string{"session.lock"}, context.Canceled)
				// save-on gets its own context, not the cancelled one.
				ma.On("SaveOn", mock.MatchedBy(func(ctx context.Context) bool { return ctx.Err() == nil }),
					mock.Anything, mock.Anything).
					Return(&agent.SaveOnResponse{}, nil).Once()
			},
			cancelAfterFlush: true,
			expectedErr:      true,
			replicas:         nil,
			options:          nil,
			errIs:            nil,
			fileExists:       false,
		},
	}
}
