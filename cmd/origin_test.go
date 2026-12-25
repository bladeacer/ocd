package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bladeacer/ocd/internal/cache"
	"github.com/bladeacer/ocd/internal/core"
	"github.com/bladeacer/ocd/internal/models"
)

func TestNewOriginCmd(t *testing.T) {
	c := NewOriginCmd()
	if c.Use != "origin <selector|variable>" {
		t.Errorf("unexpected Use: %s", c.Use)
	}
	if c.Short != "Find the earliest public desktop Obsidian version where a selector or variable was introduced" {
		t.Errorf("unexpected Short: %s", c.Short)
	}
	if c.Flag("format") == nil {
		t.Error("expected --format flag")
	}
	if c.Flag("output") == nil {
		t.Error("expected --output flag")
	}
	if c.Flag("refresh") == nil {
		t.Error("expected --refresh flag")
	}
}

func TestMarshalOriginTOML(t *testing.T) {
	r := &core.OriginResult{
		Target:     ".foo",
		Kind:       "selector",
		Introduced: "1.1.0",
		Found:      true,
		Versions:   []string{"1.1.0"},
	}
	data, err := marshalOrigin(r, "toml")
	if err != nil {
		t.Fatalf("marshalOrigin TOML: %v", err)
	}
	if len(data) == 0 {
		t.Error("expected non-empty TOML output")
	}
}

func TestMarshalOriginJSON(t *testing.T) {
	r := &core.OriginResult{
		Target:     "--my-var",
		Kind:       "variable",
		Introduced: "1.2.0",
		Found:      true,
	}
	data, err := marshalOrigin(r, "json")
	if err != nil {
		t.Fatalf("marshalOrigin JSON: %v", err)
	}
	if !strings.Contains(string(data), `"target"`) {
		t.Errorf("expected target in JSON, got %s", string(data))
	}
}

func TestMarshalOriginYAML(t *testing.T) {
	r := &core.OriginResult{
		Target: ".foo",
		Kind:   "selector",
		Found:  false,
	}
	data, err := marshalOrigin(r, "yaml")
	if err != nil {
		t.Fatalf("marshalOrigin YAML: %v", err)
	}
	if len(data) == 0 {
		t.Error("expected non-empty YAML output")
	}
}

func TestMarshalOriginYML(t *testing.T) {
	r := &core.OriginResult{
		Target: ".foo",
		Kind:   "selector",
		Found:  true,
	}
	data, err := marshalOrigin(r, "yml")
	if err != nil {
		t.Fatalf("marshalOrigin YML: %v", err)
	}
	if len(data) == 0 {
		t.Error("expected non-empty YML output")
	}
}

func TestMarshalOriginDefaultFormat(t *testing.T) {
	r := &core.OriginResult{
		Target: ".foo",
		Kind:   "selector",
		Found:  true,
	}
	data, err := marshalOrigin(r, "unknown")
	if err != nil {
		t.Fatalf("marshalOrigin default: %v", err)
	}
	if len(data) == 0 {
		t.Error("expected non-empty output for default format")
	}
}

func TestSanitizeFilenameSelector(t *testing.T) {
	got := sanitizeFilename(".messageBar")
	if got != "messageBar" {
		t.Errorf("expected messageBar, got %s", got)
	}
}

func TestSanitizeFilenameVariable(t *testing.T) {
	got := sanitizeFilename("--my-var")
	if got != "my-var" {
		t.Errorf("expected my-var, got %s", got)
	}
}

func TestSanitizeFilenameWithSpaces(t *testing.T) {
	got := sanitizeFilename(".foo .bar")
	if !strings.Contains(got, "-") {
		t.Errorf("expected dashes for spaces, got %s", got)
	}
}

func TestSanitizeFilenameAllInvalid(t *testing.T) {
	got := sanitizeFilename("...")
	if got != "untitled" {
		t.Errorf("expected untitled, got %s", got)
	}
}

func TestSanitizeFilenameID(t *testing.T) {
	got := sanitizeFilename("#editor")
	if got != "editor" {
		t.Errorf("expected editor, got %s", got)
	}
}

