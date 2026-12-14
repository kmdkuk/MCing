package verify_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// reference is a path written in a Markdown file, with the line it appears on.
type reference struct {
	line   int
	target string
}

// page is what the checks need from a Markdown file.
type page struct {
	links   []reference
	related []reference
}

// parsePage collects the link targets and the "related" paths of a Markdown file.
func parsePage(content string) page {
	lines := strings.Split(content, "\n")
	related, bodyStart := parseHeader(lines)
	return page{links: parseLinks(lines, bodyStart), related: related}
}

// parseHeader reads the front matter, or the HTML comment used instead of it in
// docs/product. It returns the "related" entries and the index of the first line
// after the header.
func parseHeader(lines []string) ([]reference, int) {
	var end string
	switch strings.TrimSpace(lines[0]) {
	case "---":
		end = "---"
	case "<!--":
		end = "-->"
	default:
		return nil, 0
	}

	var related []reference
	inRelated := false
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if line == end {
			return related, i + 1
		}
		item, isItem := strings.CutPrefix(line, "- ")
		switch {
		case line == "related:":
			inRelated = true
		case inRelated && isItem:
			related = append(related, reference{line: i + 1, target: strings.TrimSpace(item)})
		default:
			inRelated = false
		}
	}
	return related, len(lines)
}

// parseLinks returns the targets of inline links and reference definitions,
// ignoring code blocks and code spans.
func parseLinks(lines []string, start int) []reference {
	inline := regexp.MustCompile(`\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)`)
	definition := regexp.MustCompile(`^ {0,3}\[[^\]^]+\]:\s*<?([^\s>]+)>?`)

	var links []reference
	fence := ""
	for i := start; i < len(lines); i++ {
		marker := fenceMarker(lines[i])
		switch {
		case fence == "" && marker != "":
			fence = marker
			continue
		case fence != "":
			if strings.HasPrefix(marker, fence) && strings.TrimSpace(lines[i]) == marker {
				fence = ""
			}
			continue
		}

		text := stripCodeSpans(lines[i])
		matches := inline.FindAllStringSubmatch(text, -1)
		if m := definition.FindStringSubmatch(text); m != nil {
			matches = append(matches, m)
		}
		for _, m := range matches {
			links = append(links, reference{line: i + 1, target: m[1]})
		}
	}
	return links
}

// fenceMarker returns the run of backticks or tildes that starts a code fence
// on the line, or an empty string.
func fenceMarker(line string) string {
	const minFence = 3
	trimmed := strings.TrimSpace(line)
	for _, char := range []string{"`", "~"} {
		length := len(trimmed) - len(strings.TrimLeft(trimmed, char))
		if length >= minFence {
			return trimmed[:length]
		}
	}
	return ""
}

// stripCodeSpans removes the code spans of a line. A span ends with a run of
// backticks of the same length as the one that opened it.
func stripCodeSpans(line string) string {
	runs := regexp.MustCompile("`+").FindAllStringIndex(line, -1)

	var out strings.Builder
	copied := 0
	for i := 0; i < len(runs); i++ {
		length := runs[i][1] - runs[i][0]
		for j := i + 1; j < len(runs); j++ {
			if runs[j][1]-runs[j][0] == length {
				out.WriteString(line[copied:runs[i][0]])
				copied = runs[j][1]
				i = j
				break
			}
		}
	}
	out.WriteString(line[copied:])
	return out.String()
}

func TestParsePage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		links   []reference
		related []reference
	}{
		{
			name:    "inline links, images and titles",
			content: "[a](a.md) ![b](<b.png>)\n[c](c.md#x \"title\")",
			links:   []reference{{1, "a.md"}, {1, "b.png"}, {2, "c.md#x"}},
			related: nil,
		},
		{
			name:    "reference definition",
			content: "see [a][id]\n\n[id]: a.md\n[^note]: not a link",
			links:   []reference{{3, "a.md"}},
			related: nil,
		},
		{
			name:    "code is ignored",
			content: "`[a](a.md)` ``x ` [b](b.md)``\n```md\n[c](c.md)\n```\n[`d`](d.md)",
			links:   []reference{{5, "d.md"}},
			related: nil,
		},
		{
			name:    "front matter",
			content: "---\nrelated:\n  - a/\n  - b.go\nupdate_when: x\n---\n[c](c.md)",
			links:   []reference{{7, "c.md"}},
			related: []reference{{3, "a/"}, {4, "b.go"}},
		},
		{
			name:    "comment header",
			content: "<!--\nrelated:\n  - a.go\n-->\n\n# Title",
			links:   nil,
			related: []reference{{3, "a.go"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// Given: the content of a page
			// When: parsing it
			got := parsePage(tt.content)

			// Then: the references are found
			assert.Equal(t, tt.links, got.links)
			assert.Equal(t, tt.related, got.related)
		})
	}
}
