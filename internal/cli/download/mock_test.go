package download

import (
	"context"
	"io"

	"github.com/stretchr/testify/mock"
	"google.golang.org/grpc"

	agent "github.com/kmdkuk/mcing/pkg/proto"
)

// MockKubeExecutor mocks kube.Executor.
type MockKubeExecutor struct {
	mock.Mock
}

//nolint:errcheck // mock implementation
func (m *MockKubeExecutor) PortForward(
	_ context.Context,
	namespace, podName string,
	remotePort int,
	out, errOut io.Writer,
) (int, chan struct{}, error) {
	args := m.Called(namespace, podName, remotePort, out, errOut)
	return args.Int(0), args.Get(1).(chan struct{}), args.Error(2)
}

func (m *MockKubeExecutor) Exec(
	ctx context.Context,
	namespace, podName, container string,
	cmd []string,
	stdin io.Reader,
	out, errOut io.Writer,
) error {
	args := m.Called(ctx, namespace, podName, container, cmd, stdin, out, errOut)
	return args.Error(0)
}

// MockAgentClient mocks AgentClient.
type MockAgentClient struct {
	mock.Mock
	agent.AgentClient // Embed interface
}

//nolint:errcheck // mock implementation
func (m *MockAgentClient) SaveOff(
	ctx context.Context,
	in *agent.SaveOffRequest,
	opts ...grpc.CallOption,
) (*agent.SaveOffResponse, error) {
	args := m.Called(ctx, in, opts)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.SaveOffResponse), args.Error(1)
}

//nolint:errcheck // mock implementation
func (m *MockAgentClient) SaveAllFlush(
	ctx context.Context,
	in *agent.SaveAllFlushRequest,
	opts ...grpc.CallOption,
) (*agent.SaveAllFlushResponse, error) {
	args := m.Called(ctx, in, opts)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.SaveAllFlushResponse), args.Error(1)
}

//nolint:errcheck // mock implementation
func (m *MockAgentClient) SaveOn(
	ctx context.Context,
	in *agent.SaveOnRequest,
	opts ...grpc.CallOption,
) (*agent.SaveOnResponse, error) {
	args := m.Called(ctx, in, opts)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.SaveOnResponse), args.Error(1)
}

//nolint:errcheck // mock implementation
func (m *MockAgentClient) GetServerState(
	ctx context.Context,
	in *agent.GetServerStateRequest,
	opts ...grpc.CallOption,
) (*agent.GetServerStateResponse, error) {
	args := m.Called(ctx, in, opts)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*agent.GetServerStateResponse), args.Error(1)
}
