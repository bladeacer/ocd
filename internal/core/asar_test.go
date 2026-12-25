package core

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type asarFile struct {
	name string
	data string
}

func writeASAR(t *testing.T, files []asarFile) string {
	t.Helper()

	header := asarHeader{Files: make(map[string]asarEntry)}
	offset := 0
	for _, f := range files {
		header.Files[f.name] = asarEntry{
			Offset: fmt.Sprintf("%d", offset),
			Size:   len(f.data),
		}
		offset += len(f.data)
	}

	headerJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}

	dir := t.TempDir()
	asarPath := filepath.Join(dir, "test.asar")
	f, err := os.Create(asarPath)
	if err != nil {
		t.Fatalf("create asar: %v", err)
	}
	defer func() { _ = f.Close() }()

	if _, err := f.Write(make([]byte, 12)); err != nil {
		t.Fatalf("write padding: %v", err)
	}
	if err := binary.Write(f, binary.LittleEndian, uint32(len(headerJSON))); err != nil {
		t.Fatalf("write json size: %v", err)
	}
	if _, err := f.Write(headerJSON); err != nil {
		t.Fatalf("write header json: %v", err)
	}
	for _, fe := range files {
		if _, err := f.WriteString(fe.data); err != nil {
			t.Fatalf("write file data: %v", err)
		}
	}

	return asarPath
}

func TestExtractAppCSSFromASAR(t *testing.T) {
	asarPath := writeASAR(t, []asarFile{{"app.css", "Hello, World!"}})
	destPath := filepath.Join(filepath.Dir(asarPath), "app.css")

	if err := extractAppCSSFromASAR(asarPath, destPath); err != nil {
		t.Fatalf("extractAppCSSFromASAR error: %v", err)
	}

	data, err := os.ReadFile(destPath)
	if err != nil {
		t.Fatalf("read extracted css: %v", err)
	}
	if string(data) != "Hello, World!" {
		t.Errorf("expected 'Hello, World!', got '%s'", string(data))
	}
}

func TestExtractAppCSSFromASARMultiFile(t *testing.T) {
	asarPath := writeASAR(t, []asarFile{
		{"app.css", "body { color: red; }"},
		{"other", "junk"},
	})
	destPath := filepath.Join(filepath.Dir(asarPath), "app.css")

	if err := extractAppCSSFromASAR(asarPath, destPath); err != nil {
		t.Fatalf("extractAppCSSFromASAR error: %v", err)
	}

	data, _ := os.ReadFile(destPath)
	if string(data) != "body { color: red; }" {
		t.Errorf("unexpected content: %s", string(data))
	}
}

func TestExtractAppCSSFromASARNotFound(t *testing.T) {
	asarPath := writeASAR(t, []asarFile{{"other.css", "x"}})
	destPath := filepath.Join(filepath.Dir(asarPath), "app.css")

	err := extractAppCSSFromASAR(asarPath, destPath)
	if err == nil {
		t.Fatal("expected error for missing app.css")
	}
}

func TestExtractAppCSSFromASARLargeContent(t *testing.T) {
	data := strings.Repeat("x", 10000)
	asarPath := writeASAR(t, []asarFile{{"app.css", data}})
	destPath := filepath.Join(filepath.Dir(asarPath), "app.css")

	if err := extractAppCSSFromASAR(asarPath, destPath); err != nil {
		t.Fatalf("extractAppCSSFromASAR error: %v", err)
	}

	result, _ := os.ReadFile(destPath)
	if len(result) != 10000 {
		t.Errorf("expected 10000 bytes, got %d", len(result))
	}
}

func TestExtractAppCSSFromASAROffsetOrder(t *testing.T) {
	asarPath := writeASAR(t, []asarFile{
		{"a", "first"},
		{"app.css", "target"},
		{"b", "last"},
	})
	destPath := filepath.Join(filepath.Dir(asarPath), "app.css")

	if err := extractAppCSSFromASAR(asarPath, destPath); err != nil {
		t.Fatalf("extractAppCSSFromASAR error: %v", err)
	}

	data, _ := os.ReadFile(destPath)
	if string(data) != "target" {
		t.Errorf("expected 'target', got '%s'", string(data))
	}
}

func TestExtractAppCSSFromASAREmptyContent(t *testing.T) {
	asarPath := writeASAR(t, []asarFile{{"app.css", ""}})
	destPath := filepath.Join(filepath.Dir(asarPath), "app.css")

	if err := extractAppCSSFromASAR(asarPath, destPath); err != nil {
		t.Fatalf("extractAppCSSFromASAR error: %v", err)
	}
	data, _ := os.ReadFile(destPath)
	if len(data) != 0 {
		t.Errorf("expected empty file, got %d bytes", len(data))
	}
}

