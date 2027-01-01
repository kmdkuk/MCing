package server

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

const secretText = "secret text"

func TestPlayerCommands(t *testing.T) {
	calls := []struct {
		name   string
		player string
		call   func(agentService) (string, error)
	}{
		{
			name:   "kick",
			player: "alice",
			call: func(s agentService) (string, error) {
				res, err := s.Kick(context.Background(), &proto.KickRequest{Player: "alice", Reason: secretText})
				return res.GetOutput(), err
			},
		},
		{
			name:   "say",
			player: "",
			call: func(s agentService) (string, error) {
				res, err := s.Say(context.Background(), &proto.SayRequest{Message: secretText})
				return res.GetOutput(), err
			},
		},
		{
			name:   "tell",
			player: "alice",
			call: func(s agentService) (string, error) {
				res, err := s.Tell(context.Background(), &proto.TellRequest{Player: "alice", Message: secretText})
				return res.GetOutput(), err
			},
		},
	}
	results := []struct {
		name     string
		output   string
		writeErr error
		code     codes.Code
	}{
		{name: "success", output: "output", writeErr: nil, code: codes.OK},
		{name: "invalid argument", output: "", writeErr: rcon.ErrCommandTooLong, code: codes.InvalidArgument},
		{name: "other error", output: "", writeErr: errors.New("write error"), code: codes.Unknown},
	}

	for _, c := range calls {
		for _, r := range results {
			t.Run(c.name+" "+r.name, func(t *testing.T) {
				// Given: a server that returns the output or fails
				core, logs := observer.New(zapcore.DebugLevel)
				s := newPlayerCommandService(zap.New(core), r.output, r.writeErr)

				// When: the RPC is called
				out, err := c.call(s)

				// Then: the code and the output are returned, and only a success is logged
				if status.Code(err) != r.code {
					t.Errorf("code = %v, want %v (error: %v)", status.Code(err), r.code, err)
				}
				if out != r.output {
					t.Errorf("output = %q, want %q", out, r.output)
				}
				if r.code == codes.OK {
					assertCommandLog(t, logs, c.name, c.player)
				} else if logs.Len() != 0 {
					t.Errorf("unexpected logs: %v", logs.All())
				}
			})
		}
	}
}

func TestPlayerCommandsPlayerNotFound(t *testing.T) {
	calls := []struct {
		name string
		call func(agentService) error
	}{
		{
			name: "kick",
			call: func(s agentService) error {
				_, err := s.Kick(context.Background(), &proto.KickRequest{Player: "alice", Reason: ""})
				return err
			},
		},
		{
			name: "tell",
			call: func(s agentService) error {
				_, err := s.Tell(context.Background(), &proto.TellRequest{Player: "alice", Message: secretText})
				return err
			},
		},
	}

	for _, c := range calls {
		t.Run(c.name, func(t *testing.T) {
			// Given: a server without the player
			core, logs := observer.New(zapcore.DebugLevel)
			s := newPlayerCommandService(zap.New(core), "No player was found", nil)

			// When: the RPC is called
			err := c.call(s)

			// Then: it returns NotFound and logs nothing
			if status.Code(err) != codes.NotFound {
				t.Errorf("code = %v, want %v (error: %v)", status.Code(err), codes.NotFound, err)
			}
			if logs.Len() != 0 {
				t.Errorf("unexpected logs: %v", logs.All())
			}
		})
	}
}

// The gRPC interceptor logs the errors, so they must not contain the message or the reason.
func TestPlayerCommandsInvalidText(t *testing.T) {
	calls := map[string]func(agentService, string) error{
		"kick": func(s agentService, text string) error {
			_, err := s.Kick(context.Background(), &proto.KickRequest{Player: "alice", Reason: text})
			return err
		},
		"say": func(s agentService, text string) error {
			_, err := s.Say(context.Background(), &proto.SayRequest{Message: text})
			return err
		},
		"tell": func(s agentService, text string) error {
			_, err := s.Tell(context.Background(), &proto.TellRequest{Player: "alice", Message: text})
			return err
		},
	}
	texts := map[string]string{
		"control character": secretText + "\n",
		"too long":          strings.Repeat(secretText, 30),
	}

	for command, call := range calls {
		for name, text := range texts {
			t.Run(command+" "+name, func(t *testing.T) {
				// Given: a running server
				core, logs := observer.New(zapcore.DebugLevel)
				s := newPlayerCommandService(zap.New(core), "", nil)

				// When: the RPC is called with an invalid text
				err := call(s, text)

				// Then: it returns InvalidArgument without the text and logs nothing
				if status.Code(err) != codes.InvalidArgument {
					t.Errorf("code = %v, want %v (error: %v)", status.Code(err), codes.InvalidArgument, err)
				}
				if err != nil && strings.Contains(err.Error(), secretText) {
					t.Errorf("error contains the text: %v", err)
				}
				if logs.Len() != 0 {
					t.Errorf("unexpected logs: %v", logs.All())
				}
			})
		}
	}
}

func newPlayerCommandService(logger *zap.Logger, output string, writeErr error) agentService {
	return agentService{
		UnimplementedAgentServer: proto.UnimplementedAgentServer{},
		logger:                   logger,
		conn: &MockConsole{
			WriteFunc: func(_ string) (int, error) {
				return 1, writeErr
			},
			ReadFunc: func() (string, int, error) {
				return output, 1, nil
			},
		},
		dataPath:  "",
		stopper:   nil,
		running:   nil,
		storageMu: &sync.Mutex{},
	}
}

// assertCommandLog checks that the command and the player, but not the text, are logged.
func assertCommandLog(t *testing.T, logs *observer.ObservedLogs, command, player string) {
	t.Helper()
	entries := logs.All()
	if len(entries) != 1 || entries[0].Level != zapcore.InfoLevel {
		t.Fatalf("logs = %v, want one info log", entries)
	}
	fields := entries[0].ContextMap()
	if fields["command"] != command {
		t.Errorf("command = %v, want %v", fields["command"], command)
	}
	if got, ok := fields["player"]; ok != (player != "") || (ok && got != player) {
		t.Errorf("player = %v, want %q", got, player)
	}
	if logged := fmt.Sprint(entries[0].Message, fields); strings.Contains(logged, secretText) {
		t.Errorf("log contains the text: %s", logged)
	}
}
