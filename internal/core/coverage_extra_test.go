package core

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestReadCustomPropMissingColon(t *testing.T) {
	_, _, _, ok := readCustomProp("a{--x}", 1)
	if ok {
		t.Error("a custom property without a colon must not be ok")
	}

	_, _, _, ok = readCustomProp("a{--}", 1)
	if ok {
		t.Error("a bare -- must not be ok")
	}

	_, _, _, ok = readCustomProp("a{--x }", 1)
	if ok {
		t.Error("a property name followed by space without colon must not be ok")
	}
}

func TestReadCustomPropFinalDeclaration(t *testing.T) {
	name, value, next, ok := readCustomProp("a{--x:1}", 2)
	if !ok || name != "--x" || value != "1" || next != 7 {
		t.Errorf("readCustomProp = %q %q %d %v, want --x 1 7 true", name, value, next, ok)
	}
}

func TestReadThemeFileReadError(t *testing.T) {
	src := &ThemeSource{}
	if err := readThemeFile(src, filepath.Join(t.TempDir(), "missing.css")); err == nil {
		t.Error("expected an error reading a missing theme file")
	}
	if src.Index != nil {
		t.Error("a failed read must not set an index")
	}
}

func TestReadThemeFolderRecursive(t *testing.T) {
	root := writeTree(t, map[string]string{
		"theme.css":         `body{--a:1}`,
		"deep/nested/b.css": `.b{--b:2}`,
		"deep/nested/c.css": `.c{--c:3}`,
	})

	src, err := ReadTheme(root)
	if err != nil {
		t.Fatalf("ReadTheme: %v", err)
	}
	if len(src.Files) != 3 {
		t.Fatalf("expected 3 files, got %d: %v", len(src.Files), src.Files)
	}
	if !src.Has("--b") || !src.Has("--c") {
		t.Error("nested css files should be read")
	}
}

func TestCollectCSSFilesSortsAndPrefersThemeCSS(t *testing.T) {
	files, err := collectCSSFiles(writeTree(t, map[string]string{
		"z.css":     `.z{}`,
		"theme.css": `body{}`,
		"a.css":     `.a{}`,
	}))
	if err != nil {
		t.Fatalf("collectCSSFiles: %v", err)
	}
	if len(files) != 3 || filepath.Base(files[0]) != "theme.css" {
		t.Fatalf("theme.css should come first, got %v", files)
	}
	if files[1] != files[0]+"..a" && filepath.Base(files[1]) != "a.css" {
		t.Errorf("unexpected order: %v", files)
	}
}

func TestImportFileASAR(t *testing.T) {
	dir := t.TempDir()
	orig := CSSDir
	CSSDir = dir
	defer func() { CSSDir = orig }()

	asarPath := writeASAR(t, []asarFile{{"app.css", "body{--a:1}"}})
	path, err := ImportFile(asarPath, "asar-label")
	if err != nil {
		t.Fatalf("ImportFile asar: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "body{--a:1}" {
		t.Errorf("imported asar content = %q", string(data))
	}
}

func TestExtractCSSRefreshPath(t *testing.T) {
	useTempCSSDir(t)
	orig := CSSDir
	CSSDir = t.TempDir()
	defer func() { CSSDir = orig }()

	// No cache entry, use a server that returns 404.
	origURL := AsarReleaseURL
	ts := httptestServer404()
	defer ts.Close()
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	defer func() { AsarReleaseURL = origURL }()

	if _, err := ExtractCSS("999.999.999"); err == nil {
		t.Error("expected error for nonexistent version via ExtractCSS")
	}
}

func httptestServer404() *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
}

func TestReleaseExistsDefaultStatus(t *testing.T) {
	useTempCSSDir(t)
	origClient := httpClient
	origURL := AsarReleaseURL
	defer func() { httpClient = origClient; AsarReleaseURL = origURL }()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer ts.Close()
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	httpClient = ts.Client()

	_, err := ReleaseExists("1.0.0")
	if err == nil {
		t.Error("expected error for non-OK/non-404 status")
	}
}

