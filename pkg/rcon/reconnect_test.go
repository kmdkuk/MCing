package rcon

import (
	"errors"
	"io"
	"os"
	"strconv"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/james4k/rcon"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

func TestReconnectAfterServerCloses(t *testing.T) {
	// Given: a server that closes the connection after the first command
	server := startFakeServer(t, func(cmd string, _ int) reaction {
		if cmd == "first" {
			return replyAndClose
		}
		return reply
	})
	console := NewReconnectingConsole(zap.NewNop(), dialer(server.address()))
	resp, err := exec(console, "first")
	require.NoError(t, err)
	require.Equal(t, "first", resp)
	<-server.closed

	// When: the next two commands run
	_, errSecond := exec(console, "second")
	respThird, errThird := exec(console, "third")

	// Then: the second fails, and the third succeeds on a new connection
	require.Error(t, errSecond)
	require.NoError(t, errThird)
	assert.Equal(t, "third", respThird)
	assert.Equal(t, 2, server.connections())
	// Then: no command is sent twice, and the failed one is not sent again
	assert.Equal(t, map[string]int{"first": 1, "third": 1}, server.received())
}

func TestReconnectDoesNotResend(t *testing.T) {
	// Given: a server that closes the connection when it gets "lost", without an answer
	server := startFakeServer(t, func(cmd string, _ int) reaction {
		if cmd == "lost" {
			return drop
		}
		return reply
	})
	console := NewReconnectingConsole(zap.NewNop(), dialer(server.address()))

	// When: the command fails and the next one reconnects
	_, errLost := exec(console, "lost")
	_, errNext := exec(console, "next")

	// Then: each command has reached the server once
	require.Error(t, errLost)
	require.NoError(t, errNext)
	assert.Equal(t, map[string]int{"lost": 1, "next": 1}, server.received())
}

func TestReconnectWhenServerStartsLater(t *testing.T) {
	// Given: nothing listens on the first address that the console dials
	address := unusedAddress(t)
	dial := func() (Conn, error) { return dialer(address)() }
	console := NewReconnectingConsole(zap.NewNop(), dial)

	// When: a command runs
	_, err := exec(console, "early")

	// Then: the error tells both that there is no connection and why
	require.ErrorIs(t, err, ErrNotConnected)
	require.ErrorIs(t, err, syscall.ECONNREFUSED)

	// When: the server has started and another command runs
	address = startFakeServer(t, alwaysReply).address()
	resp, err := exec(console, "late")

	// Then: it succeeds
	require.NoError(t, err)
	assert.Equal(t, "late", resp)
}

func TestStopDoesNotReconnect(t *testing.T) {
	// Given: a connection that answers, times out and then is closed
	conn := newFakeConn(nil, []readResult{
		{resp: "Stopping the server", id: 1, err: nil},
		{resp: "", id: 0, err: readTimeout()},
		{resp: "", id: 0, err: io.EOF},
	})
	dial, dials := sequenceDialer(conn)
	console := NewReconnectingConsole(zap.NewNop(), dial)

	// When: Stop is called
	err := Stop(console)

	// Then: it reads the connection to the end without another dial
	require.NoError(t, err)
	assert.Equal(t, 3, conn.read)
	assert.Equal(t, 1, *dials)
	assert.False(t, conn.closed)
}

func TestReconnectAfterReadTimeout(t *testing.T) {
	// Given: a connection whose response arrives after the read timeout
	old := newFakeConn(nil, []readResult{
		{resp: "", id: 0, err: readTimeout()},
		{resp: "stale", id: 1, err: nil},
	})
	fresh := newFakeConn(nil, []readResult{{resp: "fresh", id: 1, err: nil}})
	dial, _ := sequenceDialer(old, fresh)
	console := NewReconnectingConsole(zap.NewNop(), dial)
	_, err := exec(console, "slow")
	require.ErrorIs(t, err, os.ErrDeadlineExceeded)

	// When: the next command runs
	resp, err := exec(console, "next")

	// Then: it uses a new connection and does not read the stale response
	require.NoError(t, err)
	assert.Equal(t, "fresh", resp)
	assert.True(t, old.closed)
	assert.Equal(t, 1, old.read)
}

func TestReconnectAfterWriteError(t *testing.T) {
	// Given: a connection whose second write fails
	broken := errors.New("broken pipe")
	old := newFakeConn([]error{nil, broken}, []readResult{{resp: "ok", id: 1, err: nil}})
	fresh := newFakeConn(nil, []readResult{{resp: "ok", id: 1, err: nil}})
	dial, dials := sequenceDialer(old, fresh)
	console := NewReconnectingConsole(zap.NewNop(), dial)
	_, err := exec(console, "first")
	require.NoError(t, err)

	// When: the write fails and another command runs
	_, errWrite := exec(console, "second")
	require.Equal(t, 1, *dials)
	_, errNext := exec(console, "third")

	// Then: the next write dials
	require.ErrorIs(t, errWrite, broken)
	require.NoError(t, errNext)
	assert.Equal(t, 2, *dials)
	assert.True(t, old.closed)
	assert.Equal(t, 1, fresh.written)
}

func TestReconnectConcurrently(t *testing.T) {
	// Given: a server that closes each connection after its third command
	server := startFakeServer(t, func(_ string, n int) reaction {
		if n == 3 {
			return replyAndClose
		}
		return reply
	})
	console := NewSyncConsole(NewReconnectingConsole(zap.NewNop(), dialer(server.address())))

	// When: commands run concurrently
	const n = 20
	var wg sync.WaitGroup
	resps := make([]string, n)
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			resps[i], errs[i] = exec(console, "cmd"+strconv.Itoa(i))
		})
	}
	wg.Wait()

	// Then: every successful response belongs to its command
	succeeded := 0
	for i := range n {
		if errs[i] != nil {
			continue
		}
		succeeded++
		assert.Equal(t, "cmd"+strconv.Itoa(i), resps[i])
	}
	// Then: the commands went over several connections, and none was sent twice
	assert.Greater(t, succeeded, 3)
	assert.Greater(t, server.connections(), 1)
	for cmd, count := range server.received() {
		assert.Equal(t, 1, count, cmd)
	}
}

