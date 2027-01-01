package server

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/constants"
	"github.com/kmdkuk/mcing/pkg/proto"
	"github.com/kmdkuk/mcing/pkg/rcon"
)

// answeringConsole records the commands and answers each of them with response.
func answeringConsole(commands *[]string, response func(cmd string) string) *MockConsole {
	var last string
	return &MockConsole{
		WriteFunc: func(cmd string) (int, error) {
			*commands = append(*commands, cmd)
			last = cmd
			return 1, nil
		},
		ReadFunc: func() (string, int, error) {
			return response(last), 1, nil
		},
	}
}

func newSyncTestService(conn rcon.Console, dataPath string) *agentService {
	return &agentService{
		UnimplementedAgentServer: proto.UnimplementedAgentServer{},
		logger:                   zap.NewNop(),
		conn:                     conn,
		dataPath:                 dataPath,
		stopper:                  nil,
		running:                  nil,
		storageMu:                &sync.Mutex{},
	}
}

func TestSyncOpsMode(t *testing.T) {
	tempDir := t.TempDir()
	err := os.WriteFile(filepath.Join(tempDir, constants.OpsName), []byte(`[{"name":"alice"}]`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name string
		req  *proto.SyncOpsRequest
		want []string
	}{
		{
			name: "merge adds only",
			req:  &proto.SyncOpsRequest{Users: []string{"bob"}, Mode: proto.SyncMode_SYNC_MODE_MERGE},
			want: []string{"op bob"},
		},
		{
			name: "merge with no users",
			req:  &proto.SyncOpsRequest{Users: nil, Mode: proto.SyncMode_SYNC_MODE_MERGE},
			want: nil,
		},
		{
			name: "strict adds and removes",
			req:  &proto.SyncOpsRequest{Users: []string{"bob"}, Mode: proto.SyncMode_SYNC_MODE_STRICT},
			want: []string{"op bob", "deop alice"},
		},
		{
			name: "strict with no users",
			req:  &proto.SyncOpsRequest{Users: nil, Mode: proto.SyncMode_SYNC_MODE_STRICT},
			want: []string{"deop alice"},
		},
		{
			name: "mode not set",
			req:  &proto.SyncOpsRequest{Users: []string{"bob"}, Mode: 0},
			want: []string{"op bob"},
		},
		{
			name: "unknown mode",
			req:  &proto.SyncOpsRequest{Users: []string{"bob"}, Mode: proto.SyncMode(99)},
			want: []string{"op bob"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: alice is an operator
			var commands []string
			s := newSyncTestService(answeringConsole(&commands, func(string) string { return "" }), tempDir)

			// When: syncing
			_, err := s.SyncOps(context.Background(), tt.req)
			// Then: exactly these commands are run
			if err != nil {
				t.Fatalf("SyncOps() error = %v", err)
			}
			if !slices.Equal(commands, tt.want) {
				t.Errorf("commands = %q, want %q", commands, tt.want)
			}
		})
	}
}

type whitelistModeCase struct {
	name      string
	whitelist string // white-list in server.properties
	req       *proto.SyncWhitelistRequest
	want      []string
}

func whitelistModeCases() []whitelistModeCase {
	const (
		merge  = proto.SyncMode_SYNC_MODE_MERGE
		strict = proto.SyncMode_SYNC_MODE_STRICT
	)
	bob := []string{"bob"}

	return []whitelistModeCase{
		{
			name:      "merge adds only",
			whitelist: "true",
			req:       &proto.SyncWhitelistRequest{Enabled: true, Users: bob, Mode: merge},
			want:      []string{"whitelist list", "whitelist add bob"},
		},
		{
			name:      "merge with no users",
			whitelist: "true",
			req:       &proto.SyncWhitelistRequest{Enabled: true, Users: nil, Mode: merge},
			want:      []string{"whitelist list"},
		},
		{
			name:      "strict adds and removes",
			whitelist: "true",
			req:       &proto.SyncWhitelistRequest{Enabled: true, Users: bob, Mode: strict},
			want:      []string{"whitelist list", "whitelist add bob", "whitelist remove alice"},
		},
		{
			name:      "strict with no users",
			whitelist: "true",
			req:       &proto.SyncWhitelistRequest{Enabled: true, Users: nil, Mode: strict},
			want:      []string{"whitelist list", "whitelist remove alice"},
		},
		{
			name:      "mode not set",
			whitelist: "true",
			req:       &proto.SyncWhitelistRequest{Enabled: true, Users: bob, Mode: 0},
			want:      []string{"whitelist list", "whitelist add bob"},
		},
		{
			name:      "unknown mode",
			whitelist: "true",
			req:       &proto.SyncWhitelistRequest{Enabled: true, Users: bob, Mode: proto.SyncMode(99)},
			want:      []string{"whitelist list", "whitelist add bob"},
		},
		{
			name:      "merge disables",
			whitelist: "true",
			req:       &proto.SyncWhitelistRequest{Enabled: false, Users: bob, Mode: merge},
			want:      []string{"whitelist off"},
		},
		{
			name:      "strict disables",
			whitelist: "true",
			req:       &proto.SyncWhitelistRequest{Enabled: false, Users: bob, Mode: strict},
			want:      []string{"whitelist off"},
		},
		{
			name:      "merge enables first",
			whitelist: "false",
			req:       &proto.SyncWhitelistRequest{Enabled: true, Users: bob, Mode: merge},
			want:      []string{"whitelist on", "whitelist list", "whitelist add bob"},
		},
		{
			name:      "strict enables first",
			whitelist: "false",
			req:       &proto.SyncWhitelistRequest{Enabled: true, Users: bob, Mode: strict},
			want:      []string{"whitelist on", "whitelist list", "whitelist add bob", "whitelist remove alice"},
		},
	}
}

func TestSyncWhitelistMode(t *testing.T) {
	for _, tt := range whitelistModeCases() {
		t.Run(tt.name, func(t *testing.T) {
			// Given: alice is whitelisted
			tempDir := t.TempDir()
			err := os.WriteFile(
				filepath.Join(tempDir, constants.ServerPropsName),
				[]byte("white-list="+tt.whitelist),
				0o600,
			)
			if err != nil {
				t.Fatal(err)
			}
			var commands []string
			s := newSyncTestService(answeringConsole(&commands, func(cmd string) string {
				if cmd == "whitelist list" {
					return "There are 1 whitelisted players: alice"
				}
				return ""
			}), tempDir)

			// When: syncing
			_, err = s.SyncWhitelist(context.Background(), tt.req)
			// Then: exactly these commands are run
			if err != nil {
				t.Fatalf("SyncWhitelist() error = %v", err)
			}
			if !slices.Equal(commands, tt.want) {
				t.Errorf("commands = %q, want %q", commands, tt.want)
			}
		})
	}
}
