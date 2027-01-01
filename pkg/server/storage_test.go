package server

import (
	"context"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"go.uber.org/zap"

	"github.com/kmdkuk/mcing/pkg/proto"
)

// newStorageService returns the service built by NewAgentService, which reads dir.
func newStorageService(t *testing.T, dir string) agentService {
	t.Helper()
	s, ok := NewAgentService(zap.NewNop(), nil, nil, nil).(agentService)
	if !ok {
		t.Fatal("NewAgentService() is not an agentService")
	}
	s.dataPath = dir
	return s
}

// writeSyncedFile writes a file and syncs it, so that its blocks are allocated.
func writeSyncedFile(t *testing.T, path string, size int) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			t.Error(err)
		}
	}()
	if _, err := f.Write(make([]byte, size)); err != nil {
		t.Fatal(err)
	}
	if err := f.Sync(); err != nil {
		t.Fatal(err)
	}
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o750); err != nil {
		t.Fatal(err)
	}
}

// lstatBytes returns the sum of the allocated blocks of the paths.
func lstatBytes(t *testing.T, paths ...string) int64 {
	t.Helper()
	var sum int64
	for _, path := range paths {
		var st syscall.Stat_t
		if err := syscall.Lstat(path, &st); err != nil {
			t.Fatal(err)
		}
		sum += st.Blocks * 512
	}
	return sum
}

// makeUnreadable removes all permissions of a directory until the end of the test.
func makeUnreadable(t *testing.T, path string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root can read every directory")
	}
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, 0o750); err != nil { //nolint:gosec // restore a test directory
			t.Error(err)
		}
	})
}

func usedBytes(t *testing.T, s agentService) int64 {
	t.Helper()
	res, err := s.GetStorageUsage(context.Background(), &proto.GetStorageUsageRequest{})
	if err != nil {
		t.Fatalf("GetStorageUsage() error = %v", err)
	}
	return res.GetUsedBytes()
}

func TestGetStorageUsage(t *testing.T) {
	// Given: a tree with nested directories and files
	root := t.TempDir()
	world := filepath.Join(root, "world")
	region := filepath.Join(world, "region")
	mkdir(t, world)
	mkdir(t, region)
	props := filepath.Join(root, "server.properties")
	level := filepath.Join(world, "level.dat")
	mca := filepath.Join(region, "r.0.0.mca")
	writeSyncedFile(t, props, 100)
	writeSyncedFile(t, level, 5000)
	writeSyncedFile(t, mca, 100_000)

	// When: the storage usage is requested
	got := usedBytes(t, newStorageService(t, root))

	// Then: it is the sum of the blocks of the files and directories
	if want := lstatBytes(t, root, world, region, props, level, mca); got != want {
		t.Errorf("GetStorageUsage() = %d, want %d", got, want)
	}
}

func TestGetStorageUsage_sparseFile(t *testing.T) {
	// Given: a sparse file of 1 GiB
	root := t.TempDir()
	path := filepath.Join(root, "sparse")
	writeSyncedFile(t, path, 0)
	if err := os.Truncate(path, 1<<30); err != nil {
		t.Fatal(err)
	}

	// When: the storage usage is requested
	got := usedBytes(t, newStorageService(t, root))

	// Then: the holes are not counted
	if got >= 1<<20 {
		t.Errorf("GetStorageUsage() = %d, want far below 1 GiB", got)
	}
}

func TestGetStorageUsage_hardLink(t *testing.T) {
	// Given: a file with allocated blocks
	root := t.TempDir()
	path := filepath.Join(root, "file")
	writeSyncedFile(t, path, 100_000)
	if lstatBytes(t, path) == 0 {
		t.Fatal("no block is allocated to the file")
	}
	s := newStorageService(t, root)
	before := usedBytes(t, s)

	// When: a hard link to the file is added
	if err := os.Link(path, filepath.Join(root, "link")); err != nil {
		t.Fatal(err)
	}

	// Then: the value does not change
	if got := usedBytes(t, s); got != before {
		t.Errorf("GetStorageUsage() = %d, want %d", got, before)
	}
}

func TestGetStorageUsage_symlink(t *testing.T) {
	// Given: a symbolic link to a large file outside the data directory
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "large")
	writeSyncedFile(t, target, 1<<20)
	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}

	// When: the storage usage is requested
	got := usedBytes(t, newStorageService(t, root))

	// Then: only the link is counted
	if want := lstatBytes(t, root, link); got != want {
		t.Errorf("GetStorageUsage() = %d, want %d", got, want)
	}
}

func TestGetStorageUsage_unreadableDirectory(t *testing.T) {
	// Given: a directory that cannot be read
	root := t.TempDir()
	sub := filepath.Join(root, "sub")
	mkdir(t, sub)
	makeUnreadable(t, sub)

	// When: the storage usage is requested
	res, err := newStorageService(t, root).GetStorageUsage(context.Background(), &proto.GetStorageUsageRequest{})

	// Then: an error is returned instead of a value that is too small
	if err == nil || res != nil {
		t.Errorf("GetStorageUsage() = %v, %v, want an error and no value", res, err)
	}
}

func TestGetStorageUsage_lostAndFound(t *testing.T) {
	// setup makes lost+found with a file in the parent directory.
	setup := func(t *testing.T, parent string) (string, string) {
		t.Helper()
		dir := filepath.Join(parent, "lost+found")
		mkdir(t, dir)
		inside := filepath.Join(dir, "inside")
		writeSyncedFile(t, inside, 100_000)
		return dir, inside
	}

	t.Run("a readable one is counted with its contents", func(t *testing.T) {
		// Given: lost+found that the agent can read
		root := t.TempDir()
		dir, inside := setup(t, root)

		// When: the storage usage is requested
		got := usedBytes(t, newStorageService(t, root))

		// Then: its contents are counted
		if want := lstatBytes(t, root, dir, inside); got != want {
			t.Errorf("GetStorageUsage() = %d, want %d", got, want)
		}
	})

	t.Run("an unreadable one in the data directory is skipped", func(t *testing.T) {
		// Given: lost+found that the agent cannot read, and another file
		root := t.TempDir()
		dir, _ := setup(t, root)
		file := filepath.Join(root, "server.properties")
		writeSyncedFile(t, file, 100)
		makeUnreadable(t, dir)

		// When: the storage usage is requested
		got := usedBytes(t, newStorageService(t, root))

		// Then: the rest is counted, and the directory itself once
		if want := lstatBytes(t, root, dir, file); got != want {
			t.Errorf("GetStorageUsage() = %d, want %d", got, want)
		}
	})

	t.Run("an unreadable one in a subdirectory is an error", func(t *testing.T) {
		// Given: a lost+found that is not the one of the file system
		root := t.TempDir()
		sub := filepath.Join(root, "sub")
		mkdir(t, sub)
		dir, _ := setup(t, sub)
		makeUnreadable(t, dir)

		// When: the storage usage is requested
		_, err := newStorageService(t, root).GetStorageUsage(context.Background(), &proto.GetStorageUsageRequest{})

		// Then: an error is returned
		if err == nil {
			t.Error("GetStorageUsage() error = nil, want error")
		}
	})
}
