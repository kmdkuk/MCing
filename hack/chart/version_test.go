package chart_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"sigs.k8s.io/yaml"

	"github.com/stretchr/testify/require"
)

type image struct {
	Name   string `json:"name"`
	NewTag string `json:"newTag"`
}

// TestChartVersion checks that the release PR bumped the chart together with the image tag.
func TestChartVersion(t *testing.T) {
	t.Parallel()

	// Given: Chart.yaml and kustomization.yaml
	content, err := os.ReadFile(filepath.Join(rootDir(t), "kustomization.yaml"))
	require.NoError(t, err)
	var kustomization struct {
		Images []image `json:"images"`
	}
	require.NoError(t, yaml.Unmarshal(content, &kustomization))
	idx := slices.IndexFunc(kustomization.Images, func(i image) bool {
		return i.Name == "ghcr.io/kmdkuk/mcing-controller"
	})
	require.NotEqual(t, -1, idx)

	// When: the versions are compared
	c := chartYAML(t)

	// Then: they are the same release
	msg := "run `make helm-chart-version CHART_VERSION=<version>` when bumping the release version"
	require.Equal(t, kustomization.Images[idx].NewTag, c.Version, msg)
	require.Equal(t, kustomization.Images[idx].NewTag, c.AppVersion, msg)
}
