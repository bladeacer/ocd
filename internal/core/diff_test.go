package core

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiffCSS(t *testing.T) {
	dir := t.TempDir()
	oldDir := filepath.Join(dir, "1.0.0")
	newDir := filepath.Join(dir, "1.0.1")
	if err := os.MkdirAll(oldDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.MkdirAll(newDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "app.css"), []byte("body {\n  color: red;\n}\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "app.css"), []byte("body {\n  color: blue;\n}\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	origDir := CSSDir
	CSSDir = dir
	defer func() { CSSDir = origDir }()

	result := DiffCSS("1.0.0", "1.0.1")
	if result.Error != nil {
		t.Fatalf("DiffCSS error: %v", result.Error)
	}
	if !result.HasDiff {
		t.Error("expected HasDiff=true")
	}
	if result.Diff == "" {
		t.Error("expected non-empty diff")
	}
}

func TestDiffCSSNoDiff(t *testing.T) {
	dir := t.TempDir()
	verDir := filepath.Join(dir, "1.0.0")
	if err := os.MkdirAll(verDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(verDir, "app.css"), []byte("body { color: red; }\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	origDir := CSSDir
	CSSDir = dir
	defer func() { CSSDir = origDir }()

	result := DiffCSS("1.0.0", "1.0.0")
	if result.Error != nil {
		t.Fatalf("DiffCSS error: %v", result.Error)
	}
	if result.HasDiff {
		t.Error("expected HasDiff=false for same version")
	}
}

func TestDiffCSSMissingFile(t *testing.T) {
	dir := t.TempDir()
	origDir := CSSDir
	CSSDir = dir
	defer func() { CSSDir = origDir }()

	result := DiffCSS("nonexistent", "1.0.0")
	if result.Error == nil {
		t.Fatal("expected error for missing file")
	}
}

func TestDiffCSSVersionFields(t *testing.T) {
	dir := t.TempDir()
	aDir := filepath.Join(dir, "v1")
	bDir := filepath.Join(dir, "v2")
	if err := os.MkdirAll(aDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.MkdirAll(bDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(aDir, "app.css"), []byte("a"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bDir, "app.css"), []byte("b"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	origDir := CSSDir
	CSSDir = dir
	defer func() { CSSDir = origDir }()

	result := DiffCSS("v1", "v2")
	if result.Error != nil {
		t.Fatalf("DiffCSS error: %v", result.Error)
	}
	if result.VersionA != "v1" {
		t.Errorf("expected VersionA=v1, got %s", result.VersionA)
	}
	if result.VersionB != "v2" {
		t.Errorf("expected VersionB=v2, got %s", result.VersionB)
	}
}

func TestDiffCSSWithDiffContent(t *testing.T) {
	dir := t.TempDir()
	aDir := filepath.Join(dir, "a")
	bDir := filepath.Join(dir, "b")
	if err := os.MkdirAll(aDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.MkdirAll(bDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(aDir, "app.css"), []byte(".a { color: x; }\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(bDir, "app.css"), []byte(".a { color: y; }\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	origDir := CSSDir
	CSSDir = dir
	defer func() { CSSDir = origDir }()

	result := DiffCSS("a", "b")
	if result.Error != nil {
		t.Fatalf("DiffCSS error: %v", result.Error)
	}
	if !result.HasDiff {
		t.Error("expected HasDiff=true")
	}
	if !strings.Contains(result.Diff, "color: x") {
		t.Error("expected old value in diff")
	}
	if !strings.Contains(result.Diff, "color: y") {
		t.Error("expected new value in diff")
	}
}

func TestDiffCSSLargeEditDistance(t *testing.T) {
	dir := t.TempDir()
	oldDir := filepath.Join(dir, "a")
	newDir := filepath.Join(dir, "b")
	if err := os.MkdirAll(oldDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.MkdirAll(newDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	var formatted strings.Builder
	for i := 0; i < 2500; i++ {
		fmt.Fprintf(&formatted, ".x%d { color: red; }\n", i)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "app.css"), []byte(formatted.String()), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if err := os.WriteFile(filepath.Join(newDir, "app.css"), []byte(".x0{color:blue}"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	origDir := CSSDir
	CSSDir = dir
	defer func() { CSSDir = origDir }()

	result := DiffCSS("a", "b")
	if result.Error != nil {
		t.Fatalf("DiffCSS error: %v", result.Error)
	}
	if !result.HasDiff {
		t.Error("expected HasDiff=true")
	}
	if !strings.Contains(result.Diff, "@@ -1,") {
		t.Error("expected a unified hunk header")
	}
	if !strings.Contains(result.Diff, "color: red") || !strings.Contains(result.Diff, "color:blue") {
		t.Error("expected both versions of the colour in the diff")
	}
}

func TestMyersTooLarge(t *testing.T) {
	var lines []string
	for i := 0; i < 2500; i++ {
		lines = append(lines, fmt.Sprintf(".x%d { color: red; }\n", i))
	}
	if myersTooLarge(lines, lines) {
		t.Error("identical line sets must use Myers")
	}
	if !myersTooLarge(lines, []string{".x0{color:blue}"}) {
		t.Error("a minified counterpart must use the cheap diff")
	}
	if myersTooLarge([]string{"a\n"}, []string{"b\n"}) {
		t.Error("small line sets must use Myers")
	}
}

func TestDiffCSSIdentical(t *testing.T) {
	dir := t.TempDir()
	verDir := filepath.Join(dir, "v")
	if err := os.MkdirAll(verDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(verDir, "app.css"), []byte("same"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	origDir := CSSDir
	CSSDir = dir
	defer func() { CSSDir = origDir }()

	result := DiffCSS("v", "v")
	if result.Error != nil {
		t.Fatalf("DiffCSS error: %v", result.Error)
	}
	if result.HasDiff {
		t.Error("expected HasDiff=false for identical files")
	}
}

// writeDiffPair writes two stylesheets into a temp cache and returns the two
// version labels, so a test can drive DiffCSS through one cache.
func writeDiffPair(t *testing.T, a, b string) (string, string) {
	t.Helper()
	dir := t.TempDir()
	for label, content := range map[string]string{"aaa": a, "bbb": b} {
		verDir := filepath.Join(dir, label)
		if err := os.MkdirAll(verDir, 0755); err != nil {
			t.Fatalf("MkdirAll: %v", err)
		}
		if err := os.WriteFile(filepath.Join(verDir, "app.css"), []byte(content), 0644); err != nil {
			t.Fatalf("WriteFile: %v", err)
		}
	}
	origDir := CSSDir
	CSSDir = dir
	t.Cleanup(func() { CSSDir = origDir })
	return "aaa", "bbb"
}

func TestDiffCSSSimpleDiffBranches(t *testing.T) {
	// Build a pair that is large enough for myersTooLarge to skip Myers,
	// while exercising every branch of simpleUnifiedDiff in one run:
	// equal lines, a line moved into B, a line deleted from A, lines
	// trailing in A alone, and lines trailing in B alone.
	var aLines, bLines strings.Builder
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&aLines, ".shared%d { color: red; }\n", i)
	}
	for i := 0; i < 1000; i++ {
		fmt.Fprintf(&bLines, ".shared%d { color: red; }\n", i)
	}
	// A line moved: present in A at the start and in B at the end. In the
	// one-pass matcher this surfaces as an inserted line in B.
	aLines.WriteString(".moved { color: teal; }\n")
	bLines.WriteString(".moved { color: teal; }\n")
	// Lines deleted from A.
	aLines.WriteString(".gone-a { color: navy; }\n.gone-b { color: maroon; }\n")
	// Lines added in B.
	bLines.WriteString(".new-a { color: olive; }\n.new-b { color: plum; }\n")
	// One shared line after the edits, so the lookahead matcher re-syncs.
	aLines.WriteString(".tail { color: silver; }\n")
	bLines.WriteString(".tail { color: silver; }\n")
	// Lines trailing in A alone after the last shared line.
	aLines.WriteString(".trail-a { color: gold; }\n.trail-b { color: pink; }\n")
	// Lines trailing in B alone after the last shared line.
	bLines.WriteString(".lead-a { color: jade; }\n.lead-b { color: rust; }\n")

	// Shared lines keep the edit distance low, so pad both sides with
	// pairwise identical lines until len(a)+len(b) crosses the Myers
	// budget, then make B disjoint from A to push the distance over it.
	pad := 0
	for {
		pad++
		var padA, padB strings.Builder
		for i := 0; i < pad; i++ {
			fmt.Fprintf(&padA, ".pad-a%d { color: red; }\n", i)
			fmt.Fprintf(&padB, ".pad-b%d { color: blue; }\n", i)
		}
		if myersTooLarge(
			splitDiffLines(aLines.String()+padA.String()),
			splitDiffLines(bLines.String()+padB.String()),
		) {
			aLines.WriteString(padA.String())
			bLines.WriteString(padB.String())
			break
		}
	}

	va, vb := writeDiffPair(t, aLines.String(), bLines.String())
	result := DiffCSS(va, vb)
	if result.Error != nil {
		t.Fatalf("DiffCSS error: %v", result.Error)
	}
	if !result.HasDiff {
		t.Error("expected HasDiff=true")
	}
	if !strings.Contains(result.Diff, "@@ -1,") {
		t.Error("expected the simple diff hunk header")
	}
	for _, want := range []string{"-.gone-a { color: navy; }", "+.new-a { color: olive; }", "-.trail-a", "+.lead-a"} {
		if !strings.Contains(result.Diff, want) {
			t.Errorf("diff missing %q", want)
		}
	}
}

func TestSimpleUnifiedDiffUnit(t *testing.T) {
	a := []string{
		".same { color: red; }\n",
		".equal { color: blue; }\n",
		".only-a { color: gold; }\n",
	}
	b := []string{
		".same { color: red; }\n",
		".equal { color: blue; }\n",
		".only-b { color: jade; }\n",
	}
	out := simpleUnifiedDiff(a, b, "1", "2")
	if !strings.Contains(out, "--- v1\n+++ v2\n") {
		t.Errorf("missing version header: %s", out)
	}
	if !strings.Contains(out, "-.only-a { color: gold; }") {
		t.Errorf("missing deletion of the A-only line: %s", out)
	}
	if !strings.Contains(out, "+.only-b { color: jade; }") {
		t.Errorf("missing insertion of the B-only line: %s", out)
	}
	if !strings.Contains(out, " .equal { color: blue; }") {
		t.Errorf("missing shared equal line: %s", out)
	}

	// A line moved from the end of A to the start of B is reported as an
	// insertion in B, driven by the remaining-count lookahead.
	out = simpleUnifiedDiff(
		[]string{".x\n", ".moved\n"},
		[]string{".moved\n", ".x\n"},
		"1", "2",
	)
	if !strings.Contains(out, "+.moved") {
		t.Errorf("a moved line should be reported as an insertion: %s", out)
	}

	// Lines that share no text at all all land in the trailing loops.
	out = simpleUnifiedDiff([]string{"a\n"}, []string{"b\n"}, "1", "2")
	if !strings.Contains(out, "-a\n") || !strings.Contains(out, "+b\n") {
		t.Errorf("expected both trailing branches: %s", out)
	}
}

func TestDiffCSSMissingSecondVersion(t *testing.T) {
	// Only version A is cached, so the read of version B fails and the
	// error branch returns a DiffResult with that error.
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "1.0.0"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "1.0.0", "app.css"), []byte("body{}"), 0644); err != nil {
		t.Fatal(err)
	}

	origDir := CSSDir
	CSSDir = dir
	defer func() { CSSDir = origDir }()

	result := DiffCSS("1.0.0", "1.0.1")
	if result.Error == nil {
		t.Fatal("expected an error for the missing second version")
	}
	if result.VersionA != "1.0.0" || result.VersionB != "1.0.1" {
		t.Errorf("versions = %s, %s", result.VersionA, result.VersionB)
	}
}
