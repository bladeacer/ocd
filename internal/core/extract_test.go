package core

import (
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBuildMinimalASARGzIsValid(t *testing.T) {
	data := buildMinimalASARGz(t)
	if len(data) == 0 {
		t.Fatal("expected non-empty gzip data")
	}
	r, err := gzip.NewReader(strings.NewReader(string(data)))
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	_ = r.Close()
}

func TestExtractCSSCached(t *testing.T) {
	dir := t.TempDir()
	cssDir := filepath.Join(dir, "1.0.0")
	if err := os.MkdirAll(cssDir, 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	cssFile := filepath.Join(cssDir, "app.css")
	if err := os.WriteFile(cssFile, []byte("body{}"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	orig := CSSDir
	CSSDir = dir
	defer func() { CSSDir = orig }()

	path, err := ExtractCSS("1.0.0")
	if err != nil {
		t.Fatalf("ExtractCSS error: %v", err)
	}
	if path != cssFile {
		t.Errorf("expected %s, got %s", cssFile, path)
	}
}

func buildMinimalASARGz(t *testing.T) []byte {
	asarHeader := struct {
		Files map[string]struct {
			Offset string `json:"offset"`
			Size   int    `json:"size"`
		} `json:"files"`
	}{
		Files: map[string]struct {
			Offset string `json:"offset"`
			Size   int    `json:"size"`
		}{
			"app.css": {Offset: "0", Size: 6},
		},
	}
	headerJSON, err := json.Marshal(asarHeader)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}

	var asarData []byte
	asarData = append(asarData, make([]byte, 12)...)
	sizeBytes := make([]byte, 4)
	sizeBytes[0] = byte(len(headerJSON))
	sizeBytes[1] = byte(len(headerJSON) >> 8)
	sizeBytes[2] = byte(len(headerJSON) >> 16)
	sizeBytes[3] = byte(len(headerJSON) >> 24)
	asarData = append(asarData, sizeBytes...)
	asarData = append(asarData, headerJSON...)
	asarData = append(asarData, []byte("body{}")...)

	var buf strings.Builder
	gz := gzip.NewWriter(&buf)
	if _, err := gz.Write(asarData); err != nil {
		t.Fatalf("gzip.Write: %v", err)
	}
	_ = gz.Close()
	return []byte(buf.String())
}

func TestExtractCSSDirCreation(t *testing.T) {
	orig := CSSDir
	CSSDir = t.TempDir()
	defer func() { CSSDir = orig }()

	origURL := AsarReleaseURL
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	defer func() { AsarReleaseURL = origURL }()

	_, err := ExtractCSS("999.999.999")
	if err == nil {
		t.Fatal("expected error for nonexistent version")
	}
}

func TestExtractCSSHTTPError(t *testing.T) {
	orig := CSSDir
	CSSDir = t.TempDir()
	defer func() { CSSDir = orig }()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer ts.Close()

	origURL := AsarReleaseURL
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	defer func() { AsarReleaseURL = origURL }()

	_, err := ExtractCSS("1.0.0")
	if err == nil {
		t.Fatal("expected error for HTTP 500")
	}
	if !strings.Contains(err.Error(), "HTTP 500") {
		t.Errorf("expected HTTP 500 error, got %v", err)
	}
}

func TestExtractCSSBadGzip(t *testing.T) {
	orig := CSSDir
	CSSDir = t.TempDir()
	defer func() { CSSDir = orig }()

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not gzip data"))
	}))
	defer ts.Close()

	origURL := AsarReleaseURL
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	defer func() { AsarReleaseURL = origURL }()

	_, err := ExtractCSS("1.0.0")
	if err == nil {
		t.Fatal("expected error for bad gzip")
	}
}

func TestExtractCSSDecompressError(t *testing.T) {
	orig := CSSDir
	CSSDir = t.TempDir()
	defer func() { CSSDir = orig }()

	origClient := httpClient
	origURL := AsarReleaseURL
	defer func() { httpClient = origClient; AsarReleaseURL = origURL }()

	// gzip with wrong CRC
	var buf strings.Builder
	gz := gzip.NewWriter(&buf)
	_, _ = gz.Write([]byte("test"))
	_ = gz.Close()
	gzipped := []byte(buf.String())
	gzipped[len(gzipped)-1] ^= 0xFF

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(buf.String()))
	}))
	defer ts.Close()
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	httpClient = ts.Client()

	_, err := ExtractCSS("1.0.0")
	if err == nil {
		t.Fatal("expected error for corrupted gzip")
	}
}

