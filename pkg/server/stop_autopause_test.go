package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"syscall"
	"testing"

	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

func TestStopRPCAutoPause(t *testing.T) {
	authErr := errors.New("authentication failed")
	tests := []struct {
		name         string
		saveErr      error
		stopErr      error
		wantErr      error
		wantCommands []string
	}{
		{
			name:         "paused server",
			saveErr:      fmt.Errorf("%w: %w", rcon.ErrNotConnected, syscall.ECONNREFUSED),
			stopErr:      fmt.Errorf("%w: %w", rcon.ErrNotConnected, syscall.ECONNREFUSED),
			wantErr:      nil,
			wantCommands: []string{"save-all flush"},
		},
		{
			name:         "server paused since the last command",
			saveErr:      io.EOF,
			stopErr:      fmt.Errorf("%w: %w", rcon.ErrNotConnected, syscall.ECONNREFUSED),
			wantErr:      nil,
			wantCommands: []string{"save-all flush", "stop"},
		},
		{
			name:         "running server",
			saveErr:      nil,
			stopErr:      nil,
			wantErr:      nil,
			wantCommands: []string{"save-all flush", "stop"},
		},
		{
			name:         "running server that rejects the password",
			saveErr:      authErr,
			stopErr:      authErr,
			wantErr:      authErr,
			wantCommands: []string{"save-all flush", "stop"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a server run by lazymc
			conn := newRecordingConsole()
			conn.SetWriteErr("save-all flush", tt.saveErr)
			conn.SetWriteErr("stop", tt.stopErr)
			s := newTestService(conn)
			s.stopper = NewStopper(zap.NewNop(), conn, true)

			// When: Stop is called
			_, err := s.Stop(context.Background(), &proto.StopRequest{})

			select {
			case <-s.stopper.Requested():
			default:
				t.Error("Requested() is not closed after the Stop RPC")
			}

			// Then: only a refused connection is taken for a paused server
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("Stop() error = %v, want %v", err, tt.wantErr)
			}
			if got := conn.Commands(); !slices.Equal(got, tt.wantCommands) {
				t.Errorf("commands = %v, want %v", got, tt.wantCommands)
			}
		})
	}
}
