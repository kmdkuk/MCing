package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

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