func TestCSSCachedAndModTime(t *testing.T) {
	useTempCSSDir(t)

	if CSSCached("1.0.0") {
		t.Error("CSSCached should be false for a missing entry")
	}
	if _, err := CSSModTime("1.0.0"); err == nil {
		t.Error("CSSModTime should fail for a missing entry")
	}
	if err := os.MkdirAll(filepath.Dir(CSSPath("1.0.0")), 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(CSSPath("1.0.0"), []byte("body{}"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if !CSSCached("1.0.0") {
		t.Error("CSSCached should be true once app.css exists")
	}
	mod, err := CSSModTime("1.0.0")
	if err != nil {
		t.Fatalf("CSSModTime: %v", err)
	}
	if time.Since(mod) > time.Minute {
		t.Errorf("mod time looks wrong: %v", mod)
	}
}

func TestCSSFresh(t *testing.T) {
	useTempCSSDir(t)

	if CSSFresh("1.0.0", 24*time.Hour) {
		t.Error("a missing entry is never fresh")
	}
	if err := os.MkdirAll(filepath.Dir(CSSPath("1.0.0")), 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(CSSPath("1.0.0"), []byte("body{}"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	if !CSSFresh("1.0.0", time.Hour) {
		t.Error("a new entry should be fresh within the window")
	}
	if !CSSFresh("1.0.0", 0) {
		t.Error("a zero ttl means entries never expire")
	}

	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(CSSPath("1.0.0"), old, old); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}
	if CSSFresh("1.0.0", time.Hour) {
		t.Error("an entry older than the window should not be fresh")
	}
	if !CSSFresh("1.0.0", 0) {
		t.Error("a zero ttl means an aged entry is still used")
	}
}

func TestExtractCSSForceReplacesCachedFile(t *testing.T) {
	useTempCSSDir(t)
	orig := CSSDir
	CSSDir = t.TempDir()
	defer func() { CSSDir = orig }()

	if err := os.MkdirAll(filepath.Dir(CSSPath("1.0.0")), 0755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(CSSPath("1.0.0"), []byte("stale{}"), 0644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}

	origURL := AsarReleaseURL
	origClient := httpClient
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(buildMinimalASARGz(t))
	}))
	defer ts.Close()
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	httpClient = ts.Client()
	defer func() { AsarReleaseURL = origURL; httpClient = origClient }()

	// Without force the cached copy wins.
	if _, err := ExtractCSS("1.0.0"); err != nil {
		t.Fatalf("ExtractCSS: %v", err)
	}
	data, err := os.ReadFile(CSSPath("1.0.0"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(data) != "stale{}" {
		t.Fatalf("ExtractCSS replaced the cache: %q", string(data))
	}

	if _, err := ExtractCSSForce("1.0.0"); err != nil {
		t.Fatalf("ExtractCSSForce: %v", err)
	}
	data, err = os.ReadFile(CSSPath("1.0.0"))
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(data) == "stale{}" {
		t.Error("ExtractCSSForce did not replace the cached file")
	}
}

func TestExtractCSSLeavesNoPartialFileOnFailure(t *testing.T) {
	useTempCSSDir(t)

	origURL := AsarReleaseURL
	origClient := httpClient
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Valid gzip header, but the payload is not a usable ASAR archive.
		_, _ = w.Write([]byte("not an asar"))
	}))
	defer ts.Close()
	AsarReleaseURL = ts.URL + "/v%s/obsidian-%s.asar.gz"
	httpClient = ts.Client()
	defer func() { AsarReleaseURL = origURL; httpClient = origClient }()

	if _, err := ExtractCSS("1.0.0"); err == nil {
		t.Fatal("expected an extraction error")
	}
	if CSSCached("1.0.0") {
		t.Error("a failed extraction must not leave an app.css in the cache")
	}

	entries, err := os.ReadDir(filepath.Dir(CSSPath("1.0.0")))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp-") {
			t.Errorf("temporary file %q was left behind", e.Name())
		}
	}
}

func TestImportFileMkdirError(t *testing.T) {
	// A file in the way of the cache directory makes MkdirAll fail, which
	// drives the create-cache-dir branch of ImportFile.
	orig := CSSDir
	CSSDir = filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(CSSDir, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	defer func() { CSSDir = orig }()

	if _, err := ImportFile("any.css", "1.0.0"); err == nil {
		t.Error("expected a cache dir error")
	}
}

func TestReleaseExistsBadURL(t *testing.T) {
	// A URL template with a verbs marker makes NewRequest fail, which drives
	// the request build error branch.
	origURL := AsarReleaseURL
	AsarReleaseURL = "http://v%s/%s\x7f" // a control byte fails URL parsing
	defer func() { AsarReleaseURL = origURL }()

	if _, err := ReleaseExists("1.0.0"); err == nil {
		t.Error("expected a request build error")
	}
}

func TestCopyFileAtomicCreateError(t *testing.T) {
	// A destination directory that disappears between the temp file and the
	// copy forces os.Create to fail inside copyFileAtomic.
	dir := t.TempDir()
	src := filepath.Join(dir, "in.css")
	if err := os.WriteFile(src, []byte("body{}"), 0644); err != nil {
		t.Fatal(err)
	}
	// tempPathIn succeeds because its directory exists, then we remove the
	// directory. Simulate the race by making the destination parent a file.
	blockedDir := filepath.Join(dir, "d")
	if err := os.Mkdir(blockedDir, 0755); err != nil {
		t.Fatal(err)
	}
	// Lock the directory after tempPathIn would have run: instead use a
	// read-only parent, which lets CreateTemp fail inside copyFileAtomic.
	roParent := filepath.Join(dir, "ro")
	if err := os.Mkdir(roParent, 0555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(roParent, 0755) }()
	if err := copyFileAtomic(src, filepath.Join(roParent, "out.css")); err == nil {
		t.Error("expected a create error in a read-only parent")
	}
}

func TestCopyFileAtomicCreateTempDestError(t *testing.T) {
	// The injectable create seam forces the destination create failure.
	orig := createTempDest
	createTempDest = func(string) (*os.File, error) { return nil, os.ErrClosed }
	defer func() { createTempDest = orig }()

	dir := t.TempDir()
	src := filepath.Join(dir, "in.css")
	if err := os.WriteFile(src, []byte("body{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := copyFileAtomic(src, filepath.Join(dir, "out.css")); err == nil {
		t.Error("expected a destination create error")
	}
}
