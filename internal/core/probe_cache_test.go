package core

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// countingProbeServer serves a HEAD probe for every version in ok and a 404
// for every other version, and counts every request it sees.
func countingProbeServer(t *testing.T, ok []string) (*httptest.Server, *int32) {
	t.Helper()
	want := map[string]bool{}
	for _, v := range ok {
		want[v] = true
	}

	var requests int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&requests, 1)
		version := versionFromPath(r.URL.Path)
		if want[version] {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))

	origURL := AsarReleaseURL
	origClient := httpClient
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	httpClient = ts.Client()
	t.Cleanup(func() { AsarReleaseURL = origURL; httpClient = origClient })

	return ts, &requests
}

// seedMarker writes a marker file with the given unix timestamps, so tests
// can control the age of each entry directly.
func seedMarker(t *testing.T, entries map[string]time.Time) {
	t.Helper()
	lines := make([]string, 0, len(entries))
	for v, when := range entries {
		lines = append(lines, v+" "+strconv.FormatInt(when.Unix(), 10))
	}
	if err := os.WriteFile(unavailableMarkerPath(), []byte(strings.Join(lines, "\n")+"\n"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestProbeMarkerSkipsUnavailableWithoutNetwork(t *testing.T) {
	useTempCSSDir(t)

	// Seed a fresh marker that says 0.1.0 has no release.
	marker := loadUnavailableMarker(0)
	marker.add("0.1.0")
	marker.save()

	ts, requests := countingProbeServer(t, []string{"1.0.0"})
	defer ts.Close()

	available, skipped := probeReleases([]string{"1.0.0", "0.1.0"}, 1, 14*24*time.Hour)

	if got := atomic.LoadInt32(requests); got != 1 {
		t.Errorf("expected 1 network request for the unknown version, got %d", got)
	}
	if len(skipped) != 1 || skipped[0] != "0.1.0" {
		t.Errorf("skipped = %v, want [0.1.0]", skipped)
	}
	if len(available) != 1 || available[0] != "1.0.0" {
		t.Errorf("available = %v, want [1.0.0]", available)
	}
}

func TestProbeMarkerAgedEntryIsProbedAgain(t *testing.T) {
	useTempCSSDir(t)

	// Seed a marker that says 0.1.0 has no release, but older than the cache
	// window, even though the server now has one.
	seedMarker(t, map[string]time.Time{
		"0.1.0": time.Now().Add(-48 * time.Hour),
	})

	ts, requests := countingProbeServer(t, []string{"0.1.0"})
	defer ts.Close()

	available, skipped := probeReleases([]string{"0.1.0"}, 1, 24*time.Hour)

	if got := atomic.LoadInt32(requests); got != 1 {
		t.Errorf("expected the aged marker to be probed, got %d requests", got)
	}
	if len(available) != 1 || available[0] != "0.1.0" {
		t.Fatalf("available = %v, want [0.1.0]", available)
	}
	if len(skipped) != 0 {
		t.Errorf("skipped = %v, want none", skipped)
	}

	// The aged entry must be gone from the marker, so the next run starts
	// clean.
	m := loadUnavailableMarker(0)
	if m.known("0.1.0") {
		t.Error("expected the aged marker entry to be dropped")
	}
}

func TestProbeMarkerRemovedWhenReleaseAppears(t *testing.T) {
	useTempCSSDir(t)

	// Seed an aged marker that says 0.1.0 has no release, but the server now
	// has one, so the probe runs again and drops the entry.
	seedMarker(t, map[string]time.Time{
		"0.1.0": time.Now().Add(-48 * time.Hour),
	})
	ts, _ := countingProbeServer(t, []string{"0.1.0"})
	defer ts.Close()

	probeReleases([]string{"0.1.0"}, 1, 24*time.Hour)

	m := loadUnavailableMarker(0)
	if m.known("0.1.0") {
		t.Error("expected the marker entry to be removed after a release appeared")
	}
}

func TestProbeMarkerWriteFailureDoesNotBreakSweep(t *testing.T) {
	// Point the marker path at an unwritable location. tempPathIn then fails
	// before any write, which must not fail the probe.
	blocker := t.TempDir()
	if err := os.Mkdir(filepath.Join(blocker, "unavailable.txt"), 0755); err != nil {
		t.Fatalf("Mkdir: %v", err)
	}
	orig := CSSDir
	CSSDir = blocker
	t.Cleanup(func() { CSSDir = orig })

	ts, _ := countingProbeServer(t, nil)
	defer ts.Close()

	available, skipped := probeReleases([]string{"9.9.9"}, 1, 24*time.Hour)

	if len(available) != 0 || len(skipped) != 1 || skipped[0] != "9.9.9" {
		t.Errorf("probe result = %v, %v; want the version skipped", available, skipped)
	}
}

func TestProbeMarkerZeroTTLNeverExpires(t *testing.T) {
	useTempCSSDir(t)

	marker := loadUnavailableMarker(0)
	marker.add("0.1.0")
	marker.save()

	// Age the marker entry far past any real window. A zero ttl must still
	// trust it.
	seedMarker(t, map[string]time.Time{
		"0.1.0": time.Now().Add(-365 * 24 * time.Hour),
	})

	ts, requests := countingProbeServer(t, nil)
	defer ts.Close()

	_, skipped := probeReleases([]string{"0.1.0"}, 1, 0)

	if got := atomic.LoadInt32(requests); got != 0 {
		t.Errorf("expected no network requests with a zero ttl, got %d", got)
	}
	if len(skipped) != 1 || skipped[0] != "0.1.0" {
		t.Errorf("skipped = %v, want [0.1.0]", skipped)
	}
}

func TestExtractCSSRecordsUnavailableMarker(t *testing.T) {
	useTempCSSDir(t)

	ts, cleanup := asarServer(t, map[string]bool{}, map[string]bool{"9.9.9": true})
	defer cleanup()
	defer ts.Close()

	if _, err := ExtractCSSForce("9.9.9"); err == nil {
		t.Fatal("expected ErrNoRelease from the download")
	}

	m := loadUnavailableMarker(0)
	if !m.known("9.9.9") {
		t.Error("expected the download seam to record the missing release")
	}
}

func TestLoadUnavailableMarkerMalformedLines(t *testing.T) {
	// Lines with the wrong field count or a bad timestamp are skipped, and
	// aged entries set the changed flag so the next save rewrites the file.
	useTempCSSDir(t)
	marker := filepath.Join(CSSDir, unavailableMarkerName)
	content := "good 4000000000\n\noneword\nbad notanumber\naged 1000000000\n"
	if err := os.WriteFile(marker, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	m := loadUnavailableMarker(time.Hour)
	if !m.known("good") {
		t.Error("expected the good entry to be kept")
	}
	if m.known("aged") {
		t.Error("expected the aged entry to be dropped")
	}
	if !m.hasChanges() {
		t.Error("expected the marker to report changes after ageing")
	}
}

func TestUnavailableMarkerRemove(t *testing.T) {
	// remove reports false for an unknown version and true, with a changed
	// flag, for a known one.
	m := &unavailableMarker{entries: map[string]time.Time{}}
	if m.remove("nope") {
		t.Error("remove of an unknown version should report false")
	}
	m.add("x")
	if !m.remove("x") {
		t.Error("remove of a known version should report true")
	}
	if m.known("x") {
		t.Error("removed version should be gone")
	}
	if !m.hasChanges() {
		t.Error("remove should set the changed flag")
	}
}

func TestUnavailableMarkerSaveErrorsIgnored(t *testing.T) {
	// A marker path inside a missing directory makes tempPathIn fail, and a
	// directory in place of the temp target makes the write fail. Both are
	// swallowed because the marker is only an optimisation.
	useTempCSSDir(t)
	origCSSDir := CSSDir
	CSSDir = filepath.Join(t.TempDir(), "missing")
	m := &unavailableMarker{entries: map[string]time.Time{"x": {}}}
	m.save() // must not panic or report anything

	// A marker path that is a directory makes the rename target unusable.
	CSSDir = t.TempDir()
	if err := os.Mkdir(filepath.Join(CSSDir, unavailableMarkerName), 0755); err != nil {
		t.Fatal(err)
	}
	m.add("y")
	m.save()
	_ = origCSSDir
}

func TestUnavailableMarkerSaveWriteError(t *testing.T) {
	// The injectable write seam forces the write failure branch, which must
	// be swallowed because the marker is only an optimisation.
	orig := writeMarkerTmp
	writeMarkerTmp = func(string, []byte, os.FileMode) error { return os.ErrPermission }
	defer func() { writeMarkerTmp = orig }()

	useTempCSSDir(t)
	m := &unavailableMarker{entries: map[string]time.Time{"x": {}}}
	m.add("y")
	m.save() // must not panic and must leave the changed flag set
	if !m.hasChanges() {
		t.Error("a failed save must keep the changed flag set")
	}
}
