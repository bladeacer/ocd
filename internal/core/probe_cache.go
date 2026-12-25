package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// unavailableMarkerName is the marker file under CSSDir that records the
// versions with no GitHub ASAR release. Each line holds "version unixtime",
// so the file stays plain text and easy to inspect or delete by hand.
const unavailableMarkerName = "unavailable.txt"

// recordUnavailable marks a version as unavailable in the marker file. It is
// called from the download seam, so every path that hits ErrNoRelease is
// recorded, including the incremental origin search. The write is best
// effort and never fails the caller.
func recordUnavailable(version string) {
	m := loadUnavailableMarker(0)
	if m.add(version); m.hasChanges() {
		m.save()
	}
}

// unavailableMarker caches the probe result for versions with no release.
// The map is guarded by a mutex because probeReleases records misses from
// parallel workers.
type unavailableMarker struct {
	mu      sync.Mutex
	entries map[string]time.Time
	changed bool
}

// hasChanges reports whether the marker has entries that are not saved yet.
func (m *unavailableMarker) hasChanges() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.changed
}

// unavailableMarkerPath returns the marker file location inside the cache.
func unavailableMarkerPath() string {
	return filepath.Join(CSSDir, unavailableMarkerName)
}

// loadUnavailableMarker reads the marker file. A missing or unreadable file
// is an empty marker, because the marker is only an optimisation. Versions
// older than ttl are dropped so they are probed again; a ttl of zero or less
// keeps every entry.
func loadUnavailableMarker(ttl time.Duration) *unavailableMarker {
	m := &unavailableMarker{entries: map[string]time.Time{}}

	data, err := os.ReadFile(unavailableMarkerPath())
	if err != nil {
		return m
	}

	now := time.Now()
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		sec, err := strconv.ParseInt(fields[1], 10, 64)
		if err != nil {
			continue
		}
		when := time.Unix(sec, 0)
		if ttl > 0 && now.Sub(when) > ttl {
			// Aged entries are probed again, so a release that appears
			// later is still picked up.
			m.changed = true
			continue
		}
		m.entries[fields[0]] = when
	}
	return m
}

// known reports whether the version is in the marker.
func (m *unavailableMarker) known(version string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.entries[version]
	return ok
}

// add records a version as unavailable at the current time.
func (m *unavailableMarker) add(version string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries[version] = time.Now()
	m.changed = true
}

// remove drops a version from the marker and reports whether it was there.
func (m *unavailableMarker) remove(version string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.entries[version]; !ok {
		return false
	}
	delete(m.entries, version)
	m.changed = true
	return true
}

// dirty reports whether the marker has changes that are not saved yet.

// writeMarkerTmp is a variable so tests can force the marker write failure,
// which the filesystem cannot produce after tempPathIn created the file.
var writeMarkerTmp = os.WriteFile

// save writes the marker file through a temporary file. A failure is
// ignored, because the marker is an optimisation and must never fail a sweep.
func (m *unavailableMarker) save() {
	m.mu.Lock()
	defer m.mu.Unlock()

	lines := make([]string, 0, len(m.entries))
	for v, when := range m.entries {
		lines = append(lines, fmt.Sprintf("%s %d", v, when.Unix()))
	}
	sort.Strings(lines)

	path := unavailableMarkerPath()
	tmpPath, cleanup, err := tempPathIn(path)
	if err != nil {
		return
	}
	defer cleanup()

	if err := writeMarkerTmp(tmpPath, []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
		return
	}
	_ = os.Rename(tmpPath, path)
	m.changed = false
}
