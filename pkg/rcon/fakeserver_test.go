package rcon

import (
	"bytes"
	"encoding/binary"
	"io"
	"maps"
	"net"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
)

const fakePassword = "password"

// Packet types of the RCON protocol that the server sends.
const (
	packetResponse     = 0
	packetAuthResponse = 2
)

// reaction is what fakeServer does with a command.
type reaction int

const (
	// reply answers the command with the command itself and keeps the connection.
	reply reaction = iota
	// replyAndClose answers the command and closes the connection.
	replyAndClose
	// drop closes the connection without an answer.
	drop
)

// fakeServer is a minimal RCON server.
type fakeServer struct {
	listener net.Listener
	// react decides what to do with the n-th command of a connection, counted from 1.
	react func(cmd string, n int) reaction
	// closed receives a value each time the server has closed a connection by react.
	closed chan struct{}
	wg     sync.WaitGroup

	mu       sync.Mutex
	conns    []net.Conn
	commands map[string]int
}

func startFakeServer(t *testing.T, address string, react func(cmd string, n int) reaction) *fakeServer {
	t.Helper()
	var lc net.ListenConfig
	listener, err := lc.Listen(t.Context(), "tcp", address)
	require.NoError(t, err)
	s := &fakeServer{
		listener: listener,
		react:    react,
		closed:   make(chan struct{}, 100),
		wg:       sync.WaitGroup{},
		mu:       sync.Mutex{},
		conns:    nil,
		commands: map[string]int{},
	}
	s.wg.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.conns = append(s.conns, conn)
			s.mu.Unlock()
			s.wg.Go(func() { s.serve(conn) })
		}
	})
	t.Cleanup(s.stop)
	return s
}

func (s *fakeServer) stop() {
	_ = s.listener.Close()
	s.mu.Lock()
	for _, conn := range s.conns {
		_ = conn.Close()
	}
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *fakeServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	id, password, err := readPacket(conn)
	if err != nil {
		return
	}
	if password != fakePassword {
		id = -1
	}
	if err := writePacket(conn, id, packetAuthResponse, ""); err != nil {
		return
	}
	for n := 1; ; n++ {
		id, cmd, err := readPacket(conn)
		if err != nil {
			return
		}
		s.mu.Lock()
		s.commands[cmd]++
		s.mu.Unlock()

		r := s.react(cmd, n)
		if r != drop {
			if err := writePacket(conn, id, packetResponse, cmd); err != nil {
				return
			}
		}
		if r != reply {
			_ = conn.Close()
			s.closed <- struct{}{}
			return
		}
	}
}

func (s *fakeServer) address() string {
	return s.listener.Addr().String()
}

// received returns how many times each command has reached the server.
func (s *fakeServer) received() map[string]int {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := map[string]int{}
	maps.Copy(m, s.commands)
	return m
}

func (s *fakeServer) connections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

func readPacket(r io.Reader) (int32, string, error) {
	var size int32
	if err := binary.Read(r, binary.LittleEndian, &size); err != nil {
		return 0, "", err
	}
	data := make([]byte, size)
	if _, err := io.ReadFull(r, data); err != nil {
		return 0, "", err
	}
	// id (4 bytes), type (4 bytes), body and two null bytes
	id := int32(binary.LittleEndian.Uint32(data[:4])) //nolint:gosec // the value is signed on the wire
	body, _, _ := bytes.Cut(data[8:], []byte{0})
	return id, string(body), nil
}

func writePacket(w io.Writer, id, packetType int32, body string) error {
	var b bytes.Buffer
	for _, v := range []int32{int32(10 + len(body)), id, packetType} { //nolint:gosec // the body is short
		if err := binary.Write(&b, binary.LittleEndian, v); err != nil {
			return err
		}
	}
	b.WriteString(body)
	b.Write([]byte{0, 0})
	_, err := w.Write(b.Bytes())
	return err
}

func dialer(address string) func() (Conn, error) {
	return func() (Conn, error) {
		conn, err := NewConn(address, fakePassword)
		if err != nil {
			return nil, err
		}
		return conn, nil
	}
}

// unusedAddress returns a loopback address that nothing listens on.
func unusedAddress(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	listener, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	require.NoError(t, listener.Close())
	return listener.Addr().String()
}

func alwaysReply(_ string, _ int) reaction { return reply }
