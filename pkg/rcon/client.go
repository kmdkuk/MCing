package rcon

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	packetTypeResponse     int32 = 0
	packetTypeExecCommand  int32 = 2
	packetTypeAuthResponse int32 = 2
	packetTypeAuth         int32 = 3

	packetLengthFieldSize    = 4
	packetIDFieldSize        = 4
	packetTypeFieldSize      = 4
	packetNullTerminatorSize = 2
	packetHeaderSize         = packetLengthFieldSize + packetIDFieldSize + packetTypeFieldSize
	minPacketSize            = packetIDFieldSize + packetTypeFieldSize + packetNullTerminatorSize

	// maxCommandBytes is the maximum byte length of a command sent over RCON (1024 - 10).
	maxCommandBytes = 1014

	// maxResponsePacketSize bounds a single incoming RCON packet body plus overhead.
	// Minecraft splits responses every 4096 UTF-16 code units before encoding to UTF-8,
	// so a single packet can exceed 4096 bytes (up to 4096*3 bytes for BMP characters,
	// or 4096*4 bytes if a server splits by Unicode code points).
	maxResponsePacketSize = minPacketSize + maxPacketLength*utf8.UTFMax

	rconDialTimeout  = 10 * time.Second
	rconWriteTimeout = 10 * time.Second
	rconReadTimeout  = 2 * time.Minute
)

var (
	// ErrAuthFailed is returned when the RCON server rejects the password.
	ErrAuthFailed = errors.New("rcon: authentication failed")
	// ErrInvalidAuthResponse is returned when the server answers auth with an unexpected packet type.
	ErrInvalidAuthResponse = errors.New("rcon: invalid response type during auth")
	// ErrUnexpectedFormat is returned when an RCON packet violates the wire format.
	ErrUnexpectedFormat = errors.New("rcon: unexpected response format")
	// ErrCommandTooLong is returned when a command exceeds [maxCommandBytes] in UTF-8.
	ErrCommandTooLong = errors.New("rcon: command too long")
	// ErrResponseTooLong is returned when a single response packet exceeds [maxResponsePacketSize].
	ErrResponseTooLong = errors.New("rcon: response too long")
)

// RemoteConsole is a TCP client for the Source RCON protocol used by Minecraft.
type RemoteConsole struct {
	conn   net.Conn
	reader *bufio.Reader
	readMu sync.Mutex
	reqID  atomic.Int32
}

var _ Conn = (*RemoteConsole)(nil)

// NewConn creates and authenticates a new RCON connection.
func NewConn(hostPort, password string) (*RemoteConsole, error) {
	var dialer net.Dialer
	dialer.Timeout = rconDialTimeout
	conn, err := dialer.DialContext(context.Background(), "tcp", hostPort)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to rcon server: %w", err)
	}

	c := &RemoteConsole{
		conn:   conn,
		reader: bufio.NewReader(conn),
		readMu: sync.Mutex{},
		reqID:  atomic.Int32{},
	}
	if err := c.authenticate(password); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("failed to connect to rcon server: %w", err)
	}
	return c, nil
}

// Write sends an RCON command and returns its request ID.
func (c *RemoteConsole) Write(cmd string) (int, error) {
	return c.writePacket(packetTypeExecCommand, cmd)
}

// Read reads one response packet and returns its body and request ID.
func (c *RemoteConsole) Read() (string, int, error) {
	respType, respID, body, err := c.readPacket(rconReadTimeout)
	if err != nil {
		return "", 0, err
	}
	if respType != packetTypeResponse {
		return "", 0, ErrUnexpectedFormat
	}
	return body, int(respID), nil
}

// Close closes the underlying network connection.
func (c *RemoteConsole) Close() error {
	return c.conn.Close()
}

func (c *RemoteConsole) authenticate(password string) error {
	reqID, err := c.writePacket(packetTypeAuth, password)
	if err != nil {
		return err
	}

	respType, respID, _, err := c.readPacket(rconDialTimeout)
	if err != nil {
		return err
	}

	// Some RCON servers send an empty response packet before the auth response.
	if respType != packetTypeAuthResponse {
		respType, respID, _, err = c.readPacket(rconDialTimeout)
		if err != nil {
			return err
		}
	}
	if respType != packetTypeAuthResponse {
		return ErrInvalidAuthResponse
	}
	if int(respID) != reqID {
		return ErrAuthFailed
	}
	return nil
}

func (c *RemoteConsole) nextRequestID() int32 {
	for {
		cur := c.reqID.Load()
		next := cur + 1
		if cur == math.MaxInt32 {
			next = 1
		}
		if c.reqID.CompareAndSwap(cur, next) {
			return next
		}
	}
}

func (c *RemoteConsole) writePacket(packetType int32, body string) (int, error) {
	if len(body) > maxCommandBytes {
		return 0, ErrCommandTooLong
	}

	reqID := c.nextRequestID()
	packetSize := minPacketSize + len(body)
	buf := make([]byte, packetLengthFieldSize+packetSize)
	binary.LittleEndian.PutUint32(
		buf[:packetLengthFieldSize],
		uint32(packetSize), //nolint:gosec // bounded by maxCommandBytes
	)
	binary.LittleEndian.PutUint32(
		buf[packetLengthFieldSize:packetLengthFieldSize+packetIDFieldSize],
		uint32(reqID), //nolint:gosec // reqID is strictly positive
	)
	binary.LittleEndian.PutUint32(
		buf[packetLengthFieldSize+packetIDFieldSize:packetHeaderSize],
		uint32(packetType), //nolint:gosec // packetType is a non-negative protocol constant
	)
	copy(buf[packetHeaderSize:], body)

	if err := c.conn.SetWriteDeadline(time.Now().Add(rconWriteTimeout)); err != nil {
		return 0, err
	}
	if _, err := c.conn.Write(buf); err != nil {
		return int(reqID), err
	}
	return int(reqID), nil
}

func (c *RemoteConsole) readPacket(timeout time.Duration) (int32, int32, string, error) {
	c.readMu.Lock()
	defer c.readMu.Unlock()

	if err := c.conn.SetReadDeadline(time.Now().Add(timeout)); err != nil {
		return 0, 0, "", err
	}

	var lenBuf [packetLengthFieldSize]byte
	if _, err := io.ReadFull(c.reader, lenBuf[:]); err != nil {
		return 0, 0, "", err
	}

	dataSize := int32(binary.LittleEndian.Uint32(lenBuf[:])) //nolint:gosec // wire length is signed int32
	if dataSize < minPacketSize {
		return 0, 0, "", ErrUnexpectedFormat
	}
	if int(dataSize) > maxResponsePacketSize {
		return 0, 0, "", ErrResponseTooLong
	}

	payload := make([]byte, dataSize)
	if _, err := io.ReadFull(c.reader, payload); err != nil {
		return 0, 0, "", err
	}

	rawID := binary.LittleEndian.Uint32(payload[:packetIDFieldSize])
	rawType := binary.LittleEndian.Uint32(payload[packetIDFieldSize : packetIDFieldSize+packetTypeFieldSize])
	respID := int32(rawID)     //nolint:gosec // wire ID is signed int32
	respType := int32(rawType) //nolint:gosec // wire type is signed int32

	body, _, ok := bytes.Cut(payload[packetIDFieldSize+packetTypeFieldSize:], []byte{0})
	if !ok {
		return 0, 0, "", ErrUnexpectedFormat
	}
	return respType, respID, string(body), nil
}
