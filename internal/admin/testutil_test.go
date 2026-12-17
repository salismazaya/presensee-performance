package admin

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/xuri/excelize/v2"

	"github.com/salismazaya/presensee-performance/internal/config"
	"github.com/salismazaya/presensee-performance/internal/db"
)

const testPasswordHash = "pbkdf2_sha256$260000$testsalt$z/3roiouV4LD9aUDnYdzzbnjolIcHU1Bwna/8nmHu6Q="

type adminEnv struct {
	t        *testing.T
	app      *fiber.App
	store    *db.Store
	cfg      *config.Config
	session  string
	csrf     string
	lastResp *http.Response
}

func newAdminEnv(t *testing.T) *adminEnv {
	t.Helper()
	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	if _, err := db.MigrateUp(context.Background(), store, db.MigrationsFS()); err != nil {
		t.Fatal(err)
	}
	loc, _ := time.LoadLocation("Asia/Jakarta")
	cfg := &config.Config{Loc: loc, TimeZone: "Asia/Jakarta", MediaDir: t.TempDir(), BaseURL: "http://testserver"}
	app := fiber.New()
	Register(app, store, cfg)
	return &adminEnv{t: t, app: app, store: store, cfg: cfg}
}

func (e *adminEnv) seedAdmin(isStaff bool) int64 {
	e.t.Helper()
	var id int64
	err := e.store.Write(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO users (username, password, full_name, date_joined, is_active, is_staff, is_superuser)
			VALUES ('admin', ?, 'Admin', ?, 1, ?, 1)`, testPasswordHash, time.Now().Unix(), boolInt(isStaff))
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

func (e *adminEnv) seedUser(username, typ, token string) int64 {
	e.t.Helper()
	var id int64
	err := e.store.Write(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO users (username, password, full_name, type, token, date_joined, is_active, is_staff)
			VALUES (?, ?, ?, ?, ?, ?, 1, 0)`, username, testPasswordHash, strings.Title(username), typ, token, time.Now().Unix())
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

func (e *adminEnv) seedKelas(name string, waliID int64, active bool) int64 {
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

func (e *adminEnv) seedSiswa(name string, kelasID int64) int64 {
	e.t.Helper()
	var id int64
	err := e.store.Write(func(tx *sql.Tx) error {
		res, err := tx.Exec(`INSERT INTO siswa (fullname, kelas_id) VALUES (?, ?)`, name, kelasID)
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

func (e *adminEnv) do(method, path, contentType string, body []byte) (*http.Response, []byte) {
	e.t.Helper()
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	cookie := ""
	if e.session != "" {
		cookie = sessionCookie + "=" + e.session
	}
	if e.csrf != "" {
		if cookie != "" {
			cookie += "; "
		}
		cookie += csrfCookie + "=" + e.csrf
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := e.app.Test(req, -1)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, c := range resp.Cookies() {
		if c.Name == sessionCookie {
			if c.Value == "" {
				e.session = ""
			} else {
				e.session = c.Value
			}
		}
		if c.Name == csrfCookie {
			e.csrf = c.Value
		}
	}
	out, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	e.lastResp = resp
	return resp, out
}

func (e *adminEnv) login() {
	e.t.Helper()
	e.do("GET", "/admin/login/", "", nil)
	form := url.Values{"username": {"admin"}, "password": {"testpassword"}, "_csrf": {e.csrf}}
	resp, body := e.do("POST", "/admin/login/", "application/x-www-form-urlencoded", []byte(form.Encode()))
	if resp.StatusCode != http.StatusFound {
		e.t.Fatalf("login failed: %d %s", resp.StatusCode, body)
	}
	// get csrf cookie if not yet
	if e.csrf == "" {
		e.do("GET", "/admin/", "", nil)
	}
}

func (e *adminEnv) postForm(path string, values url.Values) (*http.Response, []byte) {
	e.t.Helper()
	if values == nil {
		values = url.Values{}
	}
	values.Set("_csrf", e.csrf)
	return e.do("POST", path, "application/x-www-form-urlencoded", []byte(values.Encode()))
}

func (e *adminEnv) postMultipart(path string, fields map[string]string, fileField, filename string, fileBytes []byte) (*http.Response, []byte) {
	e.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	_ = w.WriteField("_csrf", e.csrf)
	for k, v := range fields {
		_ = w.WriteField(k, v)
	}
	if filename != "" {
		fw, _ := w.CreateFormFile(fileField, filename)
		_, _ = fw.Write(fileBytes)
	}
	w.Close()
	return e.do("POST", path, w.FormDataContentType(), buf.Bytes())
}

func makeXLSX(t *testing.T, rows [][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	sheet := f.GetSheetName(0)
	for i, row := range rows {
		for j, v := range row {
			cell, _ := excelize.CoordinatesToCellName(j+1, i+1)
			f.SetCellValue(sheet, cell, v)
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func decodeMap(t *testing.T, b []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("bad json %s: %v", b, err)
	}
	return m
}