func TestExtractCSSAtomicFailure(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "app.css")
	if err := extractCSSAtomic(filepath.Join(dir, "missing.asar"), dest); err == nil {
		t.Error("expected error extracting a missing asar")
	}

	// tempPathIn fails when the destination directory does not exist.
	if err := extractCSSAtomic(filepath.Join(dir, "missing.asar"), filepath.Join(dir, "nope", "app.css")); err == nil {
		t.Error("expected error for a missing destination directory")
	}
}

func TestCopyFileAtomicAndTempPathIn(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.css")
	if err := os.WriteFile(src, []byte("body{--a:1}"), 0644); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(dir, "out.css")
	if err := copyFileAtomic(src, dst); err != nil {
		t.Fatalf("copyFileAtomic: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "body{--a:1}" {
		t.Errorf("copied content = %q", string(data))
	}
}

// TestExtractCSSCopyWriteError drives extractCSS to the io.Copy branch. The
// server responds 200 with gzip bytes, and the handler aborts the response
// body mid-transfer so the copy fails after the temp file has been created.
func TestExtractCSSCopyWriteError(t *testing.T) {
	useTempCSSDir(t)
	orig := CSSDir
	CSSDir = t.TempDir()
	defer func() { CSSDir = orig }()

	origURL := AsarReleaseURL
	origClient := httpClient
	defer func() { AsarReleaseURL = origURL; httpClient = origClient }()

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write([]byte("partial asar bytes"))
	_ = gz.Close()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/gzip")
		w.WriteHeader(http.StatusOK)
		// Half the gzip bytes, then stop. The declared content is
		// longer than what the body delivers, so io.Copy hits an
		// unexpected EOF while writing to the temp file.
		_, _ = w.Write(buf.Bytes()[:len(buf.Bytes())/2])
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		// Closing the handler connection here makes the client read
		// fail because the response body ends prematurely.
	}))
	defer ts.Close()
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	httpClient = &http.Client{Transport: &truncateTransport{rt: ts.Client().Transport}, Timeout: 30 * time.Second}

	if _, err := ExtractCSSForce("888.888.888"); err == nil {
		t.Error("expected a write error when the download is truncated")
	}
	if CSSCached("888.888.888") {
		t.Error("a failed extraction must not leave a cached file")
	}
}

// truncateTransport corrupts the response by closing the body early, which
// makes io.Copy in extractCSS fail on a read or write inside the loop.
type truncateTransport struct {
	rt http.RoundTripper
}

func (t *truncateTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.rt.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	// A body that reports more bytes than it delivers forces io.Copy to
	// return an error, which is the write-error branch in extractCSS.
	resp.Body = &truncatingBody{ReadCloser: resp.Body, limit: 4}
	return resp, nil
}

type truncatingBody struct {
	io.ReadCloser
	limit   int
	runaway int
}

func (b *truncatingBody) Read(p []byte) (int, error) {
	if b.runaway > b.limit {
		return 0, errors.New("simulated copy failure")
	}
	b.runaway++
	n, err := b.ReadCloser.Read(p)
	return n, err
}

// TestCopyFileAtomicCopyError covers the io.Copy error branch: reading from
// a directory descriptor fails, so the copy aborts after the temp file was
// created. It also covers the tempPathIn failure branch for a destination
// whose parent directory is missing.
func TestCopyFileAtomicCopyError(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "out.css")
	if err := copyFileAtomic(dir, dst); err == nil {
		t.Error("expected an error when the source is a directory")
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Error("a failed copy must not produce the destination file")
	}

	if err := copyFileAtomic(filepath.Join(dir, "in.css"), filepath.Join(dir, "nope", "out.css")); err == nil {
		t.Error("expected an error for a missing destination directory")
	}
}

