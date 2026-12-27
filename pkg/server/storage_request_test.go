package server

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/proto"
)

func Test_storageWalk_visit_vanishedEntry(t *testing.T) {
	// Given: entries that are removed after their directory was read
	root := t.TempDir()
	dir := filepath.Join(root, "dir")
	file := filepath.Join(root, "file")
	mkdir(t, dir)
	writeSyncedFile(t, file, 100)
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	w := &storageWalk{root: root, used: 0, seen: make(map[inode]struct{})}

	// When: the walk visits them
	dirErr := w.visit(dir, entries[0], nil)
	fileErr := w.visit(file, entries[1], nil)
	readErr := w.visit(dir, entries[0], fs.ErrNotExist)

	// Then: they are ignored, and the directory is not read
	if !errors.Is(dirErr, fs.SkipDir) || fileErr != nil || readErr != nil {
		t.Errorf("visit() = %v, %v, %v, want %v, nil, nil", dirErr, fileErr, readErr, fs.SkipDir)
	}
	if w.used != 0 {
		t.Errorf("used = %d, want 0", w.used)
	}
}

func TestGetStorageUsage_missingRoot(t *testing.T) {
	// Given: a data directory that does not exist
	s := newStorageService(t, filepath.Join(t.TempDir(), "missing"))

	// When: the storage usage is requested
	_, err := s.GetStorageUsage(context.Background(), &proto.GetStorageUsageRequest{})

	// Then: it is an error, not 0
	if err == nil {
		t.Error("GetStorageUsage() error = nil, want error")
	}
}

func TestGetStorageUsage_contextDone(t *testing.T) {
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()

	tests := []struct {
		name string
		ctx  context.Context
		want codes.Code
	}{
		{name: "cancelled", ctx: cancelled, want: codes.Canceled},
		{name: "deadline exceeded", ctx: expired, want: codes.DeadlineExceeded},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: a request that is over
			s := newStorageService(t, t.TempDir())

			// When: the storage usage is requested
			_, err := s.GetStorageUsage(tt.ctx, &proto.GetStorageUsageRequest{})

			// Then: the code tells why
			if status.Code(err) != tt.want {
				t.Errorf("GetStorageUsage() error = %v, want code %v", err, tt.want)
			}
		})
	}
}

// countdownContext is cancelled after Err was called a number of times.
type countdownContext struct {
	context.Context //nolint:containedctx // wraps the parent like the contexts of the standard library

	left int
}

func (c *countdownContext) Err() error {
	if c.left == 0 {
		return context.Canceled
	}
	c.left--
	return nil
}

func TestGetStorageUsage_cancelledDuringWalk(t *testing.T) {
	// Given: a request that is cancelled after the walk has visited the data directory itself
	root := t.TempDir()
	writeSyncedFile(t, filepath.Join(root, "file"), 100)
	ctx := &countdownContext{Context: context.Background(), left: 2}

	// When: the storage usage is requested
	_, err := newStorageService(t, root).GetStorageUsage(ctx, &proto.GetStorageUsageRequest{})

	// Then: the walk stops
	if status.Code(err) != codes.Canceled {
		t.Errorf("GetStorageUsage() error = %v, want code Canceled", err)
	}
}

func TestGetStorageUsage_oneAtATime(t *testing.T) {
	// Given: a walk that is still running
	s := newStorageService(t, t.TempDir())
	s.storageMu.Lock()

	// When: the storage usage is requested
	_, err := s.GetStorageUsage(context.Background(), &proto.GetStorageUsageRequest{})

	// Then: it is rejected, and succeeds after the walk ends
	if status.Code(err) != codes.Unavailable {
		t.Errorf("GetStorageUsage() error = %v, want code Unavailable", err)
	}
	s.storageMu.Unlock()
	usedBytes(t, s)
}
