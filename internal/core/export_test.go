package core

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportFile(t *testing.T) {
	dir := t.TempDir()

	// Test TOML export.
	path, err := ExportFile(func() ([]byte, error) { return []byte("key = \"value\"\n"), nil }, dir, "test", "toml")
	if err != nil {
		t.Fatalf("ExportFile: %v", err)
	}
	if !strings.HasSuffix(path, ".toml") {
		t.Errorf("expected .toml extension, got %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "key") {
		t.Errorf("expected file to contain key, got %s", string(data))
	}

	// Test JSON export.
	path, err = ExportFile(func() ([]byte, error) { return []byte("{}"), nil }, dir, "test", "json")
	if err != nil {
		t.Fatalf("ExportFile: %v", err)
	}
	if !strings.HasSuffix(path, ".json") {
		t.Errorf("expected .json extension, got %s", path)
	}

	// Test YAML export.
	path, err = ExportFile(func() ([]byte, error) { return []byte("key: value\n"), nil }, dir, "test", "yaml")
	if err != nil {
		t.Fatalf("ExportFile: %v", err)
	}
	if !strings.HasSuffix(path, ".yaml") {
		t.Errorf("expected .yaml extension, got %s", path)
	}

	// Test directory creation.
	nestedDir := filepath.Join(dir, "nested", "deep")
	path, err = ExportFile(func() ([]byte, error) { return []byte("x"), nil }, nestedDir, "file", "toml")
	if err != nil {
		t.Fatalf("ExportFile with nested dir: %v", err)
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		t.Error("expected file to exist in nested dir")
	}

	// Test empty format (no extension).
	path, err = ExportFile(func() ([]byte, error) { return []byte("x"), nil }, dir, "file", "")
	if err != nil {
		t.Fatalf("ExportFile with empty format: %v", err)
	}
	if strings.Contains(path, ".") {
		t.Errorf("expected no extension with empty format, got %s", path)
	}
}

func TestExportFileMarshalError(t *testing.T) {
	_, err := ExportFile(func() ([]byte, error) { return nil, os.ErrInvalid }, "", "test", "toml")
	if err == nil {
		t.Error("expected error from marshal function")
	}
	if !errors.Is(err, os.ErrInvalid) {
		t.Errorf("expected the marshal error to be wrapped, got %v", err)
	}
}

func TestExportFileWriteError(t *testing.T) {
	// The MkdirAll branch: a path component that already exists as a file.
	dir := t.TempDir()
	filePath := filepath.Join(dir, "blocker")
	if err := os.WriteFile(filePath, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := ExportFile(func() ([]byte, error) { return []byte("x"), nil }, filepath.Join(filePath, "out"), "test", "toml"); err == nil {
		t.Error("expected an error when the output dir cannot be created")
	}

	// The WriteFile branch: the target file name is a directory.
	if err := os.Mkdir(filepath.Join(dir, "blocker.toml"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := ExportFile(func() ([]byte, error) { return []byte("x"), nil }, dir, "blocker", "toml"); err == nil {
		t.Error("expected an error when the target path is a directory")
	}
}

func TestExportFileWhitespaceFormat(t *testing.T) {
	dir := t.TempDir()
	path, err := ExportFile(func() ([]byte, error) { return []byte("x"), nil }, dir, "file", "  ")
	if err != nil {
		t.Fatalf("ExportFile: %v", err)
	}
	if strings.Contains(path, ".") {
		t.Errorf("a whitespace-only format must not add an extension, got %s", path)
	}
}

// TestExportFileExpandDirBranches drives the empty-dir branch: dir falls
// back to the working directory and the file lands there.
func TestExportFileExpandDirBranches(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(wd) })

	path, err := ExportFile(func() ([]byte, error) { return []byte("x"), nil }, "", "relative", "json")
	if err != nil {
		t.Fatalf("ExportFile: %v", err)
	}
	wd, err = os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(wd, "relative.json") {
		t.Errorf("expected the file in the working directory, got %s", path)
	}
}

func TestExpandDir(t *testing.T) {
	home, _ := os.UserHomeDir()

	// Test ~/ expansion.
	result := expandDir("~/testdir")
	expected := filepath.Join(home, "testdir")
	if result != expected {
		t.Errorf("expandDir(\"~/testdir\") = %q, want %q", result, expected)
	}

	// Test env var expansion.
	_ = os.Setenv("OCD_TEST_DIR", "/tmp/ocd-test")
	defer func() { _ = os.Unsetenv("OCD_TEST_DIR") }()
	result = expandDir("$OCD_TEST_DIR")
	if result != "/tmp/ocd-test" {
		t.Errorf("expandDir with env var = %q, want /tmp/ocd-test", result)
	}

	// Test no expansion needed.
	result = expandDir("/absolute/path")
	if result != "/absolute/path" {
		t.Errorf("expandDir(\"/absolute/path\") = %q, want /absolute/path", result)
	}
}

func TestFormatToExtension(t *testing.T) {
	tests := []struct {
		format string
		want   string
	}{
		{"toml", ".toml"},
		{"json", ".json"},
		{"yaml", ".yaml"},
		{"yml", ".yaml"},
		{"", ""},
		{"unknown", ""},
		{" TOML ", ".toml"},
		{"JSON", ".json"},
	}
	for _, tt := range tests {
		got := formatToExtension(tt.format)
		if got != tt.want {
			t.Errorf("formatToExtension(%q) = %q, want %q", tt.format, got, tt.want)
		}
	}
}

func TestExportFileWorkingDirectoryError(t *testing.T) {
	// The injectable working-directory seam forces the error branch taken
	// when no output directory is configured and os.Getwd fails.
	orig := getwdFn
	getwdFn = func() (string, error) { return "", os.ErrPermission }
	defer func() { getwdFn = orig }()

	_, err := ExportFile(func() ([]byte, error) { return nil, nil }, "", "x", "toml")
	if err == nil {
		t.Fatal("expected a working directory error")
	}
	if !strings.Contains(err.Error(), "working directory") {
		t.Errorf("unexpected error: %s", err)
	}
}