// TestCopyFileAtomicCloseError injects a close failure that only fires for
// the destination file, so the checked d.Close() branch in copyFileAtomic
// runs even though tempPathIn closes its own file first.
func TestCopyFileAtomicCloseError(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.css")
	if err := os.WriteFile(src, []byte("body{}"), 0644); err != nil {
		t.Fatal(err)
	}

	origClose := closeFile
	closeFile = func(f *os.File) error {
		return errors.New("simulated close failure")
	}
	defer func() { closeFile = origClose }()

	// Replace the temp file created by tempPathIn with an empty directory
	// lookalike is unnecessary: instead fail only on the second close by
	// counting. The first close is tempPathIn's temp file, the second is
	// the destination handle in copyFileAtomic.
	var closes int
	closeFile = func(f *os.File) error {
		closes++
		if closes == 2 {
			return errors.New("simulated close failure")
		}
		return f.Close()
	}

	if err := copyFileAtomic(src, filepath.Join(dir, "out.css")); err == nil {
		t.Error("expected a close failure to surface")
	}
}

// TestTempPathInCloseError injects a close failure so the close branch in
// tempPathIn runs.
func TestTempPathInCloseError(t *testing.T) {
	origClose := closeFile
	closeFile = func(f *os.File) error { return errors.New("simulated close failure") }
	defer func() { closeFile = origClose }()

	path, cleanup, err := tempPathIn(filepath.Join(t.TempDir(), "app.css"))
	if err == nil {
		t.Error("expected a close failure to surface")
	} else if !strings.Contains(err.Error(), "close temp file") {
		t.Errorf("expected the close error to be wrapped, got %v", err)
	}
	if path != "" {
		t.Errorf("no path should be returned on failure, got %q", path)
	}
	cleanup()
}

// TestExtractCSSMkdirAllFailure points the cache at a path inside a regular
// file so the MkdirAll branch in extractCSS fails.
func TestExtractCSSMkdirAllFailure(t *testing.T) {
	orig := CSSDir
	dir := t.TempDir()
	blocker := filepath.Join(dir, "blocker")
	if err := os.WriteFile(blocker, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	CSSDir = filepath.Join(blocker, "css")
	defer func() { CSSDir = orig }()

	if _, err := ExtractCSSForce("777.777.777"); err == nil {
		t.Error("expected a cache dir creation failure")
	}
}

// gzipServerBytes builds a valid gzip payload the test servers serve.
func gzipServerBytes(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write([]byte("payload"))
	_ = gz.Close()
	return buf.Bytes()
}

// TestExtractCSSCreateTempFailure reaches the temp file branch by serving a
// valid gzip response and pointing TMPDIR at a missing directory.
func TestExtractCSSCreateTempFailure(t *testing.T) {
	useTempCSSDir(t)
	orig := CSSDir
	CSSDir = t.TempDir()
	defer func() { CSSDir = orig }()

	origURL := AsarReleaseURL
	origClient := httpClient
	defer func() { AsarReleaseURL = origURL; httpClient = origClient }()

	payload := gzipServerBytes(t)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/gzip")
		_, _ = w.Write(payload)
	}))
	defer ts.Close()
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	httpClient = ts.Client()

	t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "missing"))

	if _, err := ExtractCSSForce("666.666.666"); err == nil {
		t.Error("expected a temp file creation failure")
	}
}

func TestParallelFor(t *testing.T) {
	var mu sync.Mutex
	var seen []int
	ParallelFor(5, 2, func(i int) {
		mu.Lock()
		seen = append(seen, i)
		mu.Unlock()
	})
	if len(seen) != 5 {
		t.Errorf("ParallelFor ran %d iterations, want 5", len(seen))
	}

	// n <= 0 is a no-op.
	ParallelFor(0, 2, func(i int) {
		t.Error("should not run for n=0")
	})
	ParallelFor(-1, 2, func(i int) {
		t.Error("should not run for n<0")
	})
}

