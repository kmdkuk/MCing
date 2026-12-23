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

func TestReconnectAfterMarkerWriteError(t *testing.T) {
	// Given: a connection that breaks after the first full packet
	broken := errors.New("broken pipe")
	full := strings.Repeat("x", maxPacketLength)
	old := newFakeConn([]error{nil, broken}, []readResult{{resp: full, id: 1, err: nil}})
	fresh := newFakeConn(nil, []readResult{{resp: "ok", id: 1, err: nil}})
	dial, dials := sequenceDialer(old, fresh)
	console := NewReconnectingConsole(zap.NewNop(), dial)

	// When: the command and the next one run
	_, err := exec(console, "long")
	resp, errNext := exec(console, "next")

	// Then: the partial response is not returned as a success, and the next command reconnects
	require.ErrorIs(t, err, broken)
	require.NoError(t, errNext)
	assert.Equal(t, "ok", resp)
	assert.Equal(t, 2, *dials)
}
