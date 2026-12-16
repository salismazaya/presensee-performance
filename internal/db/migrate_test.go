package db

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
)

func TestMigrateUpAllAndDown(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()

	ran, err := MigrateUp(ctx, s, MigrationsFS())
	if err != nil {
		t.Fatal(err)
	}
	if len(ran) != 1 || ran[0] != 1 {
		t.Fatalf("ran = %v", ran)
	}

	// idempotent
	ran2, err := MigrateUp(ctx, s, MigrationsFS())
	if err != nil {
		t.Fatal(err)
	}
	if len(ran2) != 0 {
		t.Fatalf("second up ran = %v", ran2)
	}

	var name string
	if err := s.Read(func(q DBTX) error {
		return q.QueryRowContext(ctx, `SELECT name FROM sqlite_master WHERE type='table' AND name='users'`).Scan(&name)
	}); err != nil {
		t.Fatalf("users table missing: %v", err)
	}

	// users, kelas, siswa, absensi untuk uji constraint
	if err := s.Write(func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO users (username, password, date_joined) VALUES ('u', 'x', 1)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO kelas (name) VALUES ('X-1')`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO siswa (fullname, kelas_id) VALUES ('S', 1)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}

	// absensi tunggu tanpa wait_expired_at harus gagal (CHECK constraint)
	err = s.Write(func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO absensi (date, siswa_id, created_at, updated_at, _status) VALUES ('2026-03-21', 1, 1, 1, 'tunggu')`)
		return err
	})
	if err == nil {
		t.Fatal("expected CHECK constraint error for tunggu without wait_expired_at")
	}

	// absensi valid lalu duplikat gagal
	if err := s.Write(func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO absensi (date, siswa_id, created_at, updated_at, _status, wait_expired_at) VALUES ('2026-03-21', 1, 1, 1, 'tunggu', 9999999999)`)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	err = s.Write(func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO absensi (date, siswa_id, created_at, updated_at, _status) VALUES ('2026-03-21', 1, 1, 1, 'hadir')`)
		return err
	})
	if err == nil {
		t.Fatal("expected UNIQUE(date,siswa_id) error")
	}

	reverted, err := MigrateDown(ctx, s, MigrationsFS(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(reverted) != 1 || reverted[0] != 1 {
		t.Fatalf("reverted = %v", reverted)
	}
	var remaining int
	if err := s.Read(func(q DBTX) error {
		return q.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&remaining)
	}); err != nil {
		t.Fatal(err)
	}
	if remaining != 0 {
		t.Fatalf("schema_migrations remaining = %d", remaining)
	}
}

func TestCreateMigration(t *testing.T) {
	dir := t.TempDir()
	if _, _, err := CreateMigration(dir, "add_foo"); err != nil {
		t.Fatal(err)
	}
	up, down, err := CreateMigration(dir, "add_bar")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(up) != "0002_add_bar.up.sql" {
		t.Fatalf("up = %s", up)
	}
	if filepath.Base(down) != "0002_add_bar.down.sql" {
		t.Fatalf("down = %s", down)
	}
	data, err := os.ReadFile(up)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) != 0 {
		t.Fatalf("generated up migration should be empty, got %q", data)
	}
	if _, _, err := CreateMigration(dir, "Bad-Name"); err == nil {
		t.Fatal("expected invalid name error")
	}
}

func TestLoadMigrationsRequiresPair(t *testing.T) {
	fsys := fstest.MapFS{
		"0001_a.up.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
	}
	if _, err := LoadMigrations(fsys); err == nil {
		t.Fatal("expected missing down error")
	}
}
