package core

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

// buildASARGzWithCSS builds a minimal gzipped ASAR whose app.css holds css.
func buildASARGzWithCSS(t *testing.T, css string) []byte {
	t.Helper()

	headerJSON, err := json.Marshal(asarHeader{
		Files: map[string]asarEntry{"app.css": {Offset: "0", Size: len(css)}},
	})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var asar []byte
	asar = append(asar, make([]byte, 12)...)
	sizeBytes := make([]byte, 4)
	binary.LittleEndian.PutUint32(sizeBytes, uint32(len(headerJSON)))
	asar = append(asar, sizeBytes...)
	asar = append(asar, headerJSON...)
	asar = append(asar, css...)

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(asar); err != nil {
		t.Fatalf("gzip.Write: %v", err)
	}
	if err := gz.Close(); err != nil {
		t.Fatalf("gzip.Close: %v", err)
	}
	return buf.Bytes()
}

// incrementalServer serves an ASAR whose app.css is css[version] for every
// version with an entry, a 404 for versions in missing, and counts GET
// downloads per version. It answers both the HEAD probe and the GET.
func incrementalServer(t *testing.T, css map[string]string, missing map[string]bool) (getsPerVersion map[string]*int32) {
	t.Helper()

	gets := make(map[string]*int32, len(css)+len(missing))
	count := func(v string) *int32 {
		if gets[v] == nil {
			gets[v] = new(int32)
		}
		return gets[v]
	}

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		version := versionFromPath(r.URL.Path)
		if missing[version] {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		payload, ok := css[version]
		if !ok {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		atomic.AddInt32(count(version), 1)
		_, _ = w.Write(buildASARGzWithCSS(t, payload))
	}))

	origURL := AsarReleaseURL
	origClient := httpClient
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	httpClient = ts.Client()
	t.Cleanup(func() {
		AsarReleaseURL = origURL
		httpClient = origClient
		ts.Close()
	})
	return gets
}

func downloadCount(gets map[string]*int32, version string) int {
	if gets[version] == nil {
		return 0
	}
	return int(atomic.LoadInt32(gets[version]))
}

func TestFindOriginIncrementalStopsEarly(t *testing.T) {
	useTempCSSDir(t)

	// 1.0.0 is already cached and holds the target. 1.1.0 would serve the
	// target too, but the search must stop before downloading it.
	seedCSS(t, "1.0.0", ".messageBar { color: red; }")
	gets := incrementalServer(t, map[string]string{"1.1.0": ".messageBar {}"}, nil)

	res, sweep := FindOriginIncremental(".messageBar", false, []string{"1.1.0", "1.0.0"}, SweepOptions{})

	if !res.Found {
		t.Fatal("expected Found=true")
	}
	if res.Introduced != "1.0.0" {
		t.Errorf("Introduced = %q, want 1.0.0", res.Introduced)
	}
	if res.Scanned != 1 {
		t.Errorf("Scanned = %d, want 1", res.Scanned)
	}
	if !stringsEqual(res.Versions, []string{"1.0.0"}) {
		t.Errorf("Versions = %v, want [1.0.0]", res.Versions)
	}
	if n := downloadCount(gets, "1.1.0"); n != 0 {
		t.Errorf("1.1.0 downloaded %d times, want 0", n)
	}
	if sweep.Requested != 2 {
		t.Errorf("Requested = %d, want 2", sweep.Requested)
	}
	if sweep.Cached != 1 || sweep.Downloaded != 0 {
		t.Errorf("unexpected sweep counters: %+v", sweep)
	}
}

func TestFindOriginIncrementalDownloadsOlderVersionFirst(t *testing.T) {
	useTempCSSDir(t)

	// Nothing is cached. 1.0.0 serves the target, so only 1.0.0 is
	// downloaded and 1.1.0 is never touched.
	gets := incrementalServer(t, map[string]string{
		"1.0.0": ".messageBar { color: red; }",
		"1.1.0": ".messageBar { color: blue; }",
	}, nil)

	res, sweep := FindOriginIncremental(".messageBar", false, []string{"1.1.0", "1.0.0"}, SweepOptions{})

	if !res.Found || res.Introduced != "1.0.0" {
		t.Fatalf("expected Introduced=1.0.0, got found=%v introduced=%q", res.Found, res.Introduced)
	}
	if n := downloadCount(gets, "1.1.0"); n != 0 {
		t.Errorf("1.1.0 downloaded %d times, want 0", n)
	}
	if n := downloadCount(gets, "1.0.0"); n != 1 {
		t.Errorf("1.0.0 downloaded %d times, want 1", n)
	}
	if sweep.Downloaded != 1 || sweep.Cached != 0 {
		t.Errorf("unexpected sweep counters: %+v", sweep)
	}
}

