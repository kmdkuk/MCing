package kube

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
)

func newTestExecutor(t *testing.T, handler http.HandlerFunc) *DefaultExecutor {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)

	cfg := new(rest.Config)
	cfg.Host = srv.URL
	clientset, err := kubernetes.NewForConfig(cfg)
	require.NoError(t, err)
	return &DefaultExecutor{Clientset: clientset, RestConfig: cfg}
}

// TestPortForwardCancel checks that PortForward returns when ctx is cancelled
// while the API server never answers the upgrade request.
func TestPortForwardCancel(t *testing.T) {
	release := make(chan struct{})
	e := newTestExecutor(t, func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	// Unblock the handler before the server is closed.
	t.Cleanup(func() { close(release) })

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(100*time.Millisecond, cancel)

	done := make(chan error, 1)
	go func() {
		_, _, err := e.PortForward(ctx, "default", "pod", 9080, nil, nil)
		done <- err
	}()

	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(10 * time.Second):
		t.Fatal("PortForward did not return after ctx was cancelled")
	}
}

// TestPortForwardError checks that PortForward returns an error, instead of waiting forever,
// when port forwarding fails before it is ready.
func TestPortForwardError(t *testing.T) {
	e := newTestExecutor(t, func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "forbidden", http.StatusForbidden)
	})

	done := make(chan error, 1)
	go func() {
		_, _, err := e.PortForward(context.Background(), "default", "pod", 9080, nil, nil)
		done <- err
	}()

	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("PortForward did not return after port forwarding failed")
	}
}