func TestReconnectLogs(t *testing.T) {
	// Given: nothing listens on the first address that the console dials
	address := unusedAddress(t)
	dial := func() (Conn, error) { return dialer(address)() }
	core, logs := observer.New(zapcore.DebugLevel)
	console := NewReconnectingConsole(zap.New(core), dial)

	// When: two commands fail, and a third one runs after the server has started
	_, err := exec(console, "first")
	require.Error(t, err)
	_, err = exec(console, "second")
	require.Error(t, err)
	address = startFakeServer(t, alwaysReply).address()
	_, err = exec(console, "third")
	require.NoError(t, err)

	// Then: the failures are logged at Warn and then at Debug, and the connection at Info
	var levels []zapcore.Level
	for _, entry := range logs.All() {
		levels = append(levels, entry.Level)
	}
	assert.Equal(t, []zapcore.Level{zapcore.WarnLevel, zapcore.DebugLevel, zapcore.InfoLevel}, levels)
}

func TestReadBeforeWrite(t *testing.T) {
	// Given: a console that has not sent any command
	server := startFakeServer(t, alwaysReply)
	dials := 0
	console := NewReconnectingConsole(zap.NewNop(), func() (Conn, error) {
		dials++
		return dialer(server.address())()
	})

	// When: a response is read
	done := make(chan error, 1)
	go func() {
		_, _, err := console.Read()
		done <- err
	}()

	// Then: it fails without a dial
	select {
	case err := <-done:
		require.ErrorIs(t, err, ErrNotConnected)
	case <-time.After(5 * time.Second):
		t.Fatal("Read() did not return")
	}
	assert.Zero(t, dials)
}

func TestCommandTooLongKeepsConnection(t *testing.T) {
	// Given: a connection that rejects a command because it is too long
	conn := newFakeConn([]error{rcon.ErrCommandTooLong, nil}, []readResult{{resp: "ok", id: 1, err: nil}})
	dial, dials := sequenceDialer(conn)
	console := NewReconnectingConsole(zap.NewNop(), dial)

	// When: that command and another one run
	_, errLong := exec(console, "long")
	_, errNext := exec(console, "next")

	// Then: the next command uses the same connection
	require.ErrorIs(t, errLong, rcon.ErrCommandTooLong)
	require.NoError(t, errNext)
	assert.Equal(t, 1, *dials)
	assert.False(t, conn.closed)
}
