package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kmdkuk/mcing/pkg/config"
)

// makeConfigMapDir lays out files the way the kubelet mounts a ConfigMap:
// the data lives in a hidden timestamped directory, and each key is a symlink through "..data".
func makeConfigMapDir(t *testing.T, data map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	tsDir := filepath.Join(dir, "..2026_01_01_00_00_00.000000000")
	require.NoError(t, os.Mkdir(tsDir, 0o750))
	for k, v := range data {
		require.NoError(t, os.WriteFile(filepath.Join(tsDir, k), []byte(v), 0o600))
	}
	require.NoError(t, os.Symlink(filepath.Base(tsDir), filepath.Join(dir, "..data")))
	for k := range data {
		require.NoError(t, os.Symlink(filepath.Join("..data", k), filepath.Join(dir, k)))
	}
	return dir
}

func TestReadConfigDir(t *testing.T) {
	t.Parallel()

	// Given: a mounted ConfigMap with two keys
	data := map[string]string{"server.properties": "motd=hello\n", "ops.json": "[]"}
	dir := makeConfigMapDir(t, data)

	// When: the directory is read
	got, err := readConfigDir(dir)

	// Then: only the keys are returned, and the hash matches the one of the ConfigMap data
	require.NoError(t, err)
	assert.Equal(t, data, got)
	assert.Equal(t, config.HashConfigData(data), config.HashConfigData(got))
}

func TestReadConfigDirMissing(t *testing.T) {
	t.Parallel()

	// Given: a directory that does not exist
	dir := filepath.Join(t.TempDir(), "missing")

	// When: the directory is read
	_, err := readConfigDir(dir)

	// Then: it fails
	assert.Error(t, err)
}

func TestWriteConfigHash(t *testing.T) {
	t.Parallel()

	// Given: a termination message file
	path := filepath.Join(t.TempDir(), "termination-log")
	data := map[string]string{"server.properties": "motd=hello\n"}

	// When: the hash is written
	require.NoError(t, writeConfigHash(path, data))

	// Then: the file holds the hash of the data
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, config.HashConfigData(data), string(b))
}

func TestCopyFileList(t *testing.T) {
	// Paths are written as literals, not constants, so that a wrong constant
	// in copyFileList is caught.
	configFiles := []copyEntry{
		{from: "/mcing-config/banned-ips.json", to: "/data/banned-ips.json", needs: true, isBin: false},
		{from: "/mcing-config/banned-players.json", to: "/data/banned-players.json", needs: true, isBin: false},
		{from: "/mcing-config/ops.json", to: "/data/ops.json", needs: true, isBin: false},
		{from: "/mcing-config/whitelist.json", to: "/data/whitelist.json", needs: true, isBin: false},
	}

	tests := []struct {
		name string
		cfg  Config
		want []copyEntry
	}{
		{
			name: "lazymc disabled",
			cfg:  Config{EnableLazyMC: false},
			want: append(append([]copyEntry{}, configFiles...),
				copyEntry{from: "/lazymc/lazymc", to: "/opt/lazymc/lazymc", needs: false, isBin: true},
				copyEntry{from: "/lazymc/LICENSE", to: "/opt/lazymc/LICENSE", needs: false, isBin: false},
			),
		},
		{
			name: "lazymc enabled",
			cfg:  Config{EnableLazyMC: true},
			want: append(append([]copyEntry{}, configFiles...),
				copyEntry{from: "/lazymc/lazymc", to: "/opt/lazymc/lazymc", needs: true, isBin: true},
				copyEntry{from: "/lazymc/LICENSE", to: "/opt/lazymc/LICENSE", needs: true, isBin: false},
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Given: the config of mcing-init
			// When: the list of files to copy is built
			got := copyFileList(tt.cfg)

			// Then: each file is copied from its source to its own destination
			assert.Equal(t, tt.want, got)

			// Then: no two files are written to the same destination
			seen := map[string]bool{}
			for _, e := range got {
				assert.Falsef(t, seen[e.to], "duplicated destination: %s", e.to)
				seen[e.to] = true
			}
		})
	}
}

func TestCopyConsistently(t *testing.T) {
	t.Parallel()

	initial := map[string]string{"server.properties": "motd=hello\n"}
	updated := map[string]string{"server.properties": "motd=updated\n"}

	tests := []struct {
		name string
		// changes is how many of the first calls of copyFn change the configuration.
		changes        int
		wantCalls      int
		wantConsistent bool
		wantData       map[string]string
	}{
		{
			name:           "unchanged during the copy",
			changes:        0,
			wantCalls:      1,
			wantConsistent: true,
			wantData:       initial,
		},
		{
			name:           "changed during the first copy",
			changes:        1,
			wantCalls:      2,
			wantConsistent: true,
			wantData:       updated,
		},
		{
			name:           "changed during every copy",
			changes:        3,
			wantCalls:      3,
			wantConsistent: false,
			wantData:       nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: a mounted ConfigMap, and a copy during which the kubelet may update it
			dir := makeConfigMapDir(t, initial)
			calls := 0
			copyFn := func() error {
				calls++
				if calls <= tt.changes {
					content := fmt.Sprintf("motd=change%d\n", calls)
					if calls == tt.changes {
						content = updated["server.properties"]
					}
					return os.WriteFile(filepath.Join(dir, "server.properties"), []byte(content), 0o600)
				}
				return nil
			}

			// When: the configuration is copied with up to three attempts
			data, consistent, err := copyConsistently(dir, 3, copyFn)

			// Then: the copy is retried until the configuration stops changing
			require.NoError(t, err)
			assert.Equal(t, tt.wantCalls, calls)
			assert.Equal(t, tt.wantConsistent, consistent)
			assert.Equal(t, tt.wantData, data)
		})
	}
}

func TestCopyConsistentlyCopyError(t *testing.T) {
	t.Parallel()

	// Given: a copy that fails
	dir := makeConfigMapDir(t, map[string]string{"server.properties": "motd=hello\n"})
	copyErr := errors.New("copy failed")

	// When: the configuration is copied
	_, consistent, err := copyConsistently(dir, 3, func() error { return copyErr })

	// Then: the error is returned
	require.ErrorIs(t, err, copyErr)
	assert.False(t, consistent)
}
