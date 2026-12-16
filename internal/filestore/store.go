package filestore

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

var ErrNotFound = errors.New("file not found")

var validIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

type Meta struct {
	Filename  string `json:"filename"`
	Mimetype  string `json:"mimetype"`
	CreatedAt int64  `json:"created_at"`
	ExpiresAt int64  `json:"expires_at"`
}

type Store struct {
	dir string
	now func() time.Time
}

func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{dir: dir, now: time.Now}, nil
}

func ValidID(id string) bool { return validIDRe.MatchString(id) }

func (s *Store) binPath(id string) string  { return filepath.Join(s.dir, id+".bin") }
func (s *Store) metaPath(id string) string { return filepath.Join(s.dir, id+".json") }

func (s *Store) Put(id, filename, mimetype string, content []byte, ttl time.Duration) error {
	if !ValidID(id) {
		return errors.New("invalid file id")
	}
	if ttl <= 0 {
		return errors.New("ttl must be positive")
	}
	now := s.now().Unix()
	meta := Meta{
		Filename:  filename,
		Mimetype:  mimetype,
		CreatedAt: now,
		ExpiresAt: now + int64(ttl/time.Second),
	}
	metaBytes, err := json.Marshal(meta)
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.binPath(id)+".tmp", content, 0o644); err != nil {
		return err
	}
	if err := os.WriteFile(s.metaPath(id)+".tmp", metaBytes, 0o644); err != nil {
		os.Remove(s.binPath(id) + ".tmp")
		return err
	}
	if err := os.Rename(s.binPath(id)+".tmp", s.binPath(id)); err != nil {
		return err
	}
	return os.Rename(s.metaPath(id)+".tmp", s.metaPath(id))
}

func (s *Store) readMeta(id string) (Meta, error) {
	var meta Meta
	b, err := os.ReadFile(s.metaPath(id))
	if err != nil {
		return meta, ErrNotFound
	}
	if err := json.Unmarshal(b, &meta); err != nil {
		return meta, ErrNotFound
	}
	if s.now().Unix() > meta.ExpiresAt {
		s.remove(id)
		return meta, ErrNotFound
	}
	return meta, nil
}

func (s *Store) remove(id string) {
	_ = os.Remove(s.binPath(id))
	_ = os.Remove(s.metaPath(id))
}

func (s *Store) Exists(id string) bool {
	if !ValidID(id) {
		return false
	}
	_, err := s.readMeta(id)
	return err == nil
}

func (s *Store) Get(id string) (Meta, []byte, error) {
	if !ValidID(id) {
		return Meta{}, nil, ErrNotFound
	}
	meta, err := s.readMeta(id)
	if err != nil {
		return Meta{}, nil, err
	}
	content, err := os.ReadFile(s.binPath(id))
	if err != nil {
		return Meta{}, nil, ErrNotFound
	}
	return meta, content, nil
}
