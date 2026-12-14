// Package verify_test checks the files of the repository that no other tool checks.
package verify_test

import (
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// repository holds the Markdown files of the working tree, by their slash
// separated path from the root.
type repository struct {
	root  string
	pages map[string]page
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir
	out, err := cmd.Output()
	require.NoError(t, err, "git %s", strings.Join(args, " "))
	return string(out)
}

// loadRepository reads the Markdown files that are tracked, or untracked and not ignored.
func loadRepository(t *testing.T) repository {
	t.Helper()
	root := strings.TrimSpace(git(t, ".", "rev-parse", "--show-toplevel"))
	list := git(t, root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.md")

	repo := repository{root: root, pages: map[string]page{}}
	for name := range strings.SplitSeq(strings.TrimSuffix(list, "\x00"), "\x00") {
		if name == "" {
			continue // no files are listed
		}
		content, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if os.IsNotExist(err) {
			continue // deleted but not staged yet
		}
		require.NoError(t, err)
		repo.pages[name] = parsePage(string(content))
	}
	return repo
}

// resolve returns the path from the root that a link in the file points to.
// The second value is false for links that do not point to a file.
func resolve(file, target string) (string, bool) {
	if regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9+.-]*:|//)`).MatchString(target) {
		return "", false
	}
	target, _, _ = strings.Cut(target, "#")
	target, _, _ = strings.Cut(target, "?")
	if target == "" {
		return "", false
	}
	if decoded, err := url.PathUnescape(target); err == nil {
		target = decoded
	}
	if rest, ok := strings.CutPrefix(target, "/"); ok {
		return path.Clean(rest), true
	}
	return path.Join(path.Dir(file), target), true
}

func (r repository) exists(name string) bool {
	_, err := os.Stat(filepath.Join(r.root, filepath.FromSlash(name)))
	return err == nil
}

func TestMarkdownLinks(t *testing.T) {
	t.Parallel()
	repo := loadRepository(t)

	for file, p := range repo.pages {
		for _, link := range p.links {
			name, ok := resolve(file, link.target)
			if ok && !repo.exists(name) {
				t.Errorf("%s:%d: broken link %q. Fix the path, or remove the link if the file is gone",
					file, link.line, link.target)
			}
		}
	}
}

func TestRelatedPaths(t *testing.T) {
	t.Parallel()
	repo := loadRepository(t)

	for file, p := range repo.pages {
		for _, related := range p.related {
			if !repo.exists(related.target) {
				t.Errorf("%s:%d: related path %q does not exist. Set it to where the code is now, "+
					"and check that the page still describes it", file, related.line, related.target)
			}
		}
	}
}

func TestDocsIndexed(t *testing.T) {
	t.Parallel()
	repo := loadRepository(t)
	indexes := map[string]string{
		"docs/ai":      "docs/ai/README.md",
		"docs/human":   "docs/human/README.md",
		"docs/product": "docs/product/SUMMARY.md",
	}

	for dir, index := range indexes {
		indexPage, found := repo.pages[index]
		require.True(t, found, "%s is missing. It must list every page in %s/", index, dir)

		var listed []string
		for _, link := range indexPage.links {
			if name, ok := resolve(index, link.target); ok {
				listed = append(listed, name)
			}
		}
		for file := range repo.pages {
			if strings.HasPrefix(file, dir+"/") && file != index && !slices.Contains(listed, file) {
				t.Errorf("%s: not listed. Add a link to it in %s", file, index)
			}
		}
	}
}
