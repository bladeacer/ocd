package cache

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClearRemovesEveryEntry(t *testing.T) {
	dir := t.TempDir()
	s := &Store{dir: dir}

	if err := s.Set("a", "one"); err != nil {
		t.Fatal(err)
	}
	if err := s.Set("b", "two"); err != nil {
		t.Fatal(err)
	}

	if err := s.Clear(); err != nil {
		t.Fatalf("Clear: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("expected an empty directory, got %d entries", len(entries))
	}
}

func TestClearOnMissingDirectory(t *testing.T) {
	s := &Store{dir: filepath.Join(t.TempDir(), "gone")}
	if err := s.Clear(); err != nil {
		t.Errorf("clearing a missing directory should be a no-op, got %v", err)
	}
}

func TestNewCreatesTheDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "nested", "cache")

	orig := CacheDir
	CacheDir = dir
	defer func() { CacheDir = orig }()

	s, err := New(time.Hour)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Errorf("New should create %q", dir)
	}
	if s.dir != dir {
		t.Errorf("dir = %q, want %q", s.dir, dir)
	}
}

func TestStaleEntry(t *testing.T) {
	dir := t.TempDir()
	s := &Store{dir: dir}

	type data struct {
		Name string `json:"name"`
	}
	if err := s.Set("old", data{Name: "x"}); err != nil {
		t.Fatal(err)
	}

	// Rewrite the entry with an old timestamp.
	path := filepath.Join(dir, "old.json")
	if err := os.WriteFile(path,
		[]byte(`{"data":{"name":"x"},"timestamp":"2000-01-01T00:00:00Z"}`), 0644); err != nil {
		t.Fatal(err)
	}

	shortLived := &Store{dir: dir, ttl: time.Hour}
	var out data
	if err := shortLived.Get("old", &out); err != ErrCacheStale {
		t.Errorf("Get with a one hour ttl = %v, want ErrCacheStale", err)
	}

	forever := &Store{dir: dir}
	if err := forever.Get("old", &out); err != nil {
		t.Errorf("a zero ttl should never go stale, got %v", err)
	}
}

func TestGetOnCorruptEntry(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("not json"), 0644); err != nil {
		t.Fatal(err)
	}

	s := &Store{dir: dir}
	var out string
	if err := s.Get("bad", &out); err == nil {
		t.Error("expected an error for a corrupt entry")
	}
}

func TestDeleteMissingKey(t *testing.T) {
	s := &Store{dir: t.TempDir()}
	if err := s.Delete("nope"); err != nil {
		t.Errorf("deleting a missing key should be a no-op, got %v", err)
	}
}

func TestSetRejectsUnmarshalableValue(t *testing.T) {
	s := &Store{dir: t.TempDir()}
	if err := s.Set("bad", make(chan int)); err == nil {
		t.Error("expected an error for a value that cannot be marshalled")
	}
}

func TestGetReadErrorOtherThanNotExist(t *testing.T) {
	// A directory in place of the cache file makes os.ReadFile fail with an
	// error that is not ErrNotExist, so the plain error branch runs.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "d.json"), 0755); err != nil {
		t.Fatal(err)
	}
	s := &Store{dir: dir}
	var out string
	if err := s.Get("d", &out); err == nil {
		t.Error("expected an error when the cache path is a directory")
	}
}

func TestClearRemoveError(t *testing.T) {
	// A non-empty subdirectory inside the cache dir cannot be removed by
	// os.Remove, so the per-entry remove error branch runs.
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sub, "inner"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	s := &Store{dir: dir}
	if err := s.Clear(); err == nil {
		t.Error("expected an error when an entry cannot be removed")
	}
}

func TestClearOpenError(t *testing.T) {
	// A cache path that exists but cannot be opened as a directory makes
	// os.Open fail with a non-NotExist error, so the plain error branch runs.
	s := &Store{dir: filepath.Join(t.TempDir(), "blocked")}
	if err := os.Mkdir(s.dir, 0000); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear(); err == nil {
		t.Error("expected an error when the cache directory cannot be opened")
	}
}

func TestNewMkdirAllError(t *testing.T) {
	// A file in the way of the cache directory makes MkdirAll fail, so the
	// error branch of New runs.
	dir := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(dir, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	orig := CacheDir
	CacheDir = filepath.Join(dir, "nested", "cache")
	defer func() { CacheDir = orig }()

	if _, err := New(time.Hour); err == nil {
		t.Error("expected an error when the cache directory cannot be created")
	}
}

func TestClearReaddirError(t *testing.T) {
	// A file in place of the cache directory lets os.Open succeed but
	// Readdirnames fail, so the readdir error branch runs.
	s := &Store{dir: filepath.Join(t.TempDir(), "file.json")}
	if err := os.WriteFile(s.dir, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := s.Clear(); err == nil {
		t.Error("expected an error when the cache directory is a file")
	}
}

func TestSetSecondMarshalError(t *testing.T) {
	// The entry wrapper marshal cannot fail with normal inputs, so the
	// injectable seam forces the branch.
	orig := marshalEntry
	marshalEntry = func(Entry) ([]byte, error) { return nil, errors.New("boom") }
	defer func() { marshalEntry = orig }()

	s := &Store{dir: t.TempDir()}
	if err := s.Set("x", "v"); err == nil {
		t.Error("expected an error from the entry marshal step")
	}
}

func TestNewWithDirSkipsCreation(t *testing.T) {
	// The explicit-directory constructor must not create the directory and
	// must store the path as given.
	missing := filepath.Join(t.TempDir(), "not-created")
	s := NewWithDir(missing, time.Hour)
	if s.dir != missing {
		t.Errorf("dir = %q, want %q", s.dir, missing)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Error("NewWithDir should not create the directory")
	}
}
