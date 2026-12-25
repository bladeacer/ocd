package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bladeacer/ocd/internal/models"
)

// A bad config file in the working directory makes config.Resolve fail and
// exercises the cfgErr return in RunE.
func TestOriginCmdConfigResolveError(t *testing.T) {
	isolateCmd(t)
	if err := os.WriteFile(".ocd.toml", []byte("this is not = = toml"), 0644); err != nil {
		t.Fatal(err)
	}
	cmd := NewOriginCmd()
	cmd.SetArgs([]string{".messageBar"})
	if err := cmd.Execute(); err == nil {
		t.Fatal("expected a config error")
	}
}

// A deleted working directory makes config.Resolve fail before anything
// else runs, which covers the working-directory error return.
func TestOriginCmdGetwdError(t *testing.T) {
	origWd, _ := os.Getwd()
	tmp := t.TempDir()
	t.Cleanup(func() { _ = os.Chdir(origWd) })
	if err := os.Chdir(tmp); err != nil {
		t.Fatal(err)
	}
	_ = os.RemoveAll(tmp)
	cmd := NewOriginCmd()
	cmd.SetArgs([]string{".messageBar"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected the config resolution to fail without a working directory")
	}
	if !strings.Contains(err.Error(), "working directory") && !strings.Contains(err.Error(), "getwd") {
		t.Errorf("expected a working directory error, got %s", err)
	}
}

// With the --format flag value cleared, the format == "" fallback to toml
// runs in RunE. The empty-output export path with a readable working
// directory covers the export-dir default branch.
func TestOriginCmdFormatFallback(t *testing.T) {
	dir := isolateCmd(t)
	seedOriginMetadata(t, dir, []models.RSSVersion{
		{Version: "1.0.0", Type: models.Desktop, IsEarly: false},
	})
	verDir := filepath.Join(dir, "css", "1.0.0")
	if err := os.MkdirAll(verDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(verDir, "app.css"),
		[]byte(".messageBar { color: blue; }"), 0644); err != nil {
		t.Fatal(err)
	}

	cmd := NewOriginCmd()
	if err := cmd.Flags().Set("format", ""); err != nil {
		t.Fatal(err)
	}
	cmd.SetArgs([]string{".messageBar"})
	out := captureStdout(t, func() {
		if err := cmd.Execute(); err != nil {
			t.Errorf("Execute: %v", err)
		}
	})
	if !strings.Contains(out, "Exported:") {
		t.Errorf("expected an export, got %s", out)
	}
}
