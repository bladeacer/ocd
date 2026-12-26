package cmd

import (
	"compress/gzip"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bladeacer/ocd/internal/cache"
	"github.com/bladeacer/ocd/internal/config"
	"github.com/bladeacer/ocd/internal/core"
	"github.com/bladeacer/ocd/internal/models"
)

// The tests in this file drive the error and fallback branches that a healthy
// filesystem cannot produce in the middle of a command run. Each helper
// installs one fault and restores it through t.Cleanup.

// withNoHome empties HOME and XDG_CONFIG_HOME, so config.Resolve cannot
// locate a home directory and fails.
func withNoHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
}

// withNotFoundServer points the ASAR download at a local server that answers
// 404, so every download fails fast without a real network call.
func withNotFoundServer(t *testing.T) {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(ts.Close)
	core.AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
}

// buildASARGz packs css into a minimal ASAR bundle and gzips it, the shape
// the download seam is expected to serve.
func buildASARGz(t *testing.T, css string) []byte {
	t.Helper()
	header := map[string]any{
		"files": map[string]any{
			"app.css": map[string]any{"offset": "0", "size": len(css)},
		},
	}
	headerJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var asar []byte
	asar = append(asar, make([]byte, 12)...)
	size := len(headerJSON)
	asar = append(asar, byte(size), byte(size>>8), byte(size>>16), byte(size>>24))
	asar = append(asar, headerJSON...)
	asar = append(asar, css...)

	var buf strings.Builder
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(asar); err != nil {
		t.Fatalf("gzip.Write: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip.Close: %v", err)
	}
	return []byte(buf.String())
}

// withASARServer points the ASAR download at a local server that serves a
// bundle holding one app.css file.
func withASARServer(t *testing.T, css string) {
	t.Helper()
	data := buildASARGz(t, css)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(data)
	}))
	t.Cleanup(ts.Close)
	core.AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
}

// withGetwdError makes the working-directory lookup fail, so a command takes
// the "." fallback when it picks an export directory.
func withGetwdError(t *testing.T) {
	t.Helper()
	orig := getwdFn
	getwdFn = func() (string, error) { return "", errors.New("no working directory") }
	t.Cleanup(func() { getwdFn = orig })
}

// withListError makes the cache listing fail on every call.
func withListError(t *testing.T) {
	t.Helper()
	orig := listVersions
	listVersions = func() ([]string, error) { return nil, errors.New("list failed") }
	t.Cleanup(func() { listVersions = orig })
}