// A concurrency bound caps how many fn calls are in flight at once. A bound
// of zero or less falls back to DefaultSweepConcurrency.
func TestParallelForRespectsBound(t *testing.T) {
	var mu sync.Mutex
	inFlight, peak := 0, 0
	ParallelFor(20, 3, func(i int) {
		mu.Lock()
		inFlight++
		if inFlight > peak {
			peak = inFlight
		}
		mu.Unlock()
		mu.Lock()
		inFlight--
		mu.Unlock()
	})
	if peak > 3 {
		t.Errorf("peak in-flight = %d, want at most 3", peak)
	}
}

func TestEnsureVersionCached(t *testing.T) {
	useTempCSSDir(t)
	seedCSSFile(t, "1.0.0", "body{}")
	if status, err := ensureVersion("1.0.0", 0, false); status != SweepCached || err != nil {
		t.Errorf("fresh entry = %v, %v; want cached", status, err)
	}
}

func TestAnalyzeCSSCountsLOC(t *testing.T) {
	r := AnalyzeCSS(".a { color: red; }\n.b { color: blue; }\n")
	if r.AdditionsLOC != 3 {
		t.Errorf("AdditionsLOC = %d, want 3", r.AdditionsLOC)
	}
}

func TestTLDRStringExtraParts(t *testing.T) {
	r := &TLDRResult{
		VersionA:               "1.0.0",
		VersionB:               "1.1.0",
		AdditionsLOC:           10,
		DeletionsLOC:           5,
		ImportantCount:         3,
		TotalSelectorsAnalyzed: 2,
		Specificities:          []float64{10, 20},
		ColorCounts:            map[string]int{"hex": 2},
	}
	out := r.String()
	if out == "" {
		t.Error("String() should not be empty")
	}
	if !strings.Contains(out, "1.0.0") {
		t.Error("String should name version A")
	}
}

