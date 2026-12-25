package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestResolveNoFiles(t *testing.T) {
	cfg, err := ResolveIn(func() (string, error) {
		return t.TempDir(), nil
	})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if cfg.TLDR != nil {
		t.Error("expected nil TLDR with no config files")
	}
}

func TestResolveGlobalOnly(t *testing.T) {
	wd := t.TempDir()
	cfgDir := filepath.Join(t.TempDir(), "ocd")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(cfgDir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte(`tldr = true
tldr_format = "json"
tldr_dir = "~/reports"
pick = false
refresh = true
stat_format = "yaml"
stat_dir = "~/stats"
output_dir = "~/out"
check_format = "toml"
	check_dir = "~/check"
	check_compat_mode = "strict"
	origin_format = "json"
	origin_dir = "~/origin"
`), 0644); err != nil {
		t.Fatal(err)
	}

	orig := os.Getenv("XDG_CONFIG_HOME")
	defer func() { _ = os.Setenv("XDG_CONFIG_HOME", orig) }()
	_ = os.Setenv("XDG_CONFIG_HOME", filepath.Dir(cfgDir))

	cfg, err := ResolveIn(func() (string, error) { return wd, nil })
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if cfg.TLDR == nil || !*cfg.TLDR {
		t.Errorf("expected tldr=true, got %v", cfg.TLDR)
	}
	if cfg.TLDRFormat != "json" {
		t.Errorf("expected tldr_format=json, got %q", cfg.TLDRFormat)
	}
	if cfg.TLDRDir != "~/reports" {
		t.Errorf("expected tldr_dir=~/reports, got %q", cfg.TLDRDir)
	}
	if cfg.Pick == nil || *cfg.Pick {
		t.Errorf("expected pick=false, got %v", cfg.Pick)
	}
	if cfg.Refresh == nil || !*cfg.Refresh {
		t.Errorf("expected refresh=true, got %v", cfg.Refresh)
	}
	if cfg.StatFormat != "yaml" {
		t.Errorf("expected stat_format=yaml, got %q", cfg.StatFormat)
	}
	if cfg.StatDir != "~/stats" {
		t.Errorf("expected stat_dir=~/stats, got %q", cfg.StatDir)
	}
	if cfg.OutputDir != "~/out" {
		t.Errorf("expected output_dir=~/out, got %q", cfg.OutputDir)
	}
	if cfg.CheckFormat != "toml" {
		t.Errorf("expected check_format=toml, got %q", cfg.CheckFormat)
	}
	if cfg.CheckDir != "~/check" {
		t.Errorf("expected check_dir=~/check, got %q", cfg.CheckDir)
	}
	if cfg.CheckCompatMode != "strict" {
		t.Errorf("expected check_compat_mode=strict, got %q", cfg.CheckCompatMode)
	}
	if cfg.OriginFormat != "json" {
		t.Errorf("expected origin_format=json, got %q", cfg.OriginFormat)
	}
	if cfg.OriginDir != "~/origin" {
		t.Errorf("expected origin_dir=~/origin, got %q", cfg.OriginDir)
	}
}

func TestResolveLocalOverridesGlobal(t *testing.T) {
	wd := t.TempDir()
	globalDir := filepath.Join(t.TempDir(), "ocd")
	if err := os.MkdirAll(globalDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(globalDir, "config.toml"), []byte(`tldr = true
tldr_format = "json"
tldr_dir = "~/global"
stat_format = "yaml"
`), 0644); err != nil {
		t.Fatal(err)
	}
	localPath := filepath.Join(wd, ".ocd.toml")
	localContent := `tldr = false
tldr_format = "toml"
tldr_dir = "~/local"
`
	if err := os.WriteFile(localPath, []byte(localContent), 0644); err != nil {
		t.Fatal(err)
	}

	orig := os.Getenv("XDG_CONFIG_HOME")
	defer func() { _ = os.Setenv("XDG_CONFIG_HOME", orig) }()
	_ = os.Setenv("XDG_CONFIG_HOME", filepath.Dir(globalDir))

	cfg, err := ResolveIn(func() (string, error) { return wd, nil })
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if cfg.TLDR == nil || *cfg.TLDR {
		t.Errorf("expected local tldr=false to override global, got %v", cfg.TLDR)
	}
	if cfg.TLDRFormat != "toml" {
		t.Errorf("expected local tldr_format=toml, got %q", cfg.TLDRFormat)
	}
	if cfg.TLDRDir != "~/local" {
		t.Errorf("expected local tldr_dir=~/local, got %q", cfg.TLDRDir)
	}
	// Fields not set locally fall back to global.
	if cfg.StatFormat != "yaml" {
		t.Errorf("expected global stat_format=yaml fallback, got %q", cfg.StatFormat)
	}
}

