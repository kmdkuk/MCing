package rcon

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestResponseOfSeveralPackets(t *testing.T) {
	tests := []struct {
		length  int
		markers int
	}{
		{length: 0, markers: 0},
		{length: maxPacketLength - 1, markers: 0},
		{length: maxPacketLength, markers: 1},
		{length: maxPacketLength + 1, markers: 1},
		{length: 2 * maxPacketLength, markers: 1},
		{length: 2*maxPacketLength + 1, markers: 1},
	}
	for _, tt := range tests {
		t.Run(fmt.Sprintf("%d bytes", tt.length), func(t *testing.T) {
			// Given: a server that splits the output of a command into packets
			output := strings.Repeat("0123456789", tt.length/10+1)[:tt.length]
			server := startFakeServer(t, alwaysReply)
			server.setOutput("long", output)
			console := NewReconnectingConsole(zap.NewNop(), dialer(server.address()))

			// When: that command and another one run
			resp, err := exec(console, "long")
			respNext, errNext := exec(console, "next")

			// Then: the response is complete
			require.NoError(t, err)
			assert.Equal(t, output, resp)
			// Then: the next command gets its own response on the same connection
			require.NoError(t, errNext)
			assert.Equal(t, "next", respNext)
			assert.Equal(t, 1, server.connections())
			// Then: the marker is sent only after a full packet
			assert.Equal(t, tt.markers, server.received()[endMarkerCommand])
		})
	}
}

func TestListManyPlayers(t *testing.T) {
	// Given: a server with 300 players, whose names do not fit in one packet
	players := make([]string, 300)
	for i := range players {
		players[i] = fmt.Sprintf("player_%07d", i)
	}
	names := strings.Join(players, ", ")
	server := startFakeServer(t, alwaysReply)
	server.setOutput("list", "There are 300 of a max of 500 players online: "+names)
	server.setOutput("whitelist list", "There are 300 whitelisted player(s): "+names)
	console := NewReconnectingConsole(zap.NewNop(), dialer(server.address()))

	// When: the players and the whitelist are listed
	list, errList := ListPlayers(console)
	whitelist, errWhitelist := ListWhitelist(console)

	// Then: both have all players
	require.NoError(t, errList)
	assert.Equal(t, PlayerList{Online: 300, Max: 500, Players: players}, list)
	require.NoError(t, errWhitelist)
	assert.Equal(t, players, whitelist)
}

func TestResponseWithNonASCII(t *testing.T) {
	tests := []struct {
		name   string
		output string
	}{
		{
			name:   "under 4096 characters but over 4096 bytes",
			output: strings.Repeat("あ", 2000),
		},
		{
			name:   "full packet with formatting codes (2-byte UTF-8)",
			output: strings.Repeat("§a", maxPacketLength/2),
		},
		{
			name:   "full packet with 3-byte UTF-8 characters (12288 bytes)",
			output: strings.Repeat("あ", maxPacketLength),
		},
		{
			name:   "multiple packets with formatting codes",
			output: strings.Repeat("§a", maxPacketLength/2) + "§bextra",
		},
		{
			name:   "multiple packets with 3-byte UTF-8 characters",
			output: strings.Repeat("あ", maxPacketLength+50),
		},
		{
			name:   "multiple packets with 4-byte UTF-8 characters (surrogate pairs)",
			output: strings.Repeat("😀", maxPacketLength/2+10),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a server returning a non-ASCII response whose UTF-8 packet exceeds 4096 bytes
			server := startFakeServer(t, alwaysReply)
			server.setOutput("long", tt.output)
			console := NewReconnectingConsole(zap.NewNop(), dialer(server.address()))

			// When: that command and another one run
			resp, err := exec(console, "long")
			respNext, errNext := exec(console, "next")

			// Then: the full response is read and the next command reuses the same connection
			require.NoError(t, err)
			assert.Equal(t, tt.output, resp)
			require.NoError(t, errNext)
			assert.Equal(t, "next", respNext)
			assert.Equal(t, 1, server.connections())
		})
	}
}

func TestListManyPlayersWithNonASCII(t *testing.T) {
	// Given: a server with formatted non-ASCII team prefixes pushing the first packet past 4096 bytes
	players := make([]string, 250)
	formatted := make([]string, 250)
	for i := range players {
		name := fmt.Sprintf("§a[チーム]%03dplayer", i)
		formatted[i] = name
		players[i] = fmt.Sprintf("[チーム]%03dplayer", i)
	}
	server := startFakeServer(t, alwaysReply)
	server.setOutput("list", "There are 250 of a max of 500 players online: "+strings.Join(formatted, ", "))
	console := NewReconnectingConsole(zap.NewNop(), dialer(server.address()))

	// When: the players are listed
	list, err := ListPlayers(console)

	// Then: all players are returned without failing on the oversized UTF-8 packet
	require.NoError(t, err)
	assert.Equal(t, PlayerList{Online: 250, Max: 500, Players: players}, list)
}

func TestReconnectAfterIncompleteResponse(t *testing.T) {
	broken := errors.New("broken pipe")
	first := readResult{resp: strings.Repeat("x", maxPacketLength), id: 1, err: nil}
	other := readResult{resp: "other", id: 2, err: nil}
	tests := []struct {
		name      string
		writeErrs []error
		reads     []readResult
		wantErr   string
	}{
		{
			name:      "marker is not sent",
			writeErrs: []error{nil, broken},
			reads:     []readResult{first},
			wantErr:   "broken pipe",
		},
		{
			name:      "read error after the first packet",
			writeErrs: nil,
			reads:     []readResult{first, {resp: "", id: 0, err: broken}},
			wantErr:   "broken pipe",
		},
		{
			name:      "response to another request",
			writeErrs: nil,
			reads:     []readResult{other},
			wantErr:   "another request",
		},
		{
			name:      "response to another request after the first packet",
			writeErrs: nil,
			reads:     []readResult{first, other},
			wantErr:   "another request",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a connection that does not give the complete response
			old := newFakeConn(tt.writeErrs, tt.reads)
			fresh := newFakeConn(nil, []readResult{{resp: "ok", id: 1, err: nil}})
			dial, dials := sequenceDialer(old, fresh)
			console := NewSyncConsole(NewReconnectingConsole(zap.NewNop(), dial))

			// When: the command and the next one run
			resp, err := exec(console, "long")
			respNext, errNext := exec(console, "next")

			// Then: the partial response is not returned
			require.ErrorContains(t, err, tt.wantErr)
			assert.Empty(t, resp)
			// Then: the next command uses a new connection
			require.NoError(t, errNext)
			assert.Equal(t, "ok", respNext)
			assert.Equal(t, 2, *dials)
			assert.True(t, old.closed)
		})
	}
}
