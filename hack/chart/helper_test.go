// Package chart_test renders the Helm chart in charts/mcing with helm and
// checks the result against the manifests in config/.
package chart_test

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	"sigs.k8s.io/yaml"

	"github.com/stretchr/testify/require"
)

const (
	releaseName = "mcing"
	namespace   = "mcing-system"
)

// rootDir returns the root of the repository.
func rootDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.Abs(filepath.Join("..", ".."))
	require.NoError(t, err)
	return dir
}

// render runs helm template with the arguments and returns the objects by "Kind/name".
func render(t *testing.T, args ...string) (map[string][]byte, error) {
	t.Helper()
	root := rootDir(t)
	cmdArgs := append([]string{
		"template", releaseName, filepath.Join(root, "charts", "mcing"), "--namespace", namespace,
	}, args...)
	cmd := exec.CommandContext(t.Context(), "helm", cmdArgs...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, errors.New(stderr.String())
	}
	return splitObjects(t, out), nil
}

func mustRender(t *testing.T, args ...string) map[string][]byte {
	t.Helper()
	objects, err := render(t, args...)
	require.NoError(t, err)
	return objects
}

func splitObjects(t *testing.T, manifests []byte) map[string][]byte {
	t.Helper()
	objects := map[string][]byte{}
	reader := utilyaml.NewYAMLReader(bufio.NewReader(bytes.NewReader(manifests)))
	for {
		doc, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		var obj unstructured.Unstructured
		require.NoError(t, yaml.Unmarshal(doc, &obj.Object))
		if obj.Object == nil {
			continue // only comments
		}
		key := obj.GetKind() + "/" + obj.GetName()
		require.NotContains(t, objects, key, "duplicated object")
		objects[key] = doc
	}
	return objects
}

// decode decodes the object strictly, so that unknown fields are errors.
func decode[T any](t *testing.T, objects map[string][]byte, key string) *T {
	t.Helper()
	doc, ok := objects[key]
	require.True(t, ok, "%s is not rendered; got %v", key, keys(objects))
	var obj T
	require.NoError(t, yaml.UnmarshalStrict(doc, &obj), key)
	return &obj
}

// readConfig reads the document of the kind from a multi-document file in config/.
func readConfig[T any](t *testing.T, path, kind string) *T {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(rootDir(t), path))
	require.NoError(t, err)
	for key, doc := range splitObjects(t, content) {
		if strings.HasPrefix(key, kind+"/") {
			var obj T
			require.NoError(t, yaml.UnmarshalStrict(doc, &obj))
			return &obj
		}
	}
	require.FailNow(t, "not found", "%s in %s", kind, path)
	return nil
}

// readConfigSpec returns the spec of the object "Kind/name" from a multi-document file in config/.
func readConfigSpec(t *testing.T, path, key string) map[string]any {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(rootDir(t), path))
	require.NoError(t, err)
	return specOf(t, splitObjects(t, content), key)
}

// specOf returns the spec of the object "Kind/name".
func specOf(t *testing.T, objects map[string][]byte, key string) map[string]any {
	t.Helper()
	doc, ok := objects[key]
	require.True(t, ok, "%s is not rendered; got %v", key, keys(objects))
	obj := map[string]any{}
	require.NoError(t, yaml.Unmarshal(doc, &obj))
	spec, ok := obj["spec"].(map[string]any)
	require.True(t, ok, key)
	return spec
}

func keys(objects map[string][]byte) []string {
	result := make([]string, 0, len(objects))
	for k := range objects {
		result = append(result, k)
	}
	slices.Sort(result)
	return result
}

func managerArgs(t *testing.T, objects map[string][]byte) []string {
	t.Helper()
	deploy := decode[appsv1.Deployment](t, objects, "Deployment/mcing-controller")
	require.Len(t, deploy.Spec.Template.Spec.Containers, 1)
	return deploy.Spec.Template.Spec.Containers[0].Args
}

type chart struct {
	Version    string `json:"version"`
	AppVersion string `json:"appVersion"`
}

func chartYAML(t *testing.T) chart {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(rootDir(t), "charts", "mcing", "Chart.yaml"))
	require.NoError(t, err)
	var c chart
	require.NoError(t, yaml.Unmarshal(content, &c))
	return c
}
