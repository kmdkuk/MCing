package rcon

import (
	"errors"
	"sync"
	"testing"
	"time"
)

// pendingConsole answers each Read with the ID of the latest Write,
// like a connection whose responses are matched to requests by order.
type pendingConsole struct {
	mu      sync.Mutex
	nextID  int
	pending int
}

func (c *pendingConsole) Write(_ string) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	c.pending = c.nextID
	return c.nextID, nil
}

func (c *pendingConsole) Read() (string, int, error) {
	// Give other goroutines a chance to write in between.
	time.Sleep(time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	return "ok", c.pending, nil
}

var errClosed = errors.New("connection closed")

func runConcurrentReloads(console Console) []error {
	const n = 20
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() {
			errs[i] = Reload(console)
		})
	}
	wg.Wait()
	return errs
}

func TestSyncConsole(t *testing.T) {
	// Given: a console shared by goroutines, wrapped by SyncConsole
	console := NewSyncConsole(&pendingConsole{mu: sync.Mutex{}, nextID: 0, pending: 0})

	// When: commands run concurrently
	errs := runConcurrentReloads(console)

	// Then: every response matches its request
	for _, err := range errs {
		if err != nil {
			t.Errorf("Reload() error = %v", err)
		}
	}
}

func TestStopKeepsSyncConsoleLocked(t *testing.T) {
	// Given: a server that closes the connection only when released
	release := make(chan struct{})
	reads := 0
	console := NewSyncConsole(&MockConsole{
		WriteFunc: func(_ string) (int, error) { return 1, nil },
		ReadFunc: func() (string, int, error) {
			reads++
			if reads == 1 {
				return "Stopping the server", 1, nil
			}
			<-release
			return "", 0, errClosed
		},
	})

	// When: Stop is waiting for the server to stop
	done := make(chan error, 1)
	go func() { done <- Stop(console) }()
	time.Sleep(20 * time.Millisecond)

	// Then: no other command can take the console until the server has stopped
	if console.mu.TryLock() {
		console.mu.Unlock()
		t.Fatal("SyncConsole is unlocked while Stop is waiting")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatalf("Stop() error = %v", err)
	}
	if !console.mu.TryLock() {
		t.Fatal("SyncConsole is still locked after Stop returned")
	}
	console.mu.Unlock()
}
