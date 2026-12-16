package db

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var embeddedMigrations embed.FS

// MigrationsFS returns the embedded migration files (server runtime).
func MigrationsFS() fs.FS {
	sub, err := fs.Sub(embeddedMigrations, "migrations")
	if err != nil {
		panic(err)
	}
	return sub
}

type Migration struct {
	Version int
	Name    string
	Up      string
	Down    string
}

var (
	upNameRe   = regexp.MustCompile(`^(\d{4})_(.+)\.up\.sql$`)
	downNameRe = regexp.MustCompile(`^(\d{4})_(.+)\.down\.sql$`)
	migNameRe  = regexp.MustCompile(`^[a-z0-9_]+$`)
	anyVerRe   = regexp.MustCompile(`^(\d{4})_`)
)

func LoadMigrations(fsys fs.FS) ([]Migration, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	ups := map[int]string{}
	downs := map[int]string{}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if m := upNameRe.FindStringSubmatch(name); m != nil {
			ver, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, err
			}
			if _, dup := ups[ver]; dup {
				return nil, fmt.Errorf("duplicate migration version %d", ver)
			}
			ups[ver] = name
			continue
		}
		if m := downNameRe.FindStringSubmatch(name); m != nil {
			ver, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, err
			}
			downs[ver] = name
			continue
		}
	}
	byVer := map[int]*Migration{}
	for ver, name := range ups {
		m := upNameRe.FindStringSubmatch(name)
		downName, ok := downs[ver]
		if !ok {
			return nil, fmt.Errorf("missing down migration for %04d_%s", ver, m[2])
		}
		up, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		down, err := fs.ReadFile(fsys, downName)
		if err != nil {
			return nil, err
		}
		byVer[ver] = &Migration{Version: ver, Name: m[2], Up: string(up), Down: string(down)}
	}
	for ver := range downs {
		if _, ok := ups[ver]; !ok {
			return nil, fmt.Errorf("down migration without up: %s", downs[ver])
		}
	}
	out := make([]Migration, 0, len(byVer))
	for _, m := range byVer {
		out = append(out, *m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Version < out[j].Version })
	return out, nil
}

func EnsureMigrationsTable(ctx context.Context, store *Store) error {
	return store.Write(func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			name TEXT NOT NULL,
			applied_at INTEGER NOT NULL
		)`)
		return err
	})
}

func AppliedVersions(ctx context.Context, store *Store) ([]int, error) {
	var versions []int
	err := store.Read(func(q DBTX) error {
		rows, err := q.QueryContext(ctx, `SELECT version FROM schema_migrations ORDER BY version`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var v int
			if err := rows.Scan(&v); err != nil {
				return err
			}
			versions = append(versions, v)
		}
		return rows.Err()
	})
	if err != nil {
		// table might not exist yet
		if strings.Contains(err.Error(), "no such table") {
			return nil, nil
		}
		return nil, err
	}
	return versions, nil
}

func MigrateUp(ctx context.Context, store *Store, fsys fs.FS) ([]int, error) {
	migrations, err := LoadMigrations(fsys)
	if err != nil {
		return nil, err
	}
	if err := EnsureMigrationsTable(ctx, store); err != nil {
		return nil, err
	}
	applied, err := AppliedVersions(ctx, store)
	if err != nil {
		return nil, err
	}
	done := map[int]bool{}
	for _, v := range applied {
		done[v] = true
	}
	var ran []int
	for _, m := range migrations {
		if done[m.Version] {
			continue
		}
		if err := store.Write(func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, m.Up); err != nil {
				return fmt.Errorf("up %04d_%s: %w", m.Version, m.Name, err)
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, name, applied_at) VALUES (?, ?, ?)`,
				m.Version, m.Name, time.Now().Unix())
			return err
		}); err != nil {
			return ran, err
		}
		ran = append(ran, m.Version)
	}
	return ran, nil
}

// MigrateDown reverts the last `steps` applied migrations. steps < 0 reverts all.
func MigrateDown(ctx context.Context, store *Store, fsys fs.FS, steps int) ([]int, error) {
	migrations, err := LoadMigrations(fsys)
	if err != nil {
		return nil, err
	}
	if err := EnsureMigrationsTable(ctx, store); err != nil {
		return nil, err
	}
	applied, err := AppliedVersions(ctx, store)
	if err != nil {
		return nil, err
	}
	byVer := map[int]Migration{}
	for _, m := range migrations {
		byVer[m.Version] = m
	}
	sort.Sort(sort.Reverse(sort.IntSlice(applied)))
	if steps >= 0 && steps < len(applied) {
		applied = applied[:steps]
	}
	var reverted []int
	for _, v := range applied {
		m, ok := byVer[v]
		if !ok {
			return reverted, fmt.Errorf("migration %d not found in files", v)
		}
		if err := store.Write(func(tx *sql.Tx) error {
			if _, err := tx.ExecContext(ctx, m.Down); err != nil {
				return fmt.Errorf("down %04d_%s: %w", m.Version, m.Name, err)
			}
			_, err := tx.ExecContext(ctx, `DELETE FROM schema_migrations WHERE version = ?`, v)
			return err
		}); err != nil {
			return reverted, err
		}
		reverted = append(reverted, v)
	}
	return reverted, nil
}

func CreateMigration(dir, name string) (upPath, downPath string, err error) {
	if !migNameRe.MatchString(name) {
		return "", "", errors.New("nama migrasi hanya boleh lowercase, angka, underscore")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return "", "", err
	}
	maxVer := 0
	for _, e := range entries {
		m := anyVerRe.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		v, _ := strconv.Atoi(m[1])
		if v > maxVer {
			maxVer = v
		}
	}
	ver := maxVer + 1
	base := fmt.Sprintf("%04d_%s", ver, name)
	upPath = filepath.Join(dir, base+".up.sql")
	downPath = filepath.Join(dir, base+".down.sql")
	if err := os.WriteFile(upPath, nil, 0o644); err != nil {
		return "", "", err
	}
	if err := os.WriteFile(downPath, nil, 0o644); err != nil {
		return "", "", err
	}
	return upPath, downPath, nil
}
