package download

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	agent "github.com/kmdkuk/mcing/pkg/proto"
)

type brokenArchive struct {
	name string
	// content is what tar writes to stdout.
	content []byte
	// errIs is checked with errors.Is when set.
	errIs error
}

// flipByte returns a copy of data with the i-th byte from the end inverted.
func flipByte(data []byte, i int) []byte {
	flipped := bytes.Clone(data)
	flipped[len(flipped)-i] ^= 0xff
	return flipped
}

func brokenArchives(t *testing.T) []brokenArchive {
	t.Helper()
	const tarBlockSize = 512
	archive := newArchive(t)
	tarData := newTar(t)
	// A gzip stream ends with a CRC-32 and the uncompressed size, of 4 bytes each.
	return []brokenArchive{
		{name: "no output", content: nil, errIs: io.EOF},
		{name: "not gzip", content: []byte("tar: /data: Cannot open"), errIs: gzip.ErrHeader},
		{name: "truncated gzip stream", content: archive[:len(archive)/2], errIs: io.ErrUnexpectedEOF},
		{name: "missing gzip trailer", content: archive[:len(archive)-8], errIs: io.ErrUnexpectedEOF},
		{name: "truncated gzip trailer", content: archive[:len(archive)-1], errIs: io.ErrUnexpectedEOF},
		{name: "wrong checksum", content: flipByte(archive, 8), errIs: gzip.ErrChecksum},
		{name: "wrong uncompressed size", content: flipByte(archive, 1), errIs: gzip.ErrChecksum},
		{name: "data after the gzip stream", content: append(bytes.Clone(archive), 'x'), errIs: nil},
		{name: "data after zeros", content: append(bytes.Clone(archive), 0, 0, 'x'), errIs: nil},
		{name: "truncated tar header", content: gzipBytes(t, tarData[:tarBlockSize/2]), errIs: io.ErrUnexpectedEOF},
		{name: "truncated tar entry", content: gzipBytes(t, tarData[:2*tarBlockSize]), errIs: io.ErrUnexpectedEOF},
		{name: "malformed tar header", content: gzipBytes(t, bytes.Repeat([]byte("x"), 1024)), errIs: tar.ErrHeader},
	}
}

// requireContent checks that the file at path holds content, or does not exist if content is empty.
func requireContent(t *testing.T, path, content string) {
	t.Helper()
	if content == "" {
		require.NoFileExists(t, path)
		return
	}
	got, err := os.ReadFile(path)
	require.NoError(t, err)
	require.Equal(t, content, string(got), "a broken download must not touch an existing file")
}

// newRunningDownload returns a Downloader of a running server. The caller sets up tar and save-on.
// When the test ends, it checks the mocks and that the connections to the agent were closed once.
func newRunningDownload(t *testing.T, output string) (*Downloader, *MockKubeExecutor, *MockAgentClient) {
	t.Helper()
	mk := new(MockKubeExecutor)
	ma := new(MockAgentClient)
	expectPortForward(mk, nil)
	expectServerState(ma, agent.ServerState_SERVER_STATE_RUNNING, nil)
	expectSaveOffAndFlush(ma)
	d := NewDownloader(newTestOptions(output), newFakeClient(t, newMinecraft(nil), nil), mk)
	closeCount := 0
	d.agentFactory = func(_ int) (agent.AgentClient, func() error, error) {
		return ma, func() error { closeCount++; return nil }, nil
	}
	t.Cleanup(func() {
		require.Equal(t, 1, closeCount, "the connection to the agent must be closed once")
		requireStopped(t, portForwardStopCh(mk))
		mk.AssertExpectations(t)
		ma.AssertExpectations(t)
	})
	return d, mk, ma
}

// runBrokenArchive downloads from a running server whose tar writes a broken archive although Exec succeeds.
func runBrokenArchive(t *testing.T, tt brokenArchive, existing string) {
	t.Helper()

	// Given: an output file, if existing is not empty, and a tar whose output is broken
	dir := t.TempDir()
	output := filepath.Join(dir, "test-output.tar.gz")
	if existing != "" {
		require.NoError(t, os.WriteFile(output, []byte(existing), 0o600))
	}
	d, mk, ma := newRunningDownload(t, output)
	expectTar(mk, []string{"session.lock"}, nil).Run(writeStdout(tt.content))
	expectSaveOn(ma, nil)

	// When: a download runs
	err := d.Run(context.Background())

	// Then: it fails, the output is as before and auto-save is enabled again
	require.ErrorContains(t, err, "failed to validate the downloaded archive")
	if tt.errIs != nil {
		require.ErrorIs(t, err, tt.errIs)
	}
	requireContent(t, output, existing)
	requireNoTempFiles(t, dir, filepath.Base(output))
}

