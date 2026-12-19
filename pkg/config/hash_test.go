package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHashConfigData(t *testing.T) {
	t.Parallel()

	base := map[string]string{"server.properties": "motd=a\n", "ops.json": "[]"}

	tests := []struct {
		name  string
		other map[string]string
		equal bool
	}{
		{
			name:  "same data",
			other: map[string]string{"ops.json": "[]", "server.properties": "motd=a\n"},
			equal: true,
		},
		{
			name:  "changed value",
			other: map[string]string{"server.properties": "motd=b\n", "ops.json": "[]"},
			equal: false,
		},
		{
			name:  "added key",
			other: map[string]string{"server.properties": "motd=a\n", "ops.json": "[]", "whitelist.json": "[]"},
			equal: false,
		},
		{
			name:  "removed key",
			other: map[string]string{"server.properties": "motd=a\n"},
			equal: false,
		},
		{
			name:  "content moved between key and value",
			other: map[string]string{"server.properties": "motd=a\nops.json[]"},
			equal: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: two sets of ConfigMap data
			// When: both are hashed
			got := HashConfigData(tt.other)
			want := HashConfigData(base)

			// Then: the hashes are equal only when the data is equal
			assert.Equal(t, tt.equal, got == want)
		})
	}
}

func TestHashConfigDataEmpty(t *testing.T) {
	t.Parallel()

	// Given: nil and empty data
	// When/Then: they have the same hash with the algorithm prefix
	assert.Equal(t, HashConfigData(nil), HashConfigData(map[string]string{}))
	assert.Regexp(t, `^sha256:[0-9a-f]{64}$`, HashConfigData(nil))
}
