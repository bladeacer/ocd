package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hexops/gotextdiff"
	"github.com/hexops/gotextdiff/myers"
	"github.com/hexops/gotextdiff/span"

	"github.com/bladeacer/ocd/internal/models"
)

// maxMyersEdits bounds the edit distance that Myers may handle. Myers stores
// one snapshot per edit, so memory grows with the distance. A version pair
// with one minified and one formatted stylesheet can need more than 20,000
// edits and allocate several gigabytes. Past this limit a cheap line diff
// keeps the run bounded.
const maxMyersEdits = 1000

func DiffCSS(versionA, versionB string) *models.DiffResult {
	pathA := filepath.Join(CSSDir, versionA, "app.css")
	pathB := filepath.Join(CSSDir, versionB, "app.css")

	contentA, err := os.ReadFile(pathA)
	if err != nil {
		return &models.DiffResult{
			VersionA: versionA,
			VersionB: versionB,
			Error:    fmt.Errorf("read %s app.css: %w", versionA, err),
		}
	}

	contentB, err := os.ReadFile(pathB)
	if err != nil {
		return &models.DiffResult{
			VersionA: versionA,
			VersionB: versionB,
			Error:    fmt.Errorf("read %s app.css: %w", versionB, err),
		}
	}

	var diff string
	linesA := splitDiffLines(string(contentA))
	linesB := splitDiffLines(string(contentB))
	if myersTooLarge(linesA, linesB) {
		diff = simpleUnifiedDiff(linesA, linesB, versionA, versionB)
	} else {
		edits := myers.ComputeEdits(
			span.URIFromPath(pathA),
			string(contentA),
			string(contentB),
		)
		diff = fmt.Sprint(gotextdiff.ToUnified(
			fmt.Sprintf("v%s", versionA),
			fmt.Sprintf("v%s", versionB),
			string(contentA),
			edits,
		))
	}

	hasDiff := false
	for _, line := range strings.Split(diff, "\n") {
		if strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") {
			hasDiff = true
			break
		}
	}

	return &models.DiffResult{
		VersionA: versionA,
		VersionB: versionB,
		Diff:     diff,
		HasDiff:  hasDiff,
	}
}

// splitDiffLines splits text into lines and keeps the line endings. It uses
// the same rule as the diff library, so both diff paths see the same lines.
func splitDiffLines(text string) []string {
	lines := strings.SplitAfter(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// myersTooLarge reports whether the line sets differ too much for Myers.
// The count of shared lines gives a lower bound on the edit distance.
func myersTooLarge(a, b []string) bool {
	if len(a)+len(b) < 2*maxMyersEdits {
		return false
	}
	remaining := make(map[string]int, len(b))
	for _, line := range b {
		remaining[line]++
	}
	shared := 0
	for _, line := range a {
		if remaining[line] > 0 {
			shared++
			remaining[line]--
		}
	}
	return len(a)+len(b)-2*shared > maxMyersEdits
}

// simpleUnifiedDiff builds a unified diff in one pass. It matches equal lines
// and uses a lookahead count for lines that move. The result is not the
// shortest diff, but it stays small when the two files have little in common.
func simpleUnifiedDiff(a, b []string, versionA, versionB string) string {
	remaining := make(map[string]int, len(b))
	for _, line := range b {
		remaining[line]++
	}

	var out strings.Builder
	fmt.Fprintf(&out, "--- v%s\n+++ v%s\n@@ -1,%d +1,%d @@\n", versionA, versionB, len(a), len(b))
	writeDiffLine := func(prefix, line string) {
		out.WriteString(prefix)
		out.WriteString(line)
		if !strings.HasSuffix(line, "\n") {
			out.WriteByte('\n')
		}
	}

	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			writeDiffLine(" ", a[i])
			remaining[a[i]]--
			i++
			j++
		case remaining[a[i]] > 0:
			writeDiffLine("+", b[j])
			remaining[b[j]]--
			j++
		default:
			writeDiffLine("-", a[i])
			i++
		}
	}
	for ; i < len(a); i++ {
		writeDiffLine("-", a[i])
	}
	for ; j < len(b); j++ {
		writeDiffLine("+", b[j])
	}
	return out.String()
}
