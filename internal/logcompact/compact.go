// Package logcompact turns a raw CI job trace into a small set of
// frequency-ranked log-line templates using drain3 log-template mining.
//
// It exists to make huge job logs (tens of thousands of near-identical lines)
// legible: instead of a raw dump, callers get a handful of templates such as
// "Downloading <*>" together with how many lines matched each one.
//
// All drain3 usage is contained here so the rest of the codebase depends only
// on the small Summary/Cluster types, and the miner can be swapped later.
package logcompact

import (
	"bytes"
	"io"
	"sort"
	"strings"

	"github.com/axiomhq/drain3"
)

// Cluster is one mined log-line template and how often it occurred.
type Cluster struct {
	Template string `json:"template"` // rendered with <*> wildcards
	Count    int    `json:"count"`    // number of lines that matched
	Sample   string `json:"sample"`   // first cleaned line matching the template
}

// Summary is the compacted view of a job trace.
type Summary struct {
	TotalLines int       `json:"total_lines"` // non-empty lines mined
	Bytes      int       `json:"bytes"`       // trace bytes scanned
	Truncated  bool      `json:"truncated"`   // input hit the scan cap
	Clusters   []Cluster `json:"clusters"`    // ranked by Count, descending
}

// Options tunes compaction.
type Options struct {
	// MaxBytes caps how many bytes of the trace are scanned. When the trace
	// is larger, the tail is kept (the end of a log is the most useful part)
	// and Summary.Truncated is set. A value <= 0 means no limit.
	MaxBytes int64
	// MaxClusters caps the number of returned clusters (the most frequent are
	// kept). A value <= 0 means no cap.
	MaxClusters int
}

// drain3 defaults reject lines/token-counts sized for ordinary log messages;
// CI traces routinely exceed them (long "docker pull" digests, flattened JSON,
// wide test output), so we widen both to avoid silently dropping lines.
const (
	maxLineBytes  = 1 << 20 // 1 MiB per line
	maxLineTokens = 1024
)

// Compact reads a job trace from r and mines it into ranked templates.
func Compact(r io.Reader, opts Options) (*Summary, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}

	// Bytes reports the full trace size; when it exceeds the cap only the tail
	// is mined (the end of a log is the most useful part), matching the raw
	// get_job_log tool's tail-truncation behaviour.
	out := &Summary{Bytes: len(data)}
	if opts.MaxBytes > 0 && int64(len(data)) > opts.MaxBytes {
		data = data[int64(len(data))-opts.MaxBytes:]
		out.Truncated = true
		// The cut almost certainly lands mid-line; drop the partial leading
		// fragment up to the first newline (only when there is one).
		if i := bytes.IndexByte(data, '\n'); i >= 0 {
			data = data[i+1:]
		}
	}

	lines := strings.Split(string(data), "\n")
	cleaned := make([]string, 0, len(lines))
	for _, raw := range lines {
		if c := preprocess(raw); c != "" {
			cleaned = append(cleaned, c)
		}
	}
	out.TotalLines = len(cleaned)
	if len(cleaned) == 0 {
		out.Clusters = []Cluster{}
		return out, nil
	}

	cfg := drain3.DefaultConfig()
	cfg.MaxBytes = maxLineBytes
	cfg.MaxTokens = maxLineTokens
	m, err := drain3.TrainWithConfig(cleaned, cfg)
	if err != nil {
		return nil, err
	}

	// First cleaned line matching each template ID, for a concrete sample.
	sampleByID := make(map[int]string)
	for _, line := range cleaned {
		if id, ok := m.MatchID(line); ok {
			if _, seen := sampleByID[id]; !seen {
				sampleByID[id] = line
			}
		}
	}

	tmpls := m.Templates()
	clusters := make([]Cluster, 0, len(tmpls))
	for _, t := range tmpls {
		clusters = append(clusters, Cluster{
			Template: render(t, cfg.ParamString),
			Count:    t.Count,
			Sample:   sampleByID[t.ID],
		})
	}
	// Templates() is already sorted by Count desc; re-sort defensively so the
	// contract holds regardless of upstream changes.
	sort.SliceStable(clusters, func(i, j int) bool { return clusters[i].Count > clusters[j].Count })
	if opts.MaxClusters > 0 && len(clusters) > opts.MaxClusters {
		clusters = clusters[:opts.MaxClusters]
	}
	out.Clusters = clusters
	return out, nil
}

// render expands a dense drain3 template into its full token sequence,
// inserting paramStr at each wildcard position.
func render(t drain3.Template, paramStr string) string {
	out := make([]string, t.TokenCount)
	dense := 0
	for i := 0; i < t.TokenCount; i++ {
		if t.Params != nil && t.Params.Test(uint(i)) {
			out[i] = paramStr
		} else {
			out[i] = t.Tokens[dense]
			dense++
		}
	}
	return strings.Join(out, " ")
}
