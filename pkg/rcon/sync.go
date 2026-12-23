package rcon

import "sync"

// SyncConsole wraps a Console shared by several goroutines.
// The functions of this package lock it for each command and its response,
// so that the responses of concurrent commands are not mixed up.
type SyncConsole struct {
	mu      sync.Mutex
	console Console
}

var (
	_ Console     = (*SyncConsole)(nil)
	_ sync.Locker = (*SyncConsole)(nil)
)

// NewSyncConsole returns a SyncConsole that wraps console.
func NewSyncConsole(console Console) *SyncConsole {
	return &SyncConsole{
		mu:      sync.Mutex{},
		console: console,
	}
}

// Lock locks the console for a command and its response.
func (s *SyncConsole) Lock() {
	s.mu.Lock()
}

// Unlock unlocks the console.
func (s *SyncConsole) Unlock() {
	s.mu.Unlock()
}

// Write sends a command. Callers must hold the lock until they have read its response.
func (s *SyncConsole) Write(cmd string) (int, error) {
	return s.console.Write(cmd)
}

// Read reads a response. Callers must hold the lock that they took before Write.
func (s *SyncConsole) Read() (string, int, error) {
	return s.console.Read()
}

// markBroken marks the connection of the wrapped console as broken. Callers must hold the lock.
func (s *SyncConsole) markBroken() {
	markBroken(s.console)
}

// lock locks console if it is a [sync.Locker] such as [SyncConsole], and returns the function to unlock it.
func lock(console Console) func() {
	l, ok := console.(sync.Locker)
	if !ok {
		return func() {}
	}
	l.Lock()
	return l.Unlock
}