func TestResolveXDGHomeFallback(t *testing.T) {
	wd := t.TempDir()
	home := t.TempDir()
	cfgDir := filepath.Join(home, ".config", "ocd")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(cfgDir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte(`pick = true`), 0644); err != nil {
		t.Fatal(err)
	}

	origXDG := os.Getenv("XDG_CONFIG_HOME")
	origHome := os.Getenv("HOME")
	defer func() {
		_ = os.Setenv("XDG_CONFIG_HOME", origXDG)
		_ = os.Setenv("HOME", origHome)
	}()
	_ = os.Setenv("XDG_CONFIG_HOME", "")
	_ = os.Setenv("HOME", home)

	cfg, err := ResolveIn(func() (string, error) { return wd, nil })
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if cfg.Pick == nil || !*cfg.Pick {
		t.Errorf("expected pick=true from ~/.config fallback, got %v", cfg.Pick)
	}
}

func TestResolveBadGlobal(t *testing.T) {
	wd := t.TempDir()
	orig := os.Getenv("XDG_CONFIG_HOME")
	defer func() { _ = os.Setenv("XDG_CONFIG_HOME", orig) }()
	_ = os.Setenv("XDG_CONFIG_HOME", "/nonexistent-dir-ocd-test")

	_, err := ResolveIn(func() (string, error) { return wd, nil })
	if err != nil {
		t.Fatalf("Resolve should not error on missing global: %v", err)
	}
}

func TestConfigString(t *testing.T) {
	cfg := &Config{}
	cfg.TLDR = boolPtr(true)
	cfg.TLDRFormat = "json"
	cfg.OriginFormat = "json"
	cfg.OriginDir = "~/origin"
	s := cfg.String()
	if s == "" {
		t.Error("expected non-empty String()")
	}
	if !contains(s, "tldr") {
		t.Errorf("expected String() to contain tldr, got %s", s)
	}
	if !contains(s, "origin_format") {
		t.Errorf("expected String() to contain origin_format, got %s", s)
	}
}

func TestDiffKeysString(t *testing.T) {
	keys := DiffKeys{
		PrevHunk:             []string{"{", "h"},
		NextHunk:             []string{"}", "l"},
		ScrollDown:           []string{"j", "down"},
		ScrollUp:             []string{"k", "up"},
		ToggleSideBySide:     "v",
		Quit:                 []string{"q"},
		Help:                 "?",
		Export:               "e",
		NextSearch:           "n",
		PrevSearch:           "N",
		ScrollToHunk:         "z",
		ScrollToTopOfHunk:    "t",
		ScrollToBottomOfHunk: "b",
	}
	cfg := &Config{DiffKeys: keys}
	s := cfg.String()
	if !contains(s, "diff_keys={") {
		t.Errorf("expected String() to contain diff_keys, got %s", s)
	}
	if !contains(s, "PrevHunk") {
		t.Errorf("expected String() to contain PrevHunk, got %s", s)
	}
}

func TestDiffKeysMerge(t *testing.T) {
	dst := &Config{}
	src := &Config{
		DiffKeys: DiffKeys{
			PrevHunk: []string{"a"},
			NextHunk: []string{"b"},
		},
	}
	mergeInto(dst, src)
	if len(dst.DiffKeys.PrevHunk) == 0 || dst.DiffKeys.PrevHunk[0] != "a" {
		t.Errorf("expected PrevHunk to be merged, got %v", dst.DiffKeys.PrevHunk)
	}
	if len(dst.DiffKeys.NextHunk) == 0 || dst.DiffKeys.NextHunk[0] != "b" {
		t.Errorf("expected NextHunk to be merged, got %v", dst.DiffKeys.NextHunk)
	}
}

func TestDiffKeysEmptyNotMerged(t *testing.T) {
	dst := &Config{DiffKeys: DiffKeys{PrevHunk: []string{"{"}}}
	src := &Config{}
	mergeInto(dst, src)
	if len(dst.DiffKeys.PrevHunk) == 0 || dst.DiffKeys.PrevHunk[0] != "{" {
		t.Error("expected empty DiffKeys not to override existing values")
	}
}

func TestGlobalConfigPathHomeDirError(t *testing.T) {
	// An empty XDG value forces the home-directory fallback, and a failing
	// os.UserHomeDir must surface as a "home directory" error.
	_, err := globalConfigPath(
		func(string) string { return "" },
		func() (string, error) { return "", os.ErrPermission },
	)
	if err == nil {
		t.Fatal("expected an error when the home directory lookup fails")
	}
	if !contains(err.Error(), "home directory") {
		t.Errorf("expected a home directory error, got %s", err)
	}
}

