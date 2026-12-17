package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/config"
	"github.com/salismazaya/presensee-performance/internal/db"
	"github.com/salismazaya/presensee-performance/internal/filestore"
)

// hash for password "testpassword" (pbkdf2 sha256, 260000 iterations)
const testPasswordHash = "pbkdf2_sha256$260000$testsalt$z/3roiouV4LD9aUDnYdzzbnjolIcHU1Bwna/8nmHu6Q="

type testEnv struct {
	t     *testing.T
	srv   *Server
	app   *fiber.App
	store *db.Store
	loc   *time.Location
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if _, err := db.MigrateUp(context.Background(), store, db.MigrationsFS()); err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatal(err)
	}
	files, err := filestore.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cfg := &config.Config{Loc: loc, TimeZone: "Asia/Jakarta", VersionFile: "../../.version", BaseURL: "http://testserver"}
	srv := NewServer(store, cfg, files)
	return &testEnv{t: t, srv: srv, app: srv.App(), store: store, loc: loc}
}

func (e *testEnv) seedUser(username, typ, fullName, token string) int64 {
	e.t.Helper()
	var id int64
	err := e.store.Write(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO users (username, password, full_name, type, token, date_joined, is_active, is_staff)
			VALUES (?, ?, ?, ?, ?, ?, 1, 0)`, username, testPasswordHash, fullName, nullIf(typ), nullIf(token), time.Now().Unix())
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func nullIf(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func (e *testEnv) seedKelas(name string, waliID int64, active bool) int64 {
	e.t.Helper()
	var id int64
	err := e.store.Write(func(tx *sql.Tx) error {
		var wali any
		if waliID > 0 {
			wali = waliID
		}
		res, err := tx.Exec(`INSERT INTO kelas (name, wali_kelas_id, active) VALUES (?, ?, ?)`, name, wali, boolInt(active))
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *testEnv) addSekretaris(kelasID, userID int64) {
	e.t.Helper()
	if err := e.store.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO kelas_sekretaris (kelas_id, user_id) VALUES (?, ?)`, kelasID, userID)
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) seedSiswa(fullname string, kelasID int64) int64 {
	e.t.Helper()
	var id int64
	err := e.store.Write(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO siswa (fullname, kelas_id) VALUES (?, ?)`, fullname, kelasID)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *testEnv) seedAbsensi(siswaID int64, date, status string, byID int64, waitExpired *int64) int64 {
	e.t.Helper()
	var id int64
	err := e.store.Write(func(tx *sql.Tx) error {
		var w any
		if waitExpired != nil {
			w = *waitExpired
		}
		var by any
		if byID > 0 {
			by = byID
		}
		res, err := tx.Exec(`INSERT INTO absensi (date, siswa_id, created_at, updated_at, wait_expired_at, by_id, _status)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, date, siswaID, 1, 1, w, by, status)
		if err != nil {
			return err
		}
		id, _ = res.LastInsertId()
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *testEnv) req(method, path string, body any, token string) (*http.Response, []byte) {
	e.t.Helper()
	var reader io.Reader
	var raw []byte
	switch b := body.(type) {
	case nil:
	case string:
		reader = bytes.NewBufferString(b)
	case []byte:
		reader = bytes.NewReader(b)
	default:
		var err error
		raw, err = json.Marshal(b)
		if err != nil {
			e.t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	}
	r := httptest.NewRequest(method, path, reader)
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	r.Host = "testserver"
	resp, err := e.app.Test(r, -1)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp, out
}

func decodeJSON(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("invalid json %s: %v", b, err)
	}
	return m
}

func mkUploadItem(action string, payload map[string]any) map[string]any {
	raw, _ := json.Marshal(payload)
	return map[string]any{"action": action, "data": string(raw)}
}

func uploadBody(items ...map[string]any) map[string]any {
	return map[string]any{"data": items}
}
