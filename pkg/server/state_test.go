package server

import (
	"context"
	"errors"
	"testing"

	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/proto"
)

func TestGetServerState(t *testing.T) {
	running := func(r bool, err error) func(context.Context) (bool, error) {
		return func(context.Context) (bool, error) { return r, err }
	}
	tests := []struct {
		name     string
		running  func(context.Context) (bool, error)
		want     proto.ServerState
		wantCode codes.Code
	}{
		{name: "without auto-pause", running: nil, want: proto.ServerState_SERVER_STATE_RUNNING, wantCode: codes.OK},
		{
			name:     "running",
			running:  running(true, nil),
			want:     proto.ServerState_SERVER_STATE_RUNNING,
			wantCode: codes.OK,
		},
		{
			name:     "sleeping",
			running:  running(false, nil),
			want:     proto.ServerState_SERVER_STATE_SLEEPING,
			wantCode: codes.OK,
		},
		{
			name:     "unknown",
			running:  running(false, errors.New("connection refused")),
			want:     proto.ServerState_SERVER_STATE_UNSPECIFIED,
			wantCode: codes.Unavailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: an agent without an RCON connection
			s := NewAgentService(zap.NewNop(), nil, nil, tt.running)

			// When: the state is asked
			res, err := s.GetServerState(context.Background(), &proto.GetServerStateRequest{})

			// Then: it is reported, or the request fails
			if status.Code(err) != tt.wantCode {
				t.Fatalf("GetServerState() error = %v, want code %v", err, tt.wantCode)
			}
			if got := res.GetState(); got != tt.want {
				t.Errorf("GetServerState() = %v, want %v", got, tt.want)
			}
		})
	}
}
