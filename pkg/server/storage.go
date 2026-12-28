package server

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"syscall"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/kmdkuk/mcing/pkg/proto"
)

// statBlockSize is the unit of st_blocks, which is 512 bytes on every file system.
const statBlockSize = 512

// GetStorageUsage returns the storage used by the files in the data directory.
func (s agentService) GetStorageUsage(
	ctx context.Context,
	_ *proto.GetStorageUsageRequest,
) (*proto.GetStorageUsageResponse, error) {
	// A system call can hang, for example on NFS, so a walk may outlive its request.
	// Do not let them pile up.
	if !s.storageMu.TryLock() {
		return nil, status.Error(codes.Unavailable, "another request is still reading the storage usage")
	}
	defer s.storageMu.Unlock()

	used, err := storageUsage(ctx, s.dataPath)
	if err != nil {
		if ctx.Err() != nil {
			return nil, status.FromContextError(ctx.Err()).Err()
		}
		return nil, fmt.Errorf("failed to read the storage usage of %s: %w", s.dataPath, err)
	}
	return &proto.GetStorageUsageResponse{UsedBytes: used}, nil
}

// storageUsage returns the sum of the blocks allocated to root and everything under it, like du.
// Symbolic links are not followed.
func storageUsage(ctx context.Context, root string) (int64, error) {
	// WalkDir calls lstat on root before the first callback.
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	w := &storageWalk{root: root, used: 0, seen: make(map[inode]struct{})}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return w.visit(path, d, err)
	})
	if err != nil {
		return 0, err
	}
	return w.used, nil
}

// inode identifies a file, so that its hard links are counted once.
type inode struct {
	dev uint64
	ino uint64
}

type storageWalk struct {
	root string
	used int64
	seen map[inode]struct{}
}

// visit adds one entry of the walk. It has the meaning of [fs.WalkDirFunc].
func (w *storageWalk) visit(path string, d fs.DirEntry, err error) error {
	if err != nil {
		// The server removes files while the walk runs. A missing root is an error, never 0.
		if errors.Is(err, fs.ErrNotExist) && path != w.root {
			return nil
		}
		// ext4 creates lost+found, owned by root with mode 0700, so the agent cannot read it.
		// Its own blocks are already counted, because WalkDir visits a directory before reading it.
		if errors.Is(err, fs.ErrPermission) && path == filepath.Join(w.root, "lost+found") {
			return fs.SkipDir
		}
		return err
	}

	info, err := d.Info()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) && path != w.root {
			// Do not read a directory that has gone.
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		return err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("no file system information of %s", path)
	}
	if !info.IsDir() && st.Nlink > 1 {
		// Dev is not uint64 on every system that runs the tests, for example int32 on macOS.
		//nolint:unconvert // needed on macOS
		key := inode{dev: uint64(st.Dev), ino: st.Ino}
		if _, ok := w.seen[key]; ok {
			return nil
		}
		w.seen[key] = struct{}{}
	}
	w.used += st.Blocks * statBlockSize
	return nil
}
