package logcompact

import (
	"regexp"
	"strings"
)

// ansiRE matches ANSI/VT100 escape sequences (CSI ... final byte, plus lone
// escapes). GitLab job traces are full of colour codes and "\x1b[0K" line
// clears that would otherwise fragment templates.
var ansiRE = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// sectionRE matches GitLab collapsible-section markers, e.g.
// "section_start:1699999999:step_script" / "section_end:1699999999:step_script".
// The embedded epoch would make every marker a unique line, so we drop them.
var sectionRE = regexp.MustCompile(`^section_(start|end):\d+:\S*`)

// preprocess cleans a single raw trace line before template mining:
//   - collapse "\r"-overwritten progress output to its final visible segment,
//   - strip ANSI escape sequences,
//   - drop GitLab section markers,
//   - trim surrounding whitespace.
//
// It returns the cleaned line, which may be empty (caller skips empties).
func preprocess(line string) string {
	// Progress bars redraw a line by emitting "\r"; the last carriage-return
	// segment is what a human ultimately sees.
	if i := strings.LastIndexByte(line, '\r'); i >= 0 {
		line = line[i+1:]
	}
	line = ansiRE.ReplaceAllString(line, "")
	line = strings.TrimSpace(line)
	if sectionRE.MatchString(line) {
		return ""
	}
	return line
}