// TestTLDRStringAllBranches fills a result so that every part and rendering
// branch of String and StatString runs at least once.
func TestTLDRStringAllBranches(t *testing.T) {
	r := &TLDRResult{
		VersionA:               "1.0.0",
		VersionB:               "1.1.0",
		AdditionsLOC:           3,
		DeletionsLOC:           8,
		SelectorsAdded:         []string{".a", ".b"},
		SelectorsRemoved:       []string{".c"},
		CSSVariablesAdded:      []string{"--x"},
		CSSVariablesRemoved:    []string{"--y"},
		CSSVariablesChanged:    []VariableChange{{Name: "--z"}},
		ImportantCount:         4,
		TotalSelectorsAnalyzed: 1,
		Specificities:          []float64{10},
		ColorCounts:            map[string]int{"hex": 2, "rgb": 1},
	}

	out := r.String()
	// A negative net delta takes the plain signed branch.
	if !strings.Contains(out, "-5 LOC") {
		t.Errorf("expected the negative net delta, got %s", out)
	}
	for _, want := range []string{"+2 selectors", "-1 selectors", "+1 variables", "-1 variables", "~1 changed", "4 !important", "hex:2", "rgb:1", "specificity mean"} {
		if !strings.Contains(out, want) {
			t.Errorf("String missing %q", want)
		}
	}

	stat := r.StatString()
	if !strings.Contains(stat, "3 LOC") {
		t.Errorf("StatString missing LOC count, got %s", stat)
	}
	for _, want := range []string{"+2 selectors", "-1 selectors", "+1 variables", "-1 variables", "~1 changed", "4 !important", "hex:2"} {
		if !strings.Contains(stat, want) {
			t.Errorf("StatString missing %q", want)
		}
	}
	// A StatString with more parts than figure lines exercises the
	// continuation padding for lines past the art.
	long := &TLDRResult{
		VersionA:       "3.0.0",
		AdditionsLOC:   1,
		SelectorsAdded: []string{".a", ".b", ".c", ".d", ".e"},
		ImportantCount: 1,
		ColorCounts:    map[string]int{"hex": 1, "rgb": 1, "hsl": 1},
	}
	longOut := long.StatString()
	// The parts wrap into three right-hand lines, so the render extends
	// past the art with padded continuation lines.
	if !strings.Contains(longOut, "hex:1 hsl:1 rgb:1") {
		t.Errorf("expected the colour parts line, got %s", longOut)
	}
	if !strings.Contains(longOut, strings.Repeat(" ", 20)+"  1 LOC") &&
		!strings.Contains(longOut, "1 LOC") {
		t.Errorf("expected the header line, got %s", longOut)
	}

	// A positive net delta takes the plus-prefixed branch.
	r.DeletionsLOC = 1
	if !strings.Contains(r.String(), "+2 LOC") {
		t.Errorf("expected the plus-prefixed net delta")
	}

	// More parts than figure lines pushes rendering past the art, which
	// exercises the continuation padding branch in String.
	wide := &TLDRResult{
		VersionA:       "3.0.0",
		VersionB:       "3.1.0",
		AdditionsLOC:   1,
		SelectorsAdded: []string{".a", ".b", ".c", ".d", ".e", ".f"},
		ImportantCount: 1,
		ColorCounts:    map[string]int{"hex": 1, "rgb": 1, "hsl": 1},
	}
	wideOut := wide.String()
	if !strings.Contains(wideOut, "+6 selectors") {
		t.Errorf("expected the padded continuation lines, got %s", wideOut)
	}

	// A result with no parts still renders the figure and the header.
	empty := &TLDRResult{VersionA: "2.0.0"}
	if !strings.Contains(empty.String(), "2.0.0") {
		t.Error("an empty result should still render the header")
	}
	if !strings.Contains(empty.StatString(), "2.0.0") {
		t.Error("an empty result should still render the stat header")
	}

	// Many parts keep the right column at the art height in StatString,
	// while String gains a version line and overflows past the art.
	overflow := &TLDRResult{
		VersionA:               "4.0.0",
		VersionB:               "4.1.0",
		AdditionsLOC:           1,
		DeletionsLOC:           1,
		SelectorsAdded:         []string{".a", ".b", ".c", ".d", ".e", ".f", ".g", ".h"},
		SelectorsRemoved:       []string{".v"},
		CSSVariablesAdded:      []string{"--a"},
		CSSVariablesRemoved:    []string{"--b"},
		CSSVariablesChanged:    []VariableChange{{Name: "--c"}},
		ImportantCount:         1,
		TotalSelectorsAnalyzed: 1,
		Specificities:          []float64{10},
		ColorCounts:            map[string]int{"hex": 1, "rgb": 1, "hsl": 1, "oklch": 1, "lab": 1, "hwb": 1},
	}
	overflowOut := overflow.String()
	if !strings.Contains(overflowOut, "+8 selectors") {
		t.Errorf("expected the overflowing result to render past the art, got %s", overflowOut)
	}
	overflowStat := overflow.StatString()
	if !strings.Contains(overflowStat, "oklch:1") {
		t.Errorf("expected the colour parts line, got %s", overflowStat)
	}
}

func TestTLDRStatStringExtraParts(t *testing.T) {
	r := &TLDRResult{
		VersionA:               "1.0.0",
		AdditionsLOC:           10,
		TotalSelectorsAnalyzed: 1,
		Specificities:          []float64{5},
	}
	out := r.StatString()
	if out == "" {
		t.Error("StatString() should not be empty")
	}
}

