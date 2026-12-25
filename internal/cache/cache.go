package cache

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

var CacheDir = ".obsidian_cache"

var (
	ErrCacheMiss  = errors.New("cache miss")
	ErrCacheStale = errors.New("cache stale")
)

type Entry struct {
	Data      json.RawMessage `json:"data"`
	Timestamp time.Time       `json:"timestamp"`
}

type Store struct {
	dir string
	ttl time.Duration
}

func New(ttl time.Duration) (*Store, error) {
	s := &Store{
		dir: CacheDir,
		ttl: ttl,
	}
	if err := os.MkdirAll(s.dir, 0755); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *Store) path(name string) string {
	return filepath.Join(s.dir, name+".json")
}

func (s *Store) Get(name string, v interface{}) error {
	p := s.path(name)
	data, err := os.ReadFile(p)
	if err != nil {
		if os.IsNotExist(err) {
			return ErrCacheMiss
		}
		return err
	}
	var entry Entry
	if err := json.Unmarshal(data, &entry); err != nil {
		return err
	}
	if s.ttl > 0 && time.Since(entry.Timestamp) > s.ttl {
		return ErrCacheStale
	}
	return json.Unmarshal(entry.Data, v)
}

// marshalEntry is a variable so tests can inject a failure into the second
// marshal step of Set, which cannot fail with normal inputs.
var marshalEntry = func(e Entry) ([]byte, error) { return json.Marshal(e) }

func (s *Store) Set(name string, v interface{}) error {
	p := s.path(name)
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	entry := Entry{
		Data:      json.RawMessage(data),
		Timestamp: time.Now(),
	}
	out, err := marshalEntry(entry)
	if err != nil {
		return err
	}
	return os.WriteFile(p, out, 0644)
}

func (s *Store) Delete(name string) error {
	p := s.path(name)
	err := os.Remove(p)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *Store) Clear() error {
	d, err := os.Open(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer func() { _ = d.Close() }()
	names, err := d.Readdirnames(-1)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := os.Remove(filepath.Join(s.dir, name)); err != nil {
			return err
		}
	}
	return nil
}

// NewWithDir builds a Store rooted at an explicit directory. It skips the
// directory creation so tests can point at a path that cannot be written.
func NewWithDir(dir string, ttl time.Duration) *Store {
	return &Store{dir: dir, ttl: ttl}
}
