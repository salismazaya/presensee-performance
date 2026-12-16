package filestore

import (
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPutGetRoundtrip(t *testing.T) {
	s := newTestStore(t)
	if err := s.Put("rekap-abc", "Rekap X.pdf", "application/pdf", []byte("%PDF-1"), 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if !s.Exists("rekap-abc") {
		t.Fatal("Exists false after Put")
	}
	meta, content, err := s.Get("rekap-abc")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Filename != "Rekap X.pdf" || meta.Mimetype != "application/pdf" || string(content) != "%PDF-1" {
		t.Fatalf("unexpected: %+v %q", meta, content)
	}
}

func TestExpiredFileRemoved(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	if err := s.Put("rekap-x", "a.pdf", "application/pdf", []byte("x"), 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	s.now = func() time.Time { return now.Add(25 * time.Hour) }
	if _, _, err := s.Get("rekap-x"); err != ErrNotFound {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if s.Exists("rekap-x") {
		t.Fatal("expired file still exists")
	}
}

func TestInvalidIDsRejected(t *testing.T) {
	s := newTestStore(t)
	for _, id := range []string{"../x", "a/b", "a b", ""} {
		if err := s.Put(id, "f", "text/plain", []byte("x"), time.Hour); err == nil {
			t.Fatalf("Put accepted invalid id %q", id)
		}
		if _, _, err := s.Get(id); err != ErrNotFound {
			t.Fatalf("Get(%q) err = %v", id, err)
		}
	}
}