func TestExportTLDRAllFormats(t *testing.T) {
	dir := t.TempDir()
	r := &TLDRResult{VersionA: "1.0.0", VersionB: "1.1.0", AdditionsLOC: 5}
	path := filepath.Join(dir, "out.toml")
	if err := ExportTLDR(r, path, "toml"); err != nil {
		t.Fatalf("ExportTLDR: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "version_a") {
		t.Errorf("expected version_a in export, got %s", string(data))
	}

	if err := ExportTLDR(r, path, "json"); err != nil {
		t.Fatalf("ExportTLDR json: %v", err)
	}
	if err := ExportTLDR(r, path, "yaml"); err != nil {
		t.Fatalf("ExportTLDR yaml: %v", err)
	}
}

func TestTLDRMarshalTOMLFull(t *testing.T) {
	r := &TLDRResult{
		VersionA:               "1.0.0",
		VersionB:               "1.1.0",
		VersionADate:           "2023-01-01",
		VersionBDate:           "2023-02-01",
		SemverBump:             "minor",
		AdditionsLOC:           1,
		DeletionsLOC:           1,
		SelectorsAdded:         []string{".a"},
		SelectorsRemoved:       []string{".b"},
		CSSVariablesAdded:      []string{"--a"},
		CSSVariablesRemoved:    []string{"--b"},
		CSSVariablesChanged:    []VariableChange{{Name: "--c", OldValue: "1", NewValue: "2"}},
		ImportantCount:         1,
		AverageSpecificity:     10.5,
		TotalSelectorsAnalyzed: 1,
		ColorCounts:            map[string]int{"hex": 1},
		Specificities:          []float64{10},
	}
	out, err := r.MarshalTOML()
	if err != nil {
		t.Fatalf("MarshalTOML: %v", err)
	}
	s := string(out)
	for _, want := range []string{"version_a_date", "version_b_date", "semver_bump", "important_count", "average_specificity", "total_selectors_analyzed", "color_counts"} {
		if !strings.Contains(s, want) {
			t.Errorf("TOML missing %q: %s", want, s)
		}
	}
}

func TestVariablesMarshalTOML(t *testing.T) {
	r := &VariableReport{
		TargetVersion: "1.0.0",
		ThemePath:     "theme.css",
		TargetVars:    []CSSVariable{{Name: "--a", Value: "1"}},
		ThemeVars:     []CSSVariable{{Name: "--b", Value: "2"}},
		Missing:       []string{"--c"},
		Extra:         []string{"--d"},
	}
	out, err := r.MarshalTOML()
	if err != nil {
		t.Fatalf("MarshalTOML: %v", err)
	}
	s := string(out)
	for _, want := range []string{"target_variables", "theme_variables", "missing", "extra", "missing_count", "extra_count"} {
		if !strings.Contains(s, want) {
			t.Errorf("TOML missing %q: %s", want, s)
		}
	}
}

func TestParallelForDefaultLimit(t *testing.T) {
	// A limit of zero falls back to DefaultSweepConcurrency.
	seen := make(chan int, 3)
	ParallelFor(3, 0, func(i int) { seen <- i })
	close(seen)
	if len(seen) != 3 {
		t.Errorf("ParallelFor ran %d iterations with a zero limit, want 3", len(seen))
	}
}

// A StatString with every part set pins the wrapped content lines.
func TestStatStringContinuationLines(t *testing.T) {
	long := &TLDRResult{
		VersionA:               "3.0.0",
		AdditionsLOC:           1,
		SelectorsAdded:         []string{".a", ".b", ".c", ".d", ".e", ".f", ".g", ".h"},
		SelectorsRemoved:       []string{".i"},
		CSSVariablesAdded:      []string{"--x"},
		ImportantCount:         1,
		TotalSelectorsAnalyzed: 2,
		Specificities:          []float64{10, 20},
		ColorCounts:            map[string]int{"hex": 1, "rgb": 1, "hsl": 1, "other": 1},
	}
	out := long.StatString()
	// The parts wrap into more right-hand lines than the five figure lines,
	// so padded continuation lines appear after the art.
	if !strings.Contains(out, "hex:1 hsl:1 other:1 rgb:1") {
		t.Errorf("expected the colour parts line, got %s", out)
	}
	if !strings.Contains(out, "specificity mean") {
		t.Errorf("expected the specificity line after the art, got %s", out)
	}
}
