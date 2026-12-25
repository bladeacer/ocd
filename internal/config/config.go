// Package config provides OS-aware configuration file resolution for ocd.
//
// Config files are TOML files that let users override the default value of
// any command-line flag. Resolution order, from highest to lowest priority:
//
//  1. Direct command-line flag value.
//  2. Per-project (working directory) config file: `.ocd.toml` in the
//     current working directory.
//  3. Global config file: `$XDG_CONFIG_HOME/ocd/config.toml`, falling back
//     to `~/.config/ocd/config.toml` when `$XDG_CONFIG_HOME` is unset or
//     empty.
//
// Only fields that are explicitly set in a config file participate in the
// merge; unset fields keep their command default. This means a global config
// can set a default for a flag without overriding a per-project value, and a
// command-line flag always wins.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"github.com/BurntSushi/toml"
)

// DiffKeys holds the keybind configuration for the diff viewer.
type DiffKeys struct {
	// PrevHunk contains the keys to navigate to the previous hunk.
	PrevHunk []string `toml:"prev_hunk"`
	// NextHunk contains the keys to navigate to the next hunk.
	NextHunk []string `toml:"next_hunk"`
	// ScrollDown contains the keys to scroll down.
	ScrollDown []string `toml:"scroll_down"`
	// ScrollUp contains the keys to scroll up.
	ScrollUp []string `toml:"scroll_up"`
	// ToggleSideBySide is the key to toggle side-by-side view.
	ToggleSideBySide string `toml:"toggle_side_by_side"`
	// Quit contains the keys to quit the diff viewer.
	Quit []string `toml:"quit"`
	// Help is the key to toggle the help overlay.
	Help string `toml:"help"`
	// Export is the key to export the diff as TLDR.
	Export string `toml:"export"`
	// NextSearch is the key to go to the next search match.
	NextSearch string `toml:"next_search"`
	// PrevSearch is the key to go to the previous search match.
	PrevSearch string `toml:"prev_search"`
	// ScrollToHunk is the key to scroll to the current hunk.
	ScrollToHunk string `toml:"scroll_to_hunk"`
	// ScrollToTopOfHunk is the key to scroll to the top of the current hunk.
	ScrollToTopOfHunk string `toml:"scroll_to_top_of_hunk"`
	// ScrollToBottomOfHunk is the key to scroll to the bottom of the current hunk.
	ScrollToBottomOfHunk string `toml:"scroll_to_bottom_of_hunk"`
}

// Config holds the user-overridable defaults for ocd commands.
//
// Every field maps to a command-line flag. A zero value means "not set in
// config"; commands should treat that as "use the flag default".
type Config struct {
	// Diff command defaults.
	TLDR       *bool  `toml:"tldr,omitempty"`
	TLDRFormat string `toml:"tldr_format,omitempty"`
	TLDRDir    string `toml:"tldr_dir,omitempty"`
	Pick       *bool  `toml:"pick,omitempty"`
	Refresh    *bool  `toml:"refresh,omitempty"`

	// Diff keybind overrides.
	DiffKeys DiffKeys `toml:"diff_keys,omitempty"`

	// Stat command defaults.
	StatFormat string `toml:"stat_format,omitempty"`
	StatDir    string `toml:"stat_dir,omitempty"`

	// Origin command defaults.
	OriginFormat string `toml:"origin_format,omitempty"`
	OriginDir    string `toml:"origin_dir,omitempty"`

	// Cache defaults.
	// CacheDays is how many days a cached entry stays fresh. A nil value
	// means "not set in config"; commands fall back to 14 days. A value of
	// zero in a config file disables expiry.
	CacheDays *int `toml:"cache_days,omitempty"`

	// Common output defaults.
	OutputDir string `toml:"output_dir,omitempty"`

	// Check command defaults.
	CheckFormat     string `toml:"check_format,omitempty"`
	CheckDir        string `toml:"check_dir,omitempty"`
	CheckCompatMode string `toml:"check_compat_mode,omitempty"`
}

// Resolve finds and loads the effective configuration for the current working
// directory. It merges the global config with the per-project config. When
// both are absent it returns an empty, non-nil *Config.
func Resolve() (*Config, error) {
	return ResolveIn(os.Getwd)
}

// globalPathFn is the injectable seam for GlobalConfigPath. Tests override
// it to force the error branch in ResolveIn.
var globalPathFn = GlobalConfigPath

// ResolveIn is like Resolve but allows the working-directory lookup to be
// overridden (useful for tests).
func ResolveIn(getwd func() (string, error)) (*Config, error) {
	wd, err := getwd()
	if err != nil {
		return nil, fmt.Errorf("working directory: %w", err)
	}

	globalPath, err := globalPathFn()
	if err != nil {
		return nil, err
	}

	localPath := filepath.Join(wd, ".ocd.toml")

	// Process files from lowest to highest priority so that later files
	// override earlier ones. Direct command-line flags are applied by the
	// caller after Resolve returns.
	return mergeFiles(os.Stat, globalPath, localPath)
}

// GlobalConfigPath returns the OS-specific location of the global config
// file. It honours `$XDG_CONFIG_HOME` and falls back to `~/.config/ocd`.
func GlobalConfigPath() (string, error) {
	return globalConfigPath(os.Getenv, os.UserHomeDir)
}

