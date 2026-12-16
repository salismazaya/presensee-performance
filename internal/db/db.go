package db

import (
	"context"
	"database/sql"
	"fmt"
	"sync"

	_ "modernc.org/sqlite"
)

type DBTX interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Store wraps SQLite with a process-wide RWMutex: many concurrent reads,
// one exclusive writer that also blocks readers.
type Store struct {
	DB *sql.DB
	mu sync.RWMutex
}

func DSN(path string) string {
	return fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)", path)
}

func Open(path string) (*Store, error) {
	sqlDB, err := sql.Open("sqlite", DSN(path))
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxOpenConns(16)
	if err := sqlDB.Ping(); err != nil {
		sqlDB.Close()
		return nil, err
	}
	return &Store{DB: sqlDB}, nil
}

func (s *Store) Close() error { return s.DB.Close() }

// Read takes RLock so multiple readers can run concurrently.
func (s *Store) Read(fn func(DBTX) error) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return fn(s.DB)
}

// Write takes the exclusive Lock so it blocks all other readers and writers.
// Never call Read/Write inside fn: that deadlocks.
func (s *Store) Write(fn func(*sql.Tx) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
