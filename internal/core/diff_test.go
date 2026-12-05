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