func TestFindOriginIncrementalNotFoundSweepsAll(t *testing.T) {
	useTempCSSDir(t)

	gets := incrementalServer(t, map[string]string{
		"1.0.0": ".old {}",
		"1.1.0": ".also-old {}",
	}, nil)

	res, sweep := FindOriginIncremental(".missing", false, []string{"1.1.0", "1.0.0"}, SweepOptions{})

	if res.Found {
		t.Error("expected Found=false")
	}
	if res.Scanned != 2 {
		t.Errorf("Scanned = %d, want 2", res.Scanned)
	}
	if res.Versions != nil {
		t.Errorf("expected nil Versions, got %v", res.Versions)
	}
	for _, v := range []string{"1.0.0", "1.1.0"} {
		if n := downloadCount(gets, v); n != 1 {
			t.Errorf("%s downloaded %d times, want 1", v, n)
		}
	}
	if sweep.Downloaded != 2 || sweep.Requested != 2 {
		t.Errorf("unexpected sweep counters: %+v", sweep)
	}
}

func TestFindOriginIncrementalReusesFreshCache(t *testing.T) {
	useTempCSSDir(t)

	seedCSS(t, "1.0.0", ".old {}")
	gets := incrementalServer(t, map[string]string{"1.1.0": ".old {}"}, nil)

	res, sweep := FindOriginIncremental(".missing", false, []string{"1.0.0", "1.1.0"}, SweepOptions{})

	if res.Found {
		t.Error("expected Found=false")
	}
	if n := downloadCount(gets, "1.0.0"); n != 0 {
		t.Errorf("fresh cached 1.0.0 downloaded %d times, want 0", n)
	}
	if n := downloadCount(gets, "1.1.0"); n != 1 {
		t.Errorf("1.1.0 downloaded %d times, want 1", n)
	}
	if sweep.Cached != 1 || sweep.Downloaded != 1 {
		t.Errorf("unexpected sweep counters: %+v", sweep)
	}
}

func TestFindOriginIncrementalUnavailableSkipped(t *testing.T) {
	useTempCSSDir(t)

	// 1.0.0 has no release. 1.1.0 serves the target.
	gets := incrementalServer(t, map[string]string{"1.1.0": ".messageBar {}"}, map[string]bool{"1.0.0": true})

	res, sweep := FindOriginIncremental(".messageBar", false, []string{"1.0.0", "1.1.0"}, SweepOptions{})

	if !res.Found || res.Introduced != "1.1.0" {
		t.Fatalf("expected Introduced=1.1.0, got found=%v introduced=%q", res.Found, res.Introduced)
	}
	if n := downloadCount(gets, "1.1.0"); n != 1 {
		t.Errorf("1.1.0 downloaded %d times, want 1", n)
	}
	if sweep.Unavailable != 1 {
		t.Errorf("Unavailable = %d, want 1", sweep.Unavailable)
	}
	if !stringsEqual(sweep.UnavailableVersions, []string{"1.0.0"}) {
		t.Errorf("UnavailableVersions = %v, want [1.0.0]", sweep.UnavailableVersions)
	}
}

func TestFindOriginIncrementalVariable(t *testing.T) {
	useTempCSSDir(t)

	seedCSS(t, "1.0.0", ":root { --old: red; }")
	incrementalServer(t, map[string]string{"1.1.0": ":root { --new: blue; }"}, nil)

	res, sweep := FindOriginIncremental("--new", true, []string{"1.0.0", "1.1.0"}, SweepOptions{})

	if !res.Found || res.Introduced != "1.1.0" {
		t.Fatalf("expected Introduced=1.1.0, got found=%v introduced=%q", res.Found, res.Introduced)
	}
	if res.Kind != "variable" {
		t.Errorf("Kind = %s, want variable", res.Kind)
	}
	if !stringsEqual(res.Versions, []string{"1.1.0"}) {
		t.Errorf("Versions = %v, want [1.1.0]", res.Versions)
	}
	if sweep.Cached != 1 || sweep.Downloaded != 1 {
		t.Errorf("unexpected sweep counters: %+v", sweep)
	}
}

