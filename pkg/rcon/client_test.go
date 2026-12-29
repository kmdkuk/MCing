package rcon

import (
	"bufio"
	"encoding/binary"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewConnAuthFailure(t *testing.T) {
	// Given: an RCON server that rejects wrong passwords
	server := startFakeServer(t, alwaysReply)

	// When: dialing with the wrong password
	conn, err := NewConn(server.address(), "wrong-password")

	// Then: authentication fails with ErrAuthFailed
	require.ErrorIs(t, err, ErrAuthFailed)
	assert.Nil(t, conn)
}

func TestNewConnSkipsEmptyPreAuthPacket(t *testing.T) {
	// Given: an RCON server that sends an empty response packet before the auth response
	var lc net.ListenConfig
	listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	var wg sync.WaitGroup
	wg.Go(func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		id, _, readErr := readPacket(conn)
		if readErr != nil {
			return
		}
		_ = writePacket(conn, id, packetResponse, "")
		_ = writePacket(conn, id, packetAuthResponse, "")
	})
	t.Cleanup(wg.Wait)

	// When: dialing the server
	console, err := NewConn(listener.Addr().String(), fakePassword)

	// Then: authentication succeeds
	require.NoError(t, err)
	require.NoError(t, console.Close())
}

func TestNewConnInvalidAuthResponse(t *testing.T) {
	// Given: a server that never sends an auth response packet type
	var lc net.ListenConfig
	listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	var wg sync.WaitGroup
	wg.Go(func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		id, _, readErr := readPacket(conn)
		if readErr != nil {
			return
		}
		_ = writePacket(conn, id, packetResponse, "")
		_ = writePacket(conn, id, packetResponse, "")
	})
	t.Cleanup(wg.Wait)

	// When: dialing the server
	console, err := NewConn(listener.Addr().String(), fakePassword)

	// Then: authentication fails with ErrInvalidAuthResponse
	require.ErrorIs(t, err, ErrInvalidAuthResponse)
	assert.Nil(t, console)
}

func TestRemoteConsoleCommandTooLong(t *testing.T) {
	// Given: a connected RCON client
	server := startFakeServer(t, alwaysReply)
	console, err := NewConn(server.address(), fakePassword)
	require.NoError(t, err)
	t.Cleanup(func() { _ = console.Close() })

	// When: writing a command longer than maxCommandBytes
	_, err = console.Write(strings.Repeat("a", maxCommandBytes+1))

	// Then: it fails with ErrCommandTooLong and does not send anything
	require.ErrorIs(t, err, ErrCommandTooLong)
	assert.Empty(t, server.received())

	// When: writing a command at the exact limit
	id, err := console.Write(strings.Repeat("b", maxCommandBytes))
	require.NoError(t, err)
	resp, respID, err := console.Read()
	require.NoError(t, err)
	assert.Equal(t, id, respID)
	assert.Equal(t, strings.Repeat("b", maxCommandBytes), resp)
}

func TestRemoteConsoleReadErrors(t *testing.T) {
	tests := []struct {
		name    string
		payload []byte
		wantErr error
	}{
		{
			name: "packet smaller than minimum size",
			payload: func() []byte {
				var buf [packetLengthFieldSize]byte
				binary.LittleEndian.PutUint32(buf[:], minPacketSize-1)
				return buf[:]
			}(),
			wantErr: ErrUnexpectedFormat,
		},
		{
			name: "packet larger than maxResponsePacketSize",
			payload: func() []byte {
				var buf [packetLengthFieldSize]byte
				binary.LittleEndian.PutUint32(buf[:], maxResponsePacketSize+1)
				return buf[:]
			}(),
			wantErr: ErrResponseTooLong,
		},
		{
			name: "packet missing null terminator",
			payload: func() []byte {
				const size = minPacketSize + 2
				buf := make([]byte, packetLengthFieldSize+size)
				binary.LittleEndian.PutUint32(buf[0:4], size)
				binary.LittleEndian.PutUint32(buf[4:8], 1)
				binary.LittleEndian.PutUint32(buf[8:12], 0)
				copy(buf[12:], "abcd")
				return buf
			}(),
			wantErr: ErrUnexpectedFormat,
		},
		{
			name: "unexpected packet type",
			payload: func() []byte {
				const size = minPacketSize
				buf := make([]byte, packetLengthFieldSize+size)
				binary.LittleEndian.PutUint32(buf[0:4], size)
				binary.LittleEndian.PutUint32(buf[4:8], 1)
				binary.LittleEndian.PutUint32(buf[8:12], uint32(packetTypeAuthResponse))
				return buf
			}(),
			wantErr: ErrUnexpectedFormat,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a peer writing malformed bytes
			clientConn, serverConn := net.Pipe()
			t.Cleanup(func() {
				_ = clientConn.Close()
				_ = serverConn.Close()
			})
			console := &RemoteConsole{
				conn:   clientConn,
				reader: bufio.NewReader(clientConn),
				readMu: sync.Mutex{},
				reqID:  atomic.Int32{},
			}
			go func() {
				_, _ = serverConn.Write(tt.payload)
			}()

			// When: reading a packet
			_, _, err := console.Read()

			// Then: the expected protocol error is returned
			require.ErrorIs(t, err, tt.wantErr)
		})
	}
}

func TestRemoteConsoleFragmentedAndCoalescedReads(t *testing.T) {
	// Given: two non-ASCII packets sent with fragmented writes and coalesced bytes
	clientConn, serverConn := net.Pipe()
	t.Cleanup(func() {
		_ = clientConn.Close()
		_ = serverConn.Close()
	})
	console := &RemoteConsole{
		conn:   clientConn,
		reader: bufio.NewReader(clientConn),
		readMu: sync.Mutex{},
		reqID:  atomic.Int32{},
	}

	firstBody := strings.Repeat("あ", maxPacketLength)
	secondBody := "§a完了"
	go func() {
		// Write the first packet in tiny chunks to exercise partial header and body reads.
		var firstBuf strings.Builder
		_ = writePacket(&firstBuf, 7, packetResponse, firstBody)
		rawFirst := []byte(firstBuf.String())
		// Send 2 bytes, then 2 bytes (splitting the 4-byte length), then the rest together with the second packet.
		_, _ = serverConn.Write(rawFirst[:2])
		_, _ = serverConn.Write(rawFirst[2:4])
		var tail strings.Builder
		tail.Write(rawFirst[4:])
		_ = writePacket(&tail, 7, packetResponse, secondBody)
		_, _ = serverConn.Write([]byte(tail.String()))
	}()

	// When: reading both packets
	gotFirst, idFirst, err := console.Read()
	require.NoError(t, err)
	gotSecond, idSecond, err := console.Read()
	require.NoError(t, err)

	// Then: both packets are reassembled intact
	assert.Equal(t, 7, idFirst)
	assert.Equal(t, firstBody, gotFirst)
	assert.Equal(t, 7, idSecond)
	assert.Equal(t, secondBody, gotSecond)
}
