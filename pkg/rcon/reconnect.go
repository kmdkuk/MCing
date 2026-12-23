package rcon

import (
	"errors"
	"fmt"

	"github.com/james4k/rcon"
	"go.uber.org/zap"
)

// ErrNotConnected means that there is no connection to the RCON server.
var ErrNotConnected = errors.New("not connected to the rcon server")

// Conn is an RCON connection, such as [github.com/james4k/rcon.RemoteConsole].
type Conn interface {
	Console
	Close() error
}

// ReconnectingConsole is a Console that dials when a command is written,
// and dials again after the connection is broken.
// It is not safe for concurrent use. Wrap it with [SyncConsole],
// whose lock covers the reconnect.
//
// Failed dials are not delayed by a backoff. The server is on the loopback address,
// so a refused dial returns at once, and a backoff could make the shutdown sequence
// skip "save-all flush" and "stop" just after the server wakes up.
type ReconnectingConsole struct {
	logger *zap.Logger
	dial   func() (Conn, error)
	conn   Conn
	// broken means that conn has returned an error or an unexpected response. The next Write replaces it.
	broken bool
	// failing means that the last dial failed.
	failing bool
}

var _ Console = (*ReconnectingConsole)(nil)

// NewReconnectingConsole returns a ReconnectingConsole. It does not dial.
func NewReconnectingConsole(logger *zap.Logger, dial func() (Conn, error)) *ReconnectingConsole {
	return &ReconnectingConsole{
		logger:  logger,
		dial:    dial,
		conn:    nil,
		broken:  false,
		failing: false,
	}
}

// Write sends a command, after it has dialed if there is no usable connection.
// It never sends a command twice. The caller gets the error of a failed write,
// and the next Write reconnects.
func (c *ReconnectingConsole) Write(cmd string) (int, error) {
	if c.conn == nil || c.broken {
		if err := c.reconnect(); err != nil {
			return 0, err
		}
	}
	id, err := c.conn.Write(cmd)
	if err != nil {
		// A command that is too long is rejected before anything is sent, so the connection is still good.
		c.broken = !errors.Is(err, rcon.ErrCommandTooLong)
		return id, err
	}
	return id, nil
}

// Read reads a response from the current connection. It never dials.
// It keeps reading a broken connection, because [Stop] reads on after a timeout.
func (c *ReconnectingConsole) Read() (string, int, error) {
	if c.conn == nil {
		return "", 0, ErrNotConnected
	}
	resp, id, err := c.conn.Read()
	if err != nil {
		c.broken = true
		return resp, id, err
	}
	return resp, id, nil
}

// markBroken makes the next Write replace the connection.
func (c *ReconnectingConsole) markBroken() {
	c.broken = true
}

// markBroken marks the connection of console as broken if console can reconnect.
func markBroken(console Console) {
	if b, ok := console.(interface{ markBroken() }); ok {
		b.markBroken()
	}
}

// reconnect closes the old connection if there is one, and dials once.
func (c *ReconnectingConsole) reconnect() error {
	if c.conn != nil {
		// The connection is broken, so an error of Close tells nothing new.
		_ = c.conn.Close()
		c.conn = nil
	}
	conn, err := c.dial()
	if err != nil {
		const msg = "failed to connect to the rcon server"
		if c.failing {
			c.logger.Debug(msg, zap.Error(err))
		} else {
			c.logger.Warn(msg, zap.Error(err))
		}
		c.failing = true
		return fmt.Errorf("%w: %w", ErrNotConnected, err)
	}
	c.logger.Info("connected to the rcon server")
	c.conn = conn
	c.broken = false
	c.failing = false
	return nil
}