// withCacheDirFile points the metadata cache at a regular file, so cache.New
// cannot create its directory.
func withCacheDirFile(t *testing.T) {
	t.Helper()
	orig := cache.CacheDir
	p := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(p, []byte("x"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	cache.CacheDir = p
	t.Cleanup(func() { cache.CacheDir = orig })
}

// seedCSSDir caches a version whose app.css is a directory, so a stat
// succeeds but reading the bytes fails.
func seedCSSDir(t *testing.T, version string) {
	t.Helper()
	if err := os.MkdirAll(core.CSSPath(version), 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
}

func themeFile(t *testing.T, dir string) string {
	t.Helper()
	return writeFile(t, dir, "theme.css", ":root{--accent: red;}")
}

// Config resolution failures

func TestCheckConfigResolveError(t *testing.T) {
	isolate(t)
	withNoHome(t)

	if _, err := execute(t, NewCheckCmd, "1.0.0", "theme.css"); err == nil {
		t.Error("expected a config error")
	} else if !strings.Contains(err.Error(), "home directory") {
		t.Errorf("expected a home directory error, got %v", err)
	}
}

func TestStatConfigResolveError(t *testing.T) {
	isolate(t)
	withNoHome(t)

	if _, err := execute(t, NewStatCmd, "1.0.0"); err == nil {
		t.Error("expected a config error")
	}
}

func TestDiffConfigResolveError(t *testing.T) {
	isolate(t)
	withNoHome(t)

	if _, err := execute(t, NewDiffCmd, "1.0.0", "2.0.0"); err == nil {
		t.Error("expected a config error")
	}
}

func TestInteractConfigResolveError(t *testing.T) {
	isolate(t)
	withNoHome(t)

	if _, err := execute(t, NewInteractCmd); err == nil {
		t.Error("expected a config error")
	}
}

// check command branches

func TestCheckExtractError(t *testing.T) {
	dir := isolate(t)
	themeFile(t, dir)
	withNotFoundServer(t)

	if _, err := execute(t, NewCheckCmd, "1.0.0", "theme.css"); err == nil {
		t.Error("expected an extract error")
	} else if !strings.Contains(err.Error(), "extract v1.0.0") {
		t.Errorf("expected an extract error, got %v", err)
	}
}

func TestCheckReadAppCSSError(t *testing.T) {
	dir := isolate(t)
	themeFile(t, dir)
	seedCSSDir(t, "1.0.0")

	if _, err := execute(t, NewCheckCmd, "1.0.0", "theme.css"); err == nil {
		t.Error("expected a read error")
	} else if !strings.Contains(err.Error(), "read app.css for 1.0.0") {
		t.Errorf("expected a read error, got %v", err)
	}
}

func TestCheckCompatSweepFindsNoVersions(t *testing.T) {
	dir := isolate(t)
	themeFile(t, dir)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	seedMetadata(t, nil)
	// The sweep cannot list the cache, so it finds no versions to search.
	withListError(t)

	_, err := execute(t, NewCheckCmd, "1.0.0", "theme.css",
		"--compat-mode", "relaxed", "--compat-sweep")
	if err == nil {
		t.Error("expected a no-cached-versions error")
	} else if !strings.Contains(err.Error(), "no cached versions available") {
		t.Errorf("expected a no-cached-versions error, got %v", err)
	}
}

func TestCheckGetwdFallback(t *testing.T) {
	dir := isolate(t)
	themeFile(t, dir)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	withGetwdError(t)

	out, err := execute(t, NewCheckCmd, "1.0.0", "theme.css")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "Exported:") {
		t.Errorf("expected an export line, got %q", out)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "ocd-check-1.0.0.toml")); statErr != nil {
		t.Errorf("expected a toml export in the working directory: %v", statErr)
	}
}

func TestCheckSelectorExportError(t *testing.T) {
	dir := isolate(t)
	themeFile(t, dir)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	if err := os.Mkdir(filepath.Join(dir, "ocd-check-1.0.0-selectors.toml"), 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if _, err := execute(t, NewCheckCmd, "1.0.0", "theme.css"); err == nil {
		t.Error("expected a selector export error")
	} else if !strings.Contains(err.Error(), "export selector check") {
		t.Errorf("expected a selector export error, got %v", err)
	}
}

// sweepAllVersions branches

func TestSweepAllVersionsCacheInitError(t *testing.T) {
	isolate(t)
	withCacheDirFile(t)

	if got := sweepAllVersions(&config.Config{}, 14, 0, false); got != nil {
		t.Errorf("expected no versions after a cache failure, got %v", got)
	}
}

func TestSweepAllVersionsListError(t *testing.T) {
	isolate(t)
	seedMetadata(t, []models.RSSVersion{
		{Version: "1.0.0", Type: models.Desktop, Date: "2023-01-01"},
	})
	seedCSS(t, "1.0.0", "body{}")
	withListError(t)

	if got := sweepAllVersions(&config.Config{}, 0, 0, false); got != nil {
		t.Errorf("expected no versions after a listing failure, got %v", got)
	}
}

// stat command branches

func TestStatExtractError(t *testing.T) {
	isolate(t)
	withNotFoundServer(t)

	if _, err := execute(t, NewStatCmd, "1.0.0"); err == nil {
		t.Error("expected an extract error")
	} else if !strings.Contains(err.Error(), "extract 1.0.0") {
		t.Errorf("expected an extract error, got %v", err)
	}
}

func TestStatReadAppCSSError(t *testing.T) {
	isolate(t)
	seedCSSDir(t, "1.0.0")

	if _, err := execute(t, NewStatCmd, "1.0.0"); err == nil {
		t.Error("expected a read error")
	} else if !strings.Contains(err.Error(), "read app.css for 1.0.0") {
		t.Errorf("expected a read error, got %v", err)
	}
}

func TestStatConfigDefaultDir(t *testing.T) {
	dir := isolate(t)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	writeFile(t, dir, ".ocd.toml", "stat_dir = \".\"\n")

	out, err := execute(t, NewStatCmd, "1.0.0")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "Exported:") {
		t.Errorf("expected an export line, got %q", out)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "ocd-stat-1.0.0.toml")); statErr != nil {
		t.Errorf("expected a toml export from stat_dir: %v", statErr)
	}
}

func TestStatGetwdFallback(t *testing.T) {
	dir := isolate(t)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	withGetwdError(t)

	out, err := execute(t, NewStatCmd, "1.0.0")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "Exported:") {
		t.Errorf("expected an export line, got %q", out)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "ocd-stat-1.0.0.toml")); statErr != nil {
		t.Errorf("expected a toml export in the working directory: %v", statErr)
	}
}

func TestStatExportError(t *testing.T) {
	isolate(t)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	blocked := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(blocked, []byte("x"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if _, err := execute(t, NewStatCmd, "1.0.0", "--output", blocked); err == nil {
		t.Error("expected an export error")
	} else if !strings.Contains(err.Error(), "export stat") {
		t.Errorf("expected an export error, got %v", err)
	}
}

// diff command branches

func TestDiffConfigTldrDirDefault(t *testing.T) {
	dir := isolate(t)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	seedCSS(t, "2.0.0", ":root{--a:2}")
	writeFile(t, dir, ".ocd.toml", "tldr_dir = \".\"\n")

	out, err := execute(t, NewDiffCmd, "1.0.0", "2.0.0", "--tldr")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "Exported:") {
		t.Errorf("expected an export line, got %q", out)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "ocd-tldr-1.0.0-2.0.0.toml")); statErr != nil {
		t.Errorf("expected a toml export from tldr_dir: %v", statErr)
	}
}

