package download

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildExcludes(t *testing.T) {
	tests := []struct {
		name     string
		spec     []string
		flags    []string
		expected []string
	}{
		{name: "defaults only", expected: []string{"session.lock"}},
		{
			name:     "spec then flags",
			spec:     []string{"logs"},
			flags:    []string{"*.jar"},
			expected: []string{"session.lock", "logs", "*.jar"},
		},
		{
			name:     "duplicates and empty patterns are dropped",
			spec:     []string{"logs", "", "session.lock"},
			flags:    []string{"logs", "cache"},
			expected: []string{"session.lock", "logs", "cache"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.expected, BuildExcludes(tt.spec, tt.flags))
		})
	}
}