func TestExtractAppCSSFromASARTruncated(t *testing.T) {
	dir := t.TempDir()
	asarPath := filepath.Join(dir, "truncated.asar")
	f, err := os.Create(asarPath)
	if err != nil {
		t.Fatalf("create asar: %v", err)
	}
	_, _ = f.Write([]byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0})
	_ = f.Close()

	destPath := filepath.Join(dir, "app.css")
	err = extractAppCSSFromASAR(asarPath, destPath)
	if err == nil {
		t.Fatal("expected error for truncated asar")
	}
}

func TestExtractAppCSSFromASARHeaderTooLarge(t *testing.T) {
	// A header size beyond the cap must be rejected before any read.
	dir := t.TempDir()
	asarPath := filepath.Join(dir, "bad.asar")
	f, err := os.Create(asarPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(make([]byte, 12)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(f, binary.LittleEndian, uint32(asarMaxHeaderSize+1)); err != nil {
		t.Fatal(err)
	}

	if err := extractAppCSSFromASAR(asarPath, filepath.Join(dir, "out.css")); err == nil {
		t.Error("expected an invalid header size error")
	}
}

func TestExtractAppCSSFromASARTruncatedJSON(t *testing.T) {
	// The declared header size exceeds the bytes actually present, so the
	// JSON header read fails.
	dir := t.TempDir()
	asarPath := filepath.Join(dir, "short.asar")
	f, err := os.Create(asarPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(make([]byte, 12)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(f, binary.LittleEndian, uint32(512)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"files":{}}`); err != nil {
		t.Fatal(err)
	}

	if err := extractAppCSSFromASAR(asarPath, filepath.Join(dir, "out.css")); err == nil {
		t.Error("expected a truncated header read error")
	}
}

func TestExtractAppCSSFromASARBadJSON(t *testing.T) {
	// The declared header bytes are not valid JSON.
	dir := t.TempDir()
	asarPath := filepath.Join(dir, "junk.asar")
	f, err := os.Create(asarPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Write(make([]byte, 12)); err != nil {
		t.Fatal(err)
	}
	if err := binary.Write(f, binary.LittleEndian, uint32(8)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`not json`); err != nil {
		t.Fatal(err)
	}

	if err := extractAppCSSFromASAR(asarPath, filepath.Join(dir, "out.css")); err == nil {
		t.Error("expected a header parse error")
	}
}

func TestExtractAppCSSFromASARBaldOffset(t *testing.T) {
	// app.css is present but its offset string is not a number, so the
	// offset parse fails.
	asarPath := writeASAR(t, []asarFile{{name: "app.css", data: "body{}"}})
	data, err := os.ReadFile(asarPath)
	if err != nil {
		t.Fatal(err)
	}
	// Patch the offset field inside the JSON header. The replacement keeps
	// the byte length, so the declared header size stays correct.
	patched := strings.Replace(string(data), `"offset":"0"`, `"offset":"x"`, 1)
	if patched == string(data) {
		t.Fatal("expected to patch the offset field")
	}
	badPath := filepath.Join(t.TempDir(), "bad.asar")
	if err := os.WriteFile(badPath, []byte(patched), 0644); err != nil {
		t.Fatal(err)
	}

	if err := extractAppCSSFromASAR(badPath, filepath.Join(t.TempDir(), "out.css")); err == nil {
		t.Error("expected an offset parse error")
	}
}

func TestExtractAppCSSFromASARCreateOutputError(t *testing.T) {
	// The destination path sits inside a missing directory, so the output
	// create step fails.
	asarPath := writeASAR(t, []asarFile{{name: "app.css", data: "body{}"}})
	dest := filepath.Join(t.TempDir(), "missing-dir", "out.css")

	if err := extractAppCSSFromASAR(asarPath, dest); err == nil {
		t.Error("expected an output create error")
	}
}

func TestExtractAppCSSFromASARCopyError(t *testing.T) {
	// The injectable copy seam forces the section copy error branch.
	orig := copyASARSection
	copyASARSection = func(io.Writer, io.Reader) (int64, error) { return 0, os.ErrClosed }
	defer func() { copyASARSection = orig }()

	asarPath := writeASAR(t, []asarFile{{name: "app.css", data: "body{}"}})
	if err := extractAppCSSFromASAR(asarPath, filepath.Join(t.TempDir(), "out.css")); err == nil {
		t.Error("expected a section copy error")
	}
}
