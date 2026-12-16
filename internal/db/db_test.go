package db

import (
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"
)

func openTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestReadConcurrent(t *testing.T) {
	s := openTestStore(t)
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	done := make(chan struct{}, 2)

	for i := 0; i < 2; i++ {
		go func() {
			_ = s.Read(func(_ DBTX) error {
				entered <- struct{}{}
				<-release
				return nil
			})
			done <- struct{}{}
		}()
	}

	for i := 0; i < 2; i++ {
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			t.Fatal("readers did not run concurrently")
		}
	}
	close(release)
	for i := 0; i < 2; i++ {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("readers did not finish")
		}
	}
}

func TestWriteBlocksRead(t *testing.T) {
	s := openTestStore(t)
	// needs a table for Write to succeed
	if err := s.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	inWrite := make(chan struct{})
	release := make(chan struct{})
	writerDone := make(chan struct{})
	readerDone := make(chan struct{})

	go func() {
		_ = s.Write(func(tx *sql.Tx) error {
			close(inWrite)
			<-release
			return nil
		})
		close(writerDone)
	}()

	<-inWrite
	go func() {
		_ = s.Read(func(_ DBTX) error { return nil })
		close(readerDone)
	}()

	select {
	case <-readerDone:
		t.Fatal("read ran while write held the lock")
	case <-time.After(150 * time.Millisecond):
	}

	close(release)
	<-writerDone
	select {
	case <-readerDone:
	case <-time.After(2 * time.Second):
		t.Fatal("reader did not run after writer finished")
	}
}

func TestWriteRollbackOnError(t *testing.T) {
	s := openTestStore(t)
	if err := s.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`CREATE TABLE t (id INTEGER PRIMARY KEY)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	want := errors.New("boom")
	err := s.Write(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO t (id) VALUES (1)`); err != nil {
			return err
		}
		return want
	})
	if !errors.Is(err, want) {
		t.Fatalf("err = %v", err)
	}

	var count int
	if err := s.Read(func(q DBTX) error {
		return q.QueryRowContext(t.Context(), `SELECT COUNT(*) FROM t`).Scan(&count)
	}); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("count = %d, want 0", count)
	}
}
