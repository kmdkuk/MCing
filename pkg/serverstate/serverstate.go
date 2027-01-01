// Package serverstate tells mcing-agent whether lazymc runs the Minecraft server.
// run-lazymc serves the state on a loopback address of the Pod, and the agent reads it from there.
package serverstate

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"
)

const (
	runningPath = "/running"
	// timeout is the deadline of one request, including the connection.
	timeout = 2 * time.Second
	// maxBodySize is more than the longest expected body, so that a longer one is not taken for it.
	maxBodySize = 16
)

// NewServer returns a server that answers GET /running with "true" or "false", as running tells.
// It answers 500 if running fails.
func NewServer(running func() (bool, error)) *http.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+runningPath, func(w http.ResponseWriter, _ *http.Request) {
		r, err := running()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		// An error means that the client has gone.
		_, _ = io.WriteString(w, strconv.FormatBool(r))
	})
	return &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: timeout,
	}
}

// Client reads the state that a server of NewServer serves.
type Client struct {
	url  string
	http *http.Client
}

// NewClient returns a client of the server at address.
func NewClient(address string) *Client {
	return &Client{
		url: "http://" + address + runningPath,
		http: &http.Client{
			Transport: &http.Transport{
				// The address is in the Pod, so the proxy of the environment must not be used.
				Proxy:             nil,
				DisableKeepAlives: true,
			},
		},
	}
}

// Running reports whether the server process exists. An error means that it is unknown.
func (c *Client) Running(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return false, err
	}
	res, err := c.http.Do(req)
	if err != nil {
		return false, fmt.Errorf("failed to get the state of the server: %w", err)
	}
	defer func() {
		_ = res.Body.Close()
	}()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBodySize))
	if err != nil {
		return false, fmt.Errorf("failed to read the state of the server: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return false, fmt.Errorf("failed to get the state of the server: %s", res.Status)
	}
	switch string(body) {
	case "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("unexpected state of the server: %q", body)
	}
}
