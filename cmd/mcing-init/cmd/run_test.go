package cmd

import (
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