func TestFindOriginIncrementalForceDownloadsCached(t *testing.T) {
	useTempCSSDir(t)

	seedCSS(t, "1.0.0", ".messageBar {}")
	gets := incrementalServer(t, map[string]string{"1.0.0": ".messageBar {}"}, nil)

	res, sweep := FindOriginIncremental(".messageBar", false, []string{"1.0.0"}, SweepOptions{Force: true})

	if !res.Found || res.Introduced != "1.0.0" {
		t.Fatalf("expected Introduced=1.0.0, got found=%v introduced=%q", res.Found, res.Introduced)
	}
	if n := downloadCount(gets, "1.0.0"); n != 1 {
		t.Errorf("1.0.0 downloaded %d times, want 1 with Force", n)
	}
	if sweep.Downloaded != 1 || sweep.Cached != 0 {
		t.Errorf("unexpected sweep counters: %+v", sweep)
	}
}

func TestFindOriginIncrementalEmptyVersions(t *testing.T) {
	useTempCSSDir(t)

	res, sweep := FindOriginIncremental(".foo", false, nil, SweepOptions{})

	if res.Found {
		t.Error("expected Found=false for empty versions")
	}
	if res.Scanned != 0 {
		t.Errorf("Scanned = %d, want 0", res.Scanned)
	}
	if sweep.Requested != 0 {
		t.Errorf("Requested = %d, want 0", sweep.Requested)
	}
}

func TestFindOriginIncrementalLogLines(t *testing.T) {
	useTempCSSDir(t)

	seedCSS(t, "1.0.0", ".old {}")
	incrementalServer(t, map[string]string{"1.1.0": ".old {}"}, nil)

	var logBuf bytes.Buffer
	FindOriginIncremental(".missing", false, []string{"1.0.0", "1.1.0"}, SweepOptions{Log: &logBuf})

	want := "[1/2] 1.0.0: cached\n[2/2] 1.1.0: downloaded\n"
	if logBuf.String() != want {
		t.Errorf("log = %q, want %q", logBuf.String(), want)
	}
}

func TestFindOriginIncrementalProgress(t *testing.T) {
	useTempCSSDir(t)

	seedCSS(t, "1.0.0", ".messageBar {}")

	calls := 0
	FindOriginIncremental(".messageBar", false, []string{"1.0.0"}, SweepOptions{
		Progress: func(r *SweepResult) {
			calls++
			if r.Cached != 1 {
				t.Errorf("progress Cached = %d, want 1", r.Cached)
			}
		},
	})
	if calls != 1 {
		t.Errorf("Progress called %d times, want 1", calls)
	}
}

func TestFindOriginIncrementalExpiredCacheDownloaded(t *testing.T) {
	useTempCSSDir(t)

	seedCSS(t, "1.0.0", ".messageBar { color: red; }")
	// Backdate the cached file so it falls outside the one day TTL.
	stamp := filepath.Join(CSSDir, "1.0.0", "app.css")
	old := time.Now().AddDate(-1, 0, 0)
	if err := os.Chtimes(stamp, old, old); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	gets := incrementalServer(t, map[string]string{"1.0.0": ".messageBar { color: red; }"}, nil)

	res, sweep := FindOriginIncremental(".messageBar", false, []string{"1.0.0"}, SweepOptions{CacheDays: 1})

	if !res.Found || res.Introduced != "1.0.0" {
		t.Fatalf("expected Introduced=1.0.0, got found=%v introduced=%q", res.Found, res.Introduced)
	}
	if n := downloadCount(gets, "1.0.0"); n != 1 {
		t.Errorf("expired 1.0.0 downloaded %d times, want 1", n)
	}
	if sweep.Downloaded != 1 || sweep.Cached != 0 {
		t.Errorf("unexpected sweep counters: %+v", sweep)
	}
}

func seedCSS(t *testing.T, version, css string) {
	t.Helper()

	dir := filepath.Join(CSSDir, version)
	if err := os.MkdirAll(dir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app.css"), []byte(css), 0644); err != nil {
		t.Fatal(err)
	}
}
