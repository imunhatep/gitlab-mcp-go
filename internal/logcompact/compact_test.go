package logcompact

import (
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// clusterFor returns the cluster whose template contains substr, or fails.
func clusterFor(t *testing.T, s *Summary, substr string) Cluster {
	t.Helper()
	for _, c := range s.Clusters {
		if strings.Contains(c.Template, substr) {
			return c
		}
	}
	t.Fatalf("no cluster template containing %q in %+v", substr, s.Clusters)
	return Cluster{}
}

func TestCompactGroupsRepeatedLines(t *testing.T) {
	var b strings.Builder
	// 100 near-identical download lines that differ only in variable tokens.
	for i := range 100 {
		fmt.Fprintf(&b, "Downloading package-%d version 1.2.3\n", i)
	}
	// A couple of unique error lines.
	b.WriteString("ERROR: build failed with exit code 2\n")
	b.WriteString("FATAL: could not connect to registry\n")

	s, err := Compact(strings.NewReader(b.String()), Options{})
	require.NoError(t, err)

	assert.Equal(t, 102, s.TotalLines)
	assert.False(t, s.Truncated)

	// The 100 download lines collapse into a single ranked-first template with
	// wildcards where the variable tokens were.
	top := s.Clusters[0]
	assert.Equal(t, 100, top.Count)
	assert.Contains(t, top.Template, "Downloading")
	assert.Contains(t, top.Template, "<*>")
	// Sample is a concrete real line, not the wildcard template.
	assert.Contains(t, top.Sample, "Downloading package-")
	assert.NotContains(t, top.Sample, "<*>")

	// The unique errors survive as their own low-count clusters.
	assert.Equal(t, 1, clusterFor(t, s, "build failed").Count)
	assert.Equal(t, 1, clusterFor(t, s, "could not connect").Count)
}

func TestCompactStripsCINoise(t *testing.T) {
	// ANSI colour, a section marker with an epoch, and a \r progress redraw.
	input := "\x1b[32mDownloading package-1 version 1.2.3\x1b[0m\n" +
		"section_start:1699999999:step_script\r\x1b[0Ksome banner\n" +
		"progress 10%\rprogress 100% done\n"

	s, err := Compact(strings.NewReader(input), Options{})
	require.NoError(t, err)

	// The section marker line is dropped entirely; only the two real lines
	// (plus the section's trailing "some banner") remain.
	for _, c := range s.Clusters {
		assert.NotContains(t, c.Template, "section_start")
		assert.NotContains(t, c.Template, "\x1b", "ANSI escapes must be stripped")
	}
	// The \r progress line collapses to its final visible segment.
	c := clusterFor(t, s, "progress")
	assert.Contains(t, c.Sample, "100% done")
	assert.NotContains(t, c.Sample, "progress 10%")
}

func TestCompactMaxClustersCap(t *testing.T) {
	var b strings.Builder
	// 5 distinct, non-collapsing templates.
	b.WriteString("alpha one two\n")
	b.WriteString("bravo three four\n")
	b.WriteString("charlie five six\n")
	b.WriteString("delta seven eight\n")
	b.WriteString("echo nine ten\n")

	s, err := Compact(strings.NewReader(b.String()), Options{MaxClusters: 2})
	require.NoError(t, err)
	assert.Len(t, s.Clusters, 2)
}

func TestCompactTailTruncates(t *testing.T) {
	// 30 bytes of input, cap at 10 -> keep the tail, flag truncated.
	input := strings.Repeat("A", 15) + "\n" + strings.Repeat("B", 14)
	s, err := Compact(strings.NewReader(input), Options{MaxBytes: 10})
	require.NoError(t, err)
	assert.True(t, s.Truncated)
	assert.Equal(t, 30, s.Bytes) // full trace size is reported
	// The partial head line is dropped; only the tail's B-run remains.
	require.Len(t, s.Clusters, 1)
	assert.Contains(t, s.Clusters[0].Sample, "B")
	assert.NotContains(t, s.Clusters[0].Sample, "A")
}

func TestCompactEmptyInput(t *testing.T) {
	s, err := Compact(strings.NewReader("   \n\n  \n"), Options{})
	require.NoError(t, err)
	assert.Equal(t, 0, s.TotalLines)
	assert.Empty(t, s.Clusters)
}

func TestPreprocess(t *testing.T) {
	cases := map[string]string{
		"\x1b[32mhello\x1b[0m":                 "hello",
		"progress 10%\rprogress 100%":          "progress 100%",
		"section_start:1699999999:step_script": "",
		"section_end:1699999999:step_script":   "",
		"  trailing space  ":                   "trailing space",
		"plain line":                           "plain line",
	}
	for in, want := range cases {
		assert.Equal(t, want, preprocess(in), "preprocess(%q)", in)
	}
}
