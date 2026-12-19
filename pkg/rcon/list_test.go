package rcon

import (
	"errors"
	"reflect"
	"testing"
)

func TestListPlayers(t *testing.T) {
	tests := []struct {
		name    string
		out     string
		want    PlayerList
		wantErr bool
	}{
		{
			name: "no players",
			out:  "There are 0 of a max of 20 players online: ",
			want: PlayerList{Online: 0, Max: 20, Players: []string{}},
		},
		{
			name: "players since 1.16",
			out:  "There are 2 of a max of 20 players online: alice, bob",
			want: PlayerList{Online: 2, Max: 20, Players: []string{"alice", "bob"}},
		},
		{
			name: "players from 1.13 to 1.15",
			out:  "There are 1 of a max 20 players online: alice",
			want: PlayerList{Online: 1, Max: 20, Players: []string{"alice"}},
		},
		{
			name: "huge number of players",
			out:  "There are 2147483647 of a max of 2147483647 players online: alice",
			want: PlayerList{Online: 2147483647, Max: 2147483647, Players: []string{"alice"}},
		},
		{
			name: "players before 1.13",
			out:  "There are 2/10 players online:alice, bob",
			want: PlayerList{Online: 2, Max: 10, Players: []string{"alice", "bob"}},
		},
		{
			name: "players on separate lines with format codes",
			out:  "There are §c2§6 of a max of §c5§6 players online:\n§ealice§r\nbob",
			want: PlayerList{Online: 2, Max: 5, Players: []string{"alice", "bob"}},
		},
		{
			name:    "unexpected output",
			out:     "Unknown command",
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &MockConsole{
				WriteFunc: func(cmd string) (int, error) {
					if cmd != "list" {
						t.Errorf("unexpected command: %s", cmd)
					}
					return 1, nil
				},
				ReadFunc: func() (string, int, error) {
					return tt.out, 1, nil
				},
			}
			got, err := ListPlayers(mock)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ListPlayers() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ListPlayers() = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestListPlayersError(t *testing.T) {
	mock := &MockConsole{
		WriteFunc: func(_ string) (int, error) {
			return 0, errors.New("write error")
		},
		ReadFunc: nil,
	}
	if _, err := ListPlayers(mock); err == nil {
		t.Error("ListPlayers() error = nil, want error")
	}
}
