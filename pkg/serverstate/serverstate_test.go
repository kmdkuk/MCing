package serverstate

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// serve serves the state of running, and returns a client of it.
func serve(t *testing.T, running func() (bool, error)) *Client {
	t.Helper()
	s := httptest.NewServer(NewServer(running).Handler)
	t.Cleanup(s.Close)
	return NewClient(s.Listener.Addr().String())
}

func TestRunning(t *testing.T) {
	for _, want := range []bool{true, false} {
		// Given: a server that reports the state
		c := serve(t, func() (bool, error) { return want, nil })

		// When: the state is read
		got, err := c.Running(context.Background())

		// Then: it is the same state
		if err != nil || got != want {
			t.Errorf("Running() = %v, %v, want %v", got, err, want)
		}
	}
}

func TestRunningUnknownState(t *testing.T) {
	// Given: a server that cannot tell the state
	c := serve(t, func() (bool, error) { return false, errors.New("cannot read /proc") })

	// When / Then
	if _, err := c.Running(context.Background()); err == nil {
		t.Error("Running() error = nil, want an error")
	}
}

func TestRunningUnexpectedResponse(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{name: "empty body", status: http.StatusOK, body: ""},
		{name: "another body", status: http.StatusOK, body: "no"},
		{name: "longer body", status: http.StatusOK, body: "false, but not quite"},
		{name: "another status", status: http.StatusNotFound, body: "false"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: something else that listens on the address
			s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.body)
			}))
			t.Cleanup(s.Close)

			// When / Then
			if _, err := NewClient(s.Listener.Addr().String()).Running(context.Background()); err == nil {
				t.Error("Running() error = nil, want an error")
			}
		})
	}
}

func TestRunningConnectionRefused(t *testing.T) {
	// Given: nothing listens on the address
	var lc net.ListenConfig
	lis, err := lc.Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := lis.Addr().String()
	if err := lis.Close(); err != nil {
		t.Fatal(err)
	}

	// When / Then
	if _, err := NewClient(address).Running(context.Background()); err == nil {
		t.Error("Running() error = nil, want an error")
	}
}

func TestRunningTimeout(t *testing.T) {
	// Given: a server that does not answer
	release := make(chan struct{})
	c := serve(t, func() (bool, error) {
		<-release
		return false, nil
	})
	// Run before the server is closed, which waits for the handler.
	t.Cleanup(func() { close(release) })

	// When: the state is read
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	_, err := c.Running(ctx)

	// Then: the request is given up
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Running() error = %v, want DeadlineExceeded", err)
	}
}