// The default CSSDir is relative, so ensureCSS finds an already cached
// version through a path inside the working directory before it looks at
// the configured cache.
func TestDiffEnsureCSSUsesRelativeCache(t *testing.T) {
	dir := isolate(t)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	seedCSS(t, "2.0.0", ":root{--a:2}")
	rel := filepath.Join(dir, ".obsidian_cache", "css", "1.0.0", "app.css")
	if err := os.MkdirAll(filepath.Dir(rel), 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(rel, []byte(":root{--a:1}"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	out, err := execute(t, NewDiffCmd, "1.0.0", "2.0.0", "--tldr")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "Exported:") {
		t.Errorf("expected an export line, got %q", out)
	}
}

func TestDiffCacheInitError(t *testing.T) {
	isolate(t)
	withCacheDirFile(t)

	if _, err := execute(t, NewDiffCmd, "--pick"); err == nil {
		t.Error("expected a cache init error")
	} else if !strings.Contains(err.Error(), "cache init") {
		t.Errorf("expected a cache init error, got %v", err)
	}
}

func TestDiffExtractErrorFirstVersion(t *testing.T) {
	isolate(t)
	withNotFoundServer(t)

	if _, err := execute(t, NewDiffCmd, "1.0.0", "2.0.0"); err == nil {
		t.Error("expected an extract error")
	} else if !strings.Contains(err.Error(), "extract 1.0.0") {
		t.Errorf("expected an extract error, got %v", err)
	}
}

func TestDiffExtractErrorSecondVersion(t *testing.T) {
	isolate(t)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	withNotFoundServer(t)

	if _, err := execute(t, NewDiffCmd, "1.0.0", "2.0.0"); err == nil {
		t.Error("expected an extract error")
	} else if !strings.Contains(err.Error(), "extract 2.0.0") {
		t.Errorf("expected an extract error, got %v", err)
	}
}

func TestDiffReadError(t *testing.T) {
	isolate(t)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	seedCSSDir(t, "2.0.0")

	if _, err := execute(t, NewDiffCmd, "1.0.0", "2.0.0"); err == nil {
		t.Error("expected a diff error")
	} else if !strings.Contains(err.Error(), "diff:") {
		t.Errorf("expected a diff error, got %v", err)
	}
}

func TestDiffTldrGetwdFallback(t *testing.T) {
	dir := isolate(t)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	seedCSS(t, "2.0.0", ":root{--a:2}")
	withGetwdError(t)

	out, err := execute(t, NewDiffCmd, "1.0.0", "2.0.0", "--tldr")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "Exported:") {
		t.Errorf("expected an export line, got %q", out)
	}
	if _, statErr := os.Stat(filepath.Join(dir, "ocd-tldr-1.0.0-2.0.0.toml")); statErr != nil {
		t.Errorf("expected a toml export in the working directory: %v", statErr)
	}
}

func TestDiffTldrExportError(t *testing.T) {
	dir := isolate(t)
	seedCSS(t, "1.0.0", ":root{--a:1}")
	seedCSS(t, "2.0.0", ":root{--a:2}")
	withGetwdError(t)
	if err := os.Mkdir(filepath.Join(dir, "ocd-tldr-1.0.0-2.0.0.toml"), 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}

	if _, err := execute(t, NewDiffCmd, "1.0.0", "2.0.0", "--tldr"); err == nil {
		t.Error("expected an export error")
	} else if !strings.Contains(err.Error(), "export tldr") {
		t.Errorf("expected an export error, got %v", err)
	}
}

// extract command branches

func TestExtractForceDownloadSuccess(t *testing.T) {
	isolate(t)
	withASARServer(t, "body{}")

	out, err := execute(t, NewExtractCmd, "9.9.9")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(out, "Extracted app.css for v9.9.9") {
		t.Errorf("expected an extracted message, got %q", out)
	}
	if _, statErr := os.Stat(core.CSSPath("9.9.9")); statErr != nil {
		t.Errorf("expected a cached app.css: %v", statErr)
	}
}

func TestExtractForceDownloadError(t *testing.T) {
	isolate(t)
	withNotFoundServer(t)

	if _, err := execute(t, NewExtractCmd, "9.9.9"); err == nil {
		t.Error("expected an extract error")
	} else if !strings.Contains(err.Error(), "extract v9.9.9") {
		t.Errorf("expected an extract error, got %v", err)
	}
}

// interact command branches

func TestInteractCacheInitError(t *testing.T) {
	isolate(t)
	withCacheDirFile(t)

	if _, err := execute(t, NewInteractCmd); err == nil {
		t.Error("expected a cache init error")
	} else if !strings.Contains(err.Error(), "cache init") {
		t.Errorf("expected a cache init error, got %v", err)
	}
}