// globalConfigPath is the injectable core of GlobalConfigPath. Tests pass
// fake getenv and home-directory functions so the error branches run.
func globalConfigPath(
	getenv func(string) string,
	userHomeDir func() (string, error),
) (string, error) {
	base := getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, err := userHomeDir()
		if err != nil {
			return "", fmt.Errorf("home directory: %w", err)
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "ocd", "config.toml"), nil
}

// mergeFiles loads and merges the config files at paths. The stat function
// is injectable so tests can trigger the non-NotExist stat error.
func mergeFiles(
	stat func(string) (os.FileInfo, error),
	paths ...string,
) (*Config, error) {
	out := &Config{}
	for _, p := range paths {
		if p == "" {
			continue
		}
		if _, err := stat(p); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, fmt.Errorf("stat config %q: %w", p, err)
		}
		var c Config
		if _, err := toml.DecodeFile(p, &c); err != nil {
			return nil, fmt.Errorf("decode config %q: %w", p, err)
		}
		mergeInto(out, &c)
	}
	return out, nil
}

// mergeInto copies non-zero fields from src into dst. Pointer fields are
// copied by value so a later file can override an earlier one.
func mergeInto(dst, src *Config) {
	if src.TLDR != nil {
		v := *src.TLDR
		dst.TLDR = &v
	}
	if src.TLDRFormat != "" {
		dst.TLDRFormat = src.TLDRFormat
	}
	if src.TLDRDir != "" {
		dst.TLDRDir = src.TLDRDir
	}
	if src.Pick != nil {
		v := *src.Pick
		dst.Pick = &v
	}
	if src.Refresh != nil {
		v := *src.Refresh
		dst.Refresh = &v
	}
	if !reflect.DeepEqual(src.DiffKeys, DiffKeys{}) {
		dst.DiffKeys = src.DiffKeys
	}
	if src.StatFormat != "" {
		dst.StatFormat = src.StatFormat
	}
	if src.StatDir != "" {
		dst.StatDir = src.StatDir
	}
	if src.OriginFormat != "" {
		dst.OriginFormat = src.OriginFormat
	}
	if src.OriginDir != "" {
		dst.OriginDir = src.OriginDir
	}
	if src.CacheDays != nil {
		v := *src.CacheDays
		dst.CacheDays = &v
	}
	if src.OutputDir != "" {
		dst.OutputDir = src.OutputDir
	}
	if src.CheckFormat != "" {
		dst.CheckFormat = src.CheckFormat
	}
	if src.CheckDir != "" {
		dst.CheckDir = src.CheckDir
	}
	if src.CheckCompatMode != "" {
		dst.CheckCompatMode = src.CheckCompatMode
	}
}

// CacheDaysOrDefault returns the configured cache age in days. It returns
// fallback when the config file does not set cache_days.
func (c *Config) CacheDaysOrDefault(fallback int) int {
	if c.CacheDays != nil {
		return *c.CacheDays
	}
	return fallback
}

// String returns a human-readable description of the config sources that
// were consulted, used for diagnostics.
func (c *Config) String() string {
	var b strings.Builder
	b.WriteString("config{")
	if c.TLDR != nil {
		fmt.Fprintf(&b, " tldr=%v", *c.TLDR)
	}
	if c.TLDRFormat != "" {
		fmt.Fprintf(&b, " tldr_format=%q", c.TLDRFormat)
	}
	if c.TLDRDir != "" {
		fmt.Fprintf(&b, " tldr_dir=%q", c.TLDRDir)
	}
	if c.Pick != nil {
		fmt.Fprintf(&b, " pick=%v", *c.Pick)
	}
	if c.Refresh != nil {
		fmt.Fprintf(&b, " refresh=%v", *c.Refresh)
	}
	if !reflect.DeepEqual(c.DiffKeys, DiffKeys{}) {
		fmt.Fprintf(&b, " diff_keys=%+v", c.DiffKeys)
	}
	if c.StatFormat != "" {
		fmt.Fprintf(&b, " stat_format=%q", c.StatFormat)
	}
	if c.StatDir != "" {
		fmt.Fprintf(&b, " stat_dir=%q", c.StatDir)
	}
	if c.OriginFormat != "" {
		fmt.Fprintf(&b, " origin_format=%q", c.OriginFormat)
	}
	if c.OriginDir != "" {
		fmt.Fprintf(&b, " origin_dir=%q", c.OriginDir)
	}
	if c.CacheDays != nil {
		fmt.Fprintf(&b, " cache_days=%d", *c.CacheDays)
	}
	if c.OutputDir != "" {
		fmt.Fprintf(&b, " output_dir=%q", c.OutputDir)
	}
	if c.CheckFormat != "" {
		fmt.Fprintf(&b, " check_format=%q", c.CheckFormat)
	}
	if c.CheckDir != "" {
		fmt.Fprintf(&b, " check_dir=%q", c.CheckDir)
	}
	if c.CheckCompatMode != "" {
		fmt.Fprintf(&b, " check_compat_mode=%q", c.CheckCompatMode)
	}
	b.WriteString("}")
	return b.String()
}