func TestGlobalConfigPathPrefersXDG(t *testing.T) {
	path, err := globalConfigPath(
		func(string) string { return "/xdg" },
		func() (string, error) { return "", os.ErrPermission },
	)
	if err != nil {
		t.Fatalf("globalConfigPath: %v", err)
	}
	want := filepath.Join("/xdg", "ocd", "config.toml")
	if path != want {
		t.Errorf("globalConfigPath = %s, want %s", path, want)
	}
}

func TestMergeFilesStatError(t *testing.T) {
	// A non-NotExist stat error must abort the merge, because the file may
	// carry configuration the caller needs.
	statErr := fmt.Errorf("permission denied")
	_, err := mergeFiles(
		func(string) (os.FileInfo, error) { return nil, statErr },
		filepath.Join(t.TempDir(), "config.toml"),
	)
	if err == nil {
		t.Fatal("expected an error from a failing stat")
	}
	if !contains(err.Error(), "stat config") {
		t.Errorf("expected a stat config error, got %s", err)
	}
}

func TestMergeFilesSkipsMissing(t *testing.T) {
	cfg, err := mergeFiles(os.Stat, filepath.Join(t.TempDir(), "missing.toml"))
	if err != nil {
		t.Fatalf("mergeFiles: %v", err)
	}
	if cfg == nil || cfg.TLDR != nil {
		t.Error("expected an empty config for a missing file")
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && findSubstr(s, substr))
}

func findSubstr(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

func boolPtr(b bool) *bool { return &b }

func TestResolveCacheDays(t *testing.T) {
	wd := t.TempDir()
	cfgDir := filepath.Join(t.TempDir(), "ocd")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(cfgDir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("cache_days = 30\n"), 0644); err != nil {
		t.Fatal(err)
	}

	orig := os.Getenv("XDG_CONFIG_HOME")
	t.Setenv("XDG_CONFIG_HOME", filepath.Dir(cfgDir))
	defer func() { _ = os.Setenv("XDG_CONFIG_HOME", orig) }()

	cfg, err := ResolveIn(func() (string, error) { return wd, nil })
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if cfg.CacheDays == nil {
		t.Fatal("expected cache_days to be set")
	}
	if got := cfg.CacheDaysOrDefault(14); got != 30 {
		t.Errorf("CacheDaysOrDefault = %d, want 30", got)
	}
}

func TestResolveCacheDaysZeroDisablesExpiry(t *testing.T) {
	wd := t.TempDir()
	if err := os.WriteFile(filepath.Join(wd, ".ocd.toml"), []byte("cache_days = 0\n"), 0644); err != nil {
		t.Fatal(err)
	}

	orig := os.Getenv("XDG_CONFIG_HOME")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	defer func() { _ = os.Setenv("XDG_CONFIG_HOME", orig) }()

	cfg, err := ResolveIn(func() (string, error) { return wd, nil })
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if cfg.CacheDays == nil {
		t.Fatal("an explicit cache_days = 0 must be kept, not treated as unset")
	}
	if got := cfg.CacheDaysOrDefault(14); got != 0 {
		t.Errorf("CacheDaysOrDefault = %d, want 0", got)
	}
}

func TestCacheDaysOrDefaultUnset(t *testing.T) {
	cfg := &Config{}
	if cfg.CacheDays != nil {
		t.Fatal("expected CacheDays to be nil by default")
	}
	if got := cfg.CacheDaysOrDefault(14); got != 14 {
		t.Errorf("CacheDaysOrDefault = %d, want the fallback 14", got)
	}
}

func TestLocalCacheDaysOverridesGlobal(t *testing.T) {
	wd := t.TempDir()
	cfgDir := filepath.Join(t.TempDir(), "ocd")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("cache_days = 30\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wd, ".ocd.toml"), []byte("cache_days = 7\n"), 0644); err != nil {
		t.Fatal(err)
	}

	orig := os.Getenv("XDG_CONFIG_HOME")
	t.Setenv("XDG_CONFIG_HOME", filepath.Dir(cfgDir))
	defer func() { _ = os.Setenv("XDG_CONFIG_HOME", orig) }()

	cfg, err := ResolveIn(func() (string, error) { return wd, nil })
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if got := cfg.CacheDaysOrDefault(14); got != 7 {
		t.Errorf("CacheDaysOrDefault = %d, want 7 from the local file", got)
	}
}

func TestResolveInGlobalPathError(t *testing.T) {
	// Force the global-path lookup to fail so the error branch in ResolveIn
	// runs, rather than the successful merge path.
	orig := globalPathFn
	globalPathFn = func() (string, error) { return "", os.ErrPermission }
	defer func() { globalPathFn = orig }()

	_, err := ResolveIn(func() (string, error) { return t.TempDir(), nil })
	if err == nil {
		t.Fatal("expected an error when the global config path fails")
	}
	if !contains(err.Error(), "permission denied") {
		t.Errorf("unexpected error: %s", err)
	}
}