func TestDownloader_BrokenArchiveIsRejected(t *testing.T) {
	for _, tt := range brokenArchives(t) {
		t.Run(tt.name+" without an existing file", func(t *testing.T) {
			runBrokenArchive(t, tt, "")
		})
		t.Run(tt.name+" with an existing file", func(t *testing.T) {
			runBrokenArchive(t, tt, "old")
		})
	}
}

func TestDownloader_AutoSaveIsEnabledBeforeValidation(t *testing.T) {
	// Given: an existing file, and a complete archive that is cut short while save-on runs.
	// A validation before save-on would pass and publish the archive.
	dir := t.TempDir()
	output := filepath.Join(dir, "test-output.tar.gz")
	require.NoError(t, os.WriteFile(output, []byte("old"), 0o600))
	d, mk, ma := newRunningDownload(t, output)
	archive := newArchive(t)
	expectTar(mk, []string{"session.lock"}, nil).Run(writeStdout(archive))
	expectSaveOn(ma, nil).Run(func(_ mock.Arguments) {
		tmp, err := filepath.Glob(filepath.Join(dir, ".test-output.tar.gz.*.tmp"))
		require.NoError(t, err)
		require.Len(t, tmp, 1, "the archive must not be published yet")
		requireContent(t, output, "old")
		require.NoError(t, os.Truncate(tmp[0], int64(len(archive)-1)))
	})

	// When: a download runs
	err := d.Run(context.Background())

	// Then: the validation saw what save-on left behind
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	requireContent(t, output, "old")
	requireNoTempFiles(t, dir, filepath.Base(output))
}

func TestDownloader_BrokenArchiveAndSaveOnFailureAreBothReported(t *testing.T) {
	// Given: a tar whose output is cut short, and a save-on that fails
	dir := t.TempDir()
	output := filepath.Join(dir, "test-output.tar.gz")
	require.NoError(t, os.WriteFile(output, []byte("old"), 0o600))
	d, mk, ma := newRunningDownload(t, output)
	archive := newArchive(t)
	expectTar(mk, []string{"session.lock"}, nil).Run(writeStdout(archive[:len(archive)/2]))
	expectSaveOn(ma, errFailed)

	// When: a download runs
	err := d.Run(context.Background())

	// Then: both errors are reported
	require.ErrorIs(t, err, io.ErrUnexpectedEOF)
	require.ErrorIs(t, err, errFailed)
	require.ErrorContains(t, err, staysDisabled)
	requireContent(t, output, "old")
	requireNoTempFiles(t, dir, filepath.Base(output))
}

// TestDownloader_InterruptAfterTar cancels the context after tar has delivered a complete archive, as a signal would.
func TestDownloader_InterruptAfterTar(t *testing.T) {
	tests := []struct {
		name         string
		duringSaveOn bool
	}{
		{name: "before Exec returns", duringSaveOn: false},
		{name: "while save-on runs", duringSaveOn: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: an existing file and a download that is interrupted after the archive is written
			dir := t.TempDir()
			output := filepath.Join(dir, "test-output.tar.gz")
			require.NoError(t, os.WriteFile(output, []byte("old"), 0o600))
			d, mk, ma := newRunningDownload(t, output)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			writeArchive := writeStdout(newArchive(t))
			expectTar(mk, []string{"session.lock"}, nil).Run(func(args mock.Arguments) {
				// Exec starts with a live context, and returns nil after the signal.
				require.NoError(t, ctx.Err())
				writeArchive(args)
				if !tt.duringSaveOn {
					cancel()
				}
			})
			expectSaveOn(ma, nil).Run(func(args mock.Arguments) {
				saveOnCtx, ok := args.Get(0).(context.Context)
				require.True(t, ok)
				require.NoError(t, saveOnCtx.Err(), "save-on needs its own context")
				_, hasDeadline := saveOnCtx.Deadline()
				require.True(t, hasDeadline, "save-on needs a timeout")
				if tt.duringSaveOn {
					cancel()
				}
			})

			// When: the download runs
			err := d.Run(ctx)

			// Then: the archive is not published
			require.ErrorIs(t, err, context.Canceled)
			require.ErrorContains(t, err, "failed to validate the downloaded archive")
			requireContent(t, output, "old")
			requireNoTempFiles(t, dir, filepath.Base(output))
		})
	}
}