func TestOriginCmdExecution(t *testing.T) {
	dir := t.TempDir()

	origWd, _ := os.Getwd()
	wd, err := os.MkdirTemp("", "ocd-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.Chdir(origWd)
		_ = os.RemoveAll(wd)
	}()
	_ = os.Chdir(wd)

	origCacheDir := cache.CacheDir
	cache.CacheDir = dir
	defer func() { cache.CacheDir = origCacheDir }()

	cssDir := filepath.Join(dir, "css")
	origCSSDir := core.CSSDir
	core.CSSDir = cssDir
	defer func() { core.CSSDir = origCSSDir }()

	c, err := cache.New(0)
	if err != nil {
		t.Fatal(err)
	}
	rssData := []models.RSSVersion{
		{Version: "1.0.0", Type: models.Desktop, IsEarly: false},
		{Version: "1.1.0", Type: models.Desktop, IsEarly: false},
		{Version: "1.0.1", Type: models.Desktop, IsEarly: true},
	}
	if err := c.Set("rss_versions", rssData); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("docker_versions", []models.DockerTag{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("electron_versions", models.ElectronMap{}); err != nil {
		t.Fatal(err)
	}

	for _, v := range []string{"1.0.0", "1.1.0"} {
		verDir := filepath.Join(cssDir, v)
		if err := os.MkdirAll(verDir, 0755); err != nil {
			t.Fatal(err)
		}
		css := ".old { color: red; }"
		if v == "1.1.0" {
			css = ".old { color: red; }\n.messageBar { color: blue; }"
		}
		if err := os.WriteFile(filepath.Join(verDir, "app.css"), []byte(css), 0644); err != nil {
			t.Fatal(err)
		}
	}

	cmd := NewOriginCmd()
	cmd.SetArgs([]string{".messageBar"})
	output := captureStdout(t, func() {
		err := cmd.Execute()
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
	})

	if !strings.Contains(output, "1.1.0") {
		t.Errorf("expected 1.1.0 in output, got %s", output)
	}
	if !strings.Contains(output, "Exported:") {
		t.Errorf("expected Exported in output, got %s", output)
	}
}

func TestOriginCmdExecutionFallback(t *testing.T) {
	dir := t.TempDir()

	origWd, _ := os.Getwd()
	wd, err := os.MkdirTemp("", "ocd-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.Chdir(origWd)
		_ = os.RemoveAll(wd)
	}()
	_ = os.Chdir(wd)

	origCacheDir := cache.CacheDir
	cache.CacheDir = dir
	defer func() { cache.CacheDir = origCacheDir }()

	cssDir := filepath.Join(dir, "css")
	origCSSDir := core.CSSDir
	core.CSSDir = cssDir
	defer func() { core.CSSDir = origCSSDir }()

	c, err := cache.New(0)
	if err != nil {
		t.Fatal(err)
	}
	// Empty RSS cache forces the fallback to ListCachedVersions.
	if err := c.Set("rss_versions", []models.RSSVersion{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("docker_versions", []models.DockerTag{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("electron_versions", models.ElectronMap{}); err != nil {
		t.Fatal(err)
	}

	for _, v := range []string{"1.0.0", "1.1.0"} {
		verDir := filepath.Join(cssDir, v)
		if err := os.MkdirAll(verDir, 0755); err != nil {
			t.Fatal(err)
		}
		css := ".old { color: red; }"
		if v == "1.1.0" {
			css = ".old { color: red; }\n.messageBar { color: blue; }"
		}
		if err := os.WriteFile(filepath.Join(verDir, "app.css"), []byte(css), 0644); err != nil {
			t.Fatal(err)
		}
	}

	cmd := NewOriginCmd()
	cmd.SetArgs([]string{".messageBar"})
	output := captureStdout(t, func() {
		err := cmd.Execute()
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
	})

	if !strings.Contains(output, "1.1.0") {
		t.Errorf("expected 1.1.0 in output, got %s", output)
	}
}

// A failing working-directory lookup falls back to the export directory
// written as ".", so the report still lands next to the caller.
func TestOriginCmdExportDirFallback(t *testing.T) {
	dir := t.TempDir()

	origWd, _ := os.Getwd()
	wd, err := os.MkdirTemp("", "ocd-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.Chdir(origWd)
		_ = os.RemoveAll(wd)
	}()
	_ = os.Chdir(wd)

	origCacheDir := cache.CacheDir
	cache.CacheDir = dir
	defer func() { cache.CacheDir = origCacheDir }()

	cssDir := filepath.Join(dir, "css")
	origCSSDir := core.CSSDir
	core.CSSDir = cssDir
	defer func() { core.CSSDir = origCSSDir }()

	c, err := cache.New(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Set("rss_versions", []models.RSSVersion{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("docker_versions", []models.DockerTag{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("electron_versions", models.ElectronMap{}); err != nil {
		t.Fatal(err)
	}

	verDir := filepath.Join(cssDir, "1.1.0")
	if err := os.MkdirAll(verDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(verDir, "app.css"), []byte(".messageBar { color: blue; }"), 0644); err != nil {
		t.Fatal(err)
	}

	origGetwd := getwdFn
	getwdFn = func() (string, error) { return "", os.ErrPermission }
	defer func() { getwdFn = origGetwd }()

	cmd := NewOriginCmd()
	cmd.SetArgs([]string{".messageBar"})
	output := captureStdout(t, func() {
		err := cmd.Execute()
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
	})

	if !strings.Contains(output, "Exported:") {
		t.Errorf("expected Exported in output, got %s", output)
	}
	matches, _ := filepath.Glob(filepath.Join(wd, "ocd-origin-*.toml"))
	if len(matches) != 1 {
		t.Errorf("expected one exported report in the current directory, got %v", matches)
	}
}

func TestOriginCmdWithConfig(t *testing.T) {
	dir := t.TempDir()

	origWd, _ := os.Getwd()
	wd, err := os.MkdirTemp("", "ocd-test-*")
	if err != nil {
		t.Fatal(err)
	}
	origXDG := os.Getenv("XDG_CONFIG_HOME")
	defer func() {
		_ = os.Chdir(origWd)
		_ = os.RemoveAll(wd)
		_ = os.Setenv("XDG_CONFIG_HOME", origXDG)
	}()
	_ = os.Chdir(wd)
	_ = os.Setenv("XDG_CONFIG_HOME", dir)

	if err := os.WriteFile(filepath.Join(wd, ".ocd.toml"), []byte("origin_format = \"json\"\norigin_dir = \".\"\n"), 0644); err != nil {
		t.Fatal(err)
	}

	origCacheDir := cache.CacheDir
	cache.CacheDir = dir
	defer func() { cache.CacheDir = origCacheDir }()

	cssDir := filepath.Join(dir, "css")
	origCSSDir := core.CSSDir
	core.CSSDir = cssDir
	defer func() { core.CSSDir = origCSSDir }()

	c, err := cache.New(0)
	if err != nil {
		t.Fatal(err)
	}
	rssData := []models.RSSVersion{
		{Version: "1.0.0", Type: models.Desktop, IsEarly: false},
		{Version: "1.1.0", Type: models.Desktop, IsEarly: false},
	}
	if err := c.Set("rss_versions", rssData); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("docker_versions", []models.DockerTag{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("electron_versions", models.ElectronMap{}); err != nil {
		t.Fatal(err)
	}

	for _, v := range []string{"1.0.0", "1.1.0"} {
		verDir := filepath.Join(cssDir, v)
		if err := os.MkdirAll(verDir, 0755); err != nil {
			t.Fatal(err)
		}
		css := ".messageBar { color: blue; }"
		if err := os.WriteFile(filepath.Join(verDir, "app.css"), []byte(css), 0644); err != nil {
			t.Fatal(err)
		}
	}

	cmd := NewOriginCmd()
	cmd.SetArgs([]string{".messageBar"})
	output := captureStdout(t, func() {
		err := cmd.Execute()
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
	})

	if !strings.Contains(output, "1.0.0") {
		t.Errorf("expected 1.0.0 in output, got %s", output)
	}
	// Config sets format to json, so the export file should be .json
	expectedFile := filepath.Join(wd, "ocd-origin-messageBar.json")
	if _, err := os.Stat(expectedFile); os.IsNotExist(err) {
		t.Errorf("expected exported JSON file at %s", expectedFile)
	}
}

func TestOriginCmdVariable(t *testing.T) {
	dir := t.TempDir()

	origWd, _ := os.Getwd()
	wd, err := os.MkdirTemp("", "ocd-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.Chdir(origWd)
		_ = os.RemoveAll(wd)
	}()
	_ = os.Chdir(wd)

	origCacheDir := cache.CacheDir
	cache.CacheDir = dir
	defer func() { cache.CacheDir = origCacheDir }()

	cssDir := filepath.Join(dir, "css")
	origCSSDir := core.CSSDir
	core.CSSDir = cssDir
	defer func() { core.CSSDir = origCSSDir }()

	c, err := cache.New(0)
	if err != nil {
		t.Fatal(err)
	}
	rssData := []models.RSSVersion{
		{Version: "1.0.0", Type: models.Desktop, IsEarly: false},
		{Version: "1.1.0", Type: models.Desktop, IsEarly: false},
	}
	if err := c.Set("rss_versions", rssData); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("docker_versions", []models.DockerTag{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("electron_versions", models.ElectronMap{}); err != nil {
		t.Fatal(err)
	}

	for _, v := range []string{"1.0.0", "1.1.0"} {
		verDir := filepath.Join(cssDir, v)
		if err := os.MkdirAll(verDir, 0755); err != nil {
			t.Fatal(err)
		}
		css := ".old { color: red; }"
		if v == "1.1.0" {
			css = ":root {\n  --my-var: blue;\n}"
		}
		if err := os.WriteFile(filepath.Join(verDir, "app.css"), []byte(css), 0644); err != nil {
			t.Fatal(err)
		}
	}

	cmd := NewOriginCmd()
	cmd.SetArgs([]string{"--", "--my-var"})
	output := captureStdout(t, func() {
		err := cmd.Execute()
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
	})

	if !strings.Contains(output, "1.1.0") {
		t.Errorf("expected 1.1.0 in output, got %s", output)
	}
	if !strings.Contains(output, "variable") {
		t.Errorf("expected variable kind in output, got %s", output)
	}
}

func TestOriginCmdStaleRSS(t *testing.T) {
	dir := t.TempDir()

	origWd, _ := os.Getwd()
	wd, err := os.MkdirTemp("", "ocd-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = os.Chdir(origWd)
		_ = os.RemoveAll(wd)
	}()
	_ = os.Chdir(wd)

	origCacheDir := cache.CacheDir
	cache.CacheDir = dir
	defer func() { cache.CacheDir = origCacheDir }()

	cssDir := filepath.Join(dir, "css")
	origCSSDir := core.CSSDir
	core.CSSDir = cssDir
	defer func() { core.CSSDir = origCSSDir }()

	c, err := cache.New(0)
	if err != nil {
		t.Fatal(err)
	}
	// RSS is stale: it has 1.0.0 and 1.1.0 but NOT 1.2.0 where the selector lives.
	rssData := []models.RSSVersion{
		{Version: "1.0.0", Type: models.Desktop, IsEarly: false},
		{Version: "1.1.0", Type: models.Desktop, IsEarly: false},
	}
	if err := c.Set("rss_versions", rssData); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("docker_versions", []models.DockerTag{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("electron_versions", models.ElectronMap{}); err != nil {
		t.Fatal(err)
	}

	// CSS cache has 1.2.0 which is missing from RSS.
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		verDir := filepath.Join(cssDir, v)
		if err := os.MkdirAll(verDir, 0755); err != nil {
			t.Fatal(err)
		}
		css := ".old { color: red; }"
		if v == "1.2.0" {
			css = ".messageBar { color: blue; }"
		}
		if err := os.WriteFile(filepath.Join(verDir, "app.css"), []byte(css), 0644); err != nil {
			t.Fatal(err)
		}
	}

	cmd := NewOriginCmd()
	cmd.SetArgs([]string{".messageBar"})
	output := captureStdout(t, func() {
		err := cmd.Execute()
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
	})

	if !strings.Contains(output, "1.2.0") {
		t.Errorf("expected 1.2.0 in output despite stale RSS, got %s", output)
	}
}

func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w
	fn()
	_ = w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	_, _ = io.Copy(&buf, r)
	_ = r.Close()
	return buf.String()
}

// isolateCmd points the metadata cache and CSS cache at temp dirs, so a
// test controls what the command sees without touching the real cache.
func isolateCmd(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	origWd, _ := os.Getwd()
	wd := t.TempDir()
	t.Cleanup(func() { _ = os.Chdir(origWd) })
	if err := os.Chdir(wd); err != nil {
		t.Fatal(err)
	}

	origCacheDir := cache.CacheDir
	cache.CacheDir = dir
	t.Cleanup(func() { cache.CacheDir = origCacheDir })

	origCSSDir := core.CSSDir
	core.CSSDir = filepath.Join(dir, "css")
	t.Cleanup(func() { core.CSSDir = origCSSDir })

	return dir
}

func seedOriginMetadata(t *testing.T, dir string, rss []models.RSSVersion) {
	t.Helper()
	c, err := cache.New(0)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Set("rss_versions", rss); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("docker_versions", []models.DockerTag{}); err != nil {
		t.Fatal(err)
	}
	if err := c.Set("electron_versions", models.ElectronMap{}); err != nil {
		t.Fatal(err)
	}
}

// The cache-initialisation error branch fires when the metadata cache cannot
// be created at its configured location.
func TestOriginCmdCacheInitError(t *testing.T) {
	isolateCmd(t)

	// A file where the cache directory must be created makes cache.New fail.
	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	origCacheDir := cache.CacheDir
	cache.CacheDir = blocker
	t.Cleanup(func() { cache.CacheDir = origCacheDir })

	cmd := NewOriginCmd()
	cmd.SetArgs([]string{".messageBar"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected a cache init error")
	}
	if !strings.Contains(err.Error(), "cache init") {
		t.Errorf("expected a cache init error, got %s", err)
	}
}

// An empty RSS list with no cached CSS gives the no-versions error.
func TestOriginCmdNoVersionsError(t *testing.T) {
	dir := isolateCmd(t)
	seedOriginMetadata(t, dir, []models.RSSVersion{})

	cmd := NewOriginCmd()
	cmd.SetArgs([]string{".messageBar"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected a no-versions error")
	}
	if !strings.Contains(err.Error(), "no Obsidian versions found") {
		t.Errorf("expected a no-versions error, got %s", err)
	}
}

// An unwritable output directory makes the export fail after the search.
func TestOriginCmdExportError(t *testing.T) {
	dir := isolateCmd(t)
	seedOriginMetadata(t, dir, []models.RSSVersion{
		{Version: "1.0.0", Type: models.Desktop, IsEarly: false},
	})

	cssDir := filepath.Join(dir, "css")
	verDir := filepath.Join(cssDir, "1.0.0")
	if err := os.MkdirAll(verDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(verDir, "app.css"),
		[]byte(".messageBar { color: blue; }"), 0644); err != nil {
		t.Fatal(err)
	}

	// A read-only directory makes the export write fail.
	roDir := filepath.Join(dir, "ro")
	if err := os.Mkdir(roDir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(roDir, 0700) })

	cmd := NewOriginCmd()
	cmd.SetArgs([]string{".messageBar", "--output", roDir})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected an export error")
	}
	if !strings.Contains(err.Error(), "export origin") {
		t.Errorf("expected an export origin error, got %s", err)
	}
}
