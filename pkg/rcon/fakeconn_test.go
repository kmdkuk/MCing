package rcon

import (
	"errors"
	"io"
	"net"
	"os"
)

// fakeConn is a Conn that returns the given results in order.
type fakeConn struct {
	writeErrs []error
	reads     []readResult
	written   int
	read      int
	closed    bool
}

func newFakeConn(writeErrs []error, reads []readResult) *fakeConn {
	return &fakeConn{writeErrs: writeErrs, reads: reads, written: 0, read: 0, closed: false}
}

func (c *fakeConn) Write(_ string) (int, error) {
	var err error
	if c.written < len(c.writeErrs) {
		err = c.writeErrs[c.written]
	}
	c.written++
	return 1, err
}

func (c *fakeConn) Read() (string, int, error) {
	if c.read >= len(c.reads) {
		return "", 0, io.EOF
	}
	r := c.reads[c.read]
	c.read++
	return r.resp, r.id, r.err
}

func (c *fakeConn) Close() error {
	c.closed = true
	return nil
}

// sequenceDialer returns conns in order and counts the dials.
func sequenceDialer(conns ...*fakeConn) (func() (Conn, error), *int) {
	count := 0
	return func() (Conn, error) {
		if count >= len(conns) {
			return nil, errors.New("no more connections")
		}
		conn := conns[count]
		count++
		return conn, nil
	}, &count
}

func readTimeout() error {
	return &net.OpError{Op: "read", Net: "tcp", Source: nil, Addr: nil, Err: os.ErrDeadlineExceeded}
}
