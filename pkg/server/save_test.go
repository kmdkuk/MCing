package server

import (
	"context"
	"errors"
	"io"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

func TestSaveOffNotConnected(t *testing.T) {
	// Given: a server that refuses RCON connections
	console := rcon.NewReconnectingConsole(zap.NewNop(), func() (rcon.Conn, error) {
		return nil, syscall.ECONNREFUSED
	})
	s := NewAgentService(zap.NewNop(), rcon.NewSyncConsole(console), nil, nil)

	// When: SaveOff is called
	_, err := s.SaveOff(context.Background(), &proto.SaveOffRequest{})

	// Then: the code tells that save-off was not sent, and the message tells why
	require.Equal(t, codes.FailedPrecondition, status.Code(err), "error: %v", err)
	assert.Contains(t, err.Error(), syscall.ECONNREFUSED.Error())
}

func TestSaveOff(t *testing.T) {
	tests := []struct {
		name     string
		writeErr error
		readErr  error
		want     codes.Code
	}{
		{name: "success", writeErr: nil, readErr: nil, want: codes.OK},
		// The server may have received save-off in these cases.
		{name: "write error", writeErr: errors.New("broken pipe"), readErr: nil, want: codes.Unknown},
		{name: "no response", writeErr: nil, readErr: io.EOF, want: codes.Unknown},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a connected server that answers as the case says
			var sent []string
			s := NewAgentService(zap.NewNop(), &MockConsole{
				WriteFunc: func(cmd string) (int, error) {
					sent = append(sent, cmd)
					return 1, tt.writeErr
				},
				ReadFunc: func() (string, int, error) {
					return "", 1, tt.readErr
				},
			}, nil, nil)

			// When: SaveOff is called
			_, err := s.SaveOff(context.Background(), &proto.SaveOffRequest{})

			// Then: the code does not claim that save-off was not sent
			assert.Equal(t, tt.want, status.Code(err), "error: %v", err)
			assert.Equal(t, []string{"save-off"}, sent)
		})
	}
}
