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

func TestGetTickRate(t *testing.T) {
	tests := []struct {
		name     string
		out      string
		writeErr error
		want     float64
		wantCode codes.Code
	}{
		{name: "value", out: "TPS from last 1m, 5m, 15m: 19.5, 20.0, 20.0", want: 19.5, wantCode: codes.OK},
		{name: "unsupported server", out: "Unknown or incomplete command", wantCode: codes.Unimplemented},
		{name: "other error", writeErr: errors.New("write error"), wantCode: codes.Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a server that answers as the case says
			mock := &MockConsole{
				WriteFunc: func(_ string) (int, error) {
					return 1, tt.writeErr
				},
				ReadFunc: func() (string, int, error) {
					return tt.out, 1, nil
				},
			}
			s := NewAgentService(zap.NewNop(), mock, nil, nil)

			// When: the tick rate is requested
			res, err := s.GetTickRate(context.Background(), &proto.GetTickRateRequest{})

			// Then: the value or the code of the error is returned
			if status.Code(err) != tt.wantCode {
				t.Fatalf("GetTickRate() error = %v, want code %v", err, tt.wantCode)
			}
			if res.GetTicksPerSecond() != tt.want {
				t.Errorf("GetTickRate() = %v, want %v", res.GetTicksPerSecond(), tt.want)
			}
		})
	}
}
