package admin

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestAdminAuthAndDashboard(t *testing.T) {
	e := newAdminEnv(t)
	e.seedAdmin(true)
	resp, _ := e.do("GET", "/admin/", "", nil)
	if resp.StatusCode != 302 || !strings.Contains(resp.Header.Get("Location"), "/admin/login/") {
		t.Fatalf("anonymous: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	e.login()
	resp, body := e.do("GET", "/admin/", "", nil)
	if resp.StatusCode != 200 || !strings.Contains(string(body), "Dashboard") {
		t.Fatalf("dashboard: %d %s", resp.StatusCode, body)
	}
	resp, _ = e.do("POST", "/admin/logout/", "application/x-www-form-urlencoded", []byte("_csrf="+url.QueryEscape(e.csrf)))
	if resp.StatusCode != 302 {
		t.Fatalf("logout: %d", resp.StatusCode)
	}
}

func TestAdminNonStaffRedirected(t *testing.T) {
	e := newAdminEnv(t)
	e.seedAdmin(false)
	e.do("GET", "/admin/login/", "", nil)
	form := url.Values{"username": {"admin"}, "password": {"testpassword"}, "_csrf": {e.csrf}}
	resp, _ := e.do("POST", "/admin/login/", "application/x-www-form-urlencoded", []byte(form.Encode()))
	if resp.StatusCode != 200 || e.session != "" {
		t.Fatalf("non-staff login should be rejected: status=%d session=%q", resp.StatusCode, e.session)
	}
}

func TestAdminUsersAndRoleSync(t *testing.T) {
	e := newAdminEnv(t)
	e.seedAdmin(true)
	wali := e.seedUser("wali01", "wali_kelas", "")
	_ = wali
	e.login()
	resp, body := e.postForm("/admin/main/user/add/", url.Values{
		"username": {"user01"}, "full_name": {"User One"}, "password": {"password"}, "type": {""}, "is_staff": {"1"},
	})
	if resp.StatusCode != 302 || !strings.Contains(string(body), "") {
		t.Fatalf("create user: %d %s", resp.StatusCode, body)
	}
	var id int64
	e.store.DB.QueryRow(`SELECT id FROM users WHERE username='user01'`).Scan(&id)
	if id == 0 {
		t.Fatal("user not created")
	}
	k := e.seedKelas("X-1", 0, true)
	// existing wali form flow: create another user and assign as wali via user form
	resp, _ = e.postForm("/admin/main/user/"+strconv64(id)+"/change/", url.Values{
		"username": {"user01"}, "full_name": {"User One"}, "type": {"wali_kelas"}, "kelas": {strconv64(k)}, "is_staff": {"1"},
	})
	if resp.StatusCode != 302 {
		t.Fatalf("update user: %d", resp.StatusCode)
	}
	var waliID sql.NullInt64
	e.store.DB.QueryRow(`SELECT wali_kelas_id FROM kelas WHERE id=?`, k).Scan(&waliID)
	if !waliID.Valid || waliID.Int64 != id {
		t.Fatalf("role sync wali = %v", waliID)
	}
}

func strconv64(n int64) string {
	return fmt.Sprintf("%d", n)
}

func TestAdminKelasMultiSiswa(t *testing.T) {
	e := newAdminEnv(t)
	e.seedAdmin(true)
	e.login()
	resp, _ := e.postForm("/admin/main/kelas/add/", url.Values{
		"name": {"XI-MULTI"}, "active": {"1"},
		"siswa_baru": {"Andi", "Budi", "Cici"},
	})
	if resp.StatusCode != 302 {
		t.Fatalf("kelas multi add: %d", resp.StatusCode)
	}
	var kelasID int64
	if err := e.store.DB.QueryRow(`SELECT id FROM kelas WHERE name='XI-MULTI'`).Scan(&kelasID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := e.store.DB.QueryRow(`SELECT COUNT(*) FROM siswa WHERE kelas_id = ?`, kelasID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("student count = %d, want 3", count)
	}
}

func TestAdminKelasSekretaris(t *testing.T) {
	e := newAdminEnv(t)
	e.seedAdmin(true)
	sek := e.seedUser("sek01", "sekretaris", "sek-token")
	e.login()
	resp, _ := e.postForm("/admin/main/kelas/add/", url.Values{
		"name": {"XI-SEK"}, "active": {"1"},
		"sekretaris": {strconv64(sek)},
	})
	if resp.StatusCode != 302 {
		t.Fatalf("kelas secretary add: %d", resp.StatusCode)
	}
	var count int
	if err := e.store.DB.QueryRow(`SELECT COUNT(*) FROM kelas_sekretaris ks JOIN kelas k ON k.id = ks.kelas_id WHERE k.name = 'XI-SEK' AND ks.user_id = ?`, sek).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("secretary relation count = %d, want 1", count)
	}
	var kelasID int64
	if err := e.store.DB.QueryRow(`SELECT id FROM kelas WHERE name='XI-SEK'`).Scan(&kelasID); err != nil {
		t.Fatal(err)
	}
	resp, body := e.do("GET", "/admin/main/kelas/"+strconv64(kelasID)+"/change/", "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("kelas change page: %d", resp.StatusCode)
	}
	if !strings.Contains(string(body), `name="sekretaris" multiple`) {
		t.Fatalf("sekretaris field should render as multi-select")
	}
}

func TestAdminKelasSiswaAndAbsensiRules(t *testing.T) {
	e := newAdminEnv(t)
	e.seedAdmin(true)
	e.login()
	resp, _ := e.postForm("/admin/main/kelas/add/", url.Values{"name": {"X-1"}, "active": {"1"}})
	if resp.StatusCode != 302 {
		t.Fatalf("kelas add: %d", resp.StatusCode)
	}
	var k int64
	e.store.DB.QueryRow(`SELECT id FROM kelas WHERE name='X-1'`).Scan(&k)
	resp, _ = e.postMultipart("/admin/main/siswa/add/", map[string]string{"fullname": "Siswa", "kelas": strconv64(k)}, "", "", nil)
	if resp.StatusCode != 302 {
		t.Fatalf("siswa add: %d", resp.StatusCode)
	}
	var sid int64
	e.store.DB.QueryRow(`SELECT id FROM siswa WHERE fullname='Siswa'`).Scan(&sid)
	resp, _ = e.do("GET", "/admin/main/absensi/add/", "", nil)
	if resp.StatusCode != 403 {
		t.Fatalf("absensi add = %d", resp.StatusCode)
	}
	if err := e.store.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`INSERT INTO absensi (date,siswa_id,created_at,updated_at,_status) VALUES ('2026-03-21',?,?,?,'hadir')`, sid, 1, 1)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	resp, _ = e.postForm("/admin/main/siswa/"+strconv64(sid)+"/delete/", url.Values{})
	if resp.StatusCode != 302 {
		t.Fatal("siswa delete should redirect with error")
	}
	_ = context.Background()
}

func TestAdminImportAndExport(t *testing.T) {
	e := newAdminEnv(t)
	e.seedAdmin(true)
	e.login()
	xlsx := makeXLSX(t, [][]any{{"Nama", "Kelas", "NIS", "NISN"}, {"Andi", "X-1", "001", "N001"}, {"Budi", "X-1", "002", "N002"}})
	resp, body := e.postMultipart("/admin/import-siswa/", nil, "excel_file", "students.xlsx", xlsx)
	if resp.StatusCode != 302 {
		t.Fatalf("import: %d %s", resp.StatusCode, body)
	}
	var count int
	e.store.DB.QueryRow(`SELECT COUNT(*) FROM siswa`).Scan(&count)
	if count != 2 {
		t.Fatalf("import count = %d", count)
	}
	resp, body = e.postMultipart("/admin/import-siswa/", nil, "excel_file", "students.txt", []byte("bad"))
	if resp.StatusCode != 302 {
		t.Fatalf("invalid import: %d %s", resp.StatusCode, body)
	}
	var k int64
	e.store.DB.QueryRow(`SELECT id FROM kelas WHERE name='X-1'`).Scan(&k)
	resp, body = e.postForm("/admin/export-absensi/", url.Values{"kelas": {strconv64(k)}, "month": {"3"}, "year": {"2026"}})
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "spreadsheetml") {
		t.Fatalf("export: %d %s", resp.StatusCode, body)
	}
}

func TestAdminSetup(t *testing.T) {
	e := newAdminEnv(t)
	resp, _ := e.do("GET", "/setup", "", nil)
	if resp.StatusCode != 200 {
		t.Fatalf("setup get: %d", resp.StatusCode)
	}
	resp, _ = e.do("POST", "/setup", "application/x-www-form-urlencoded", []byte(url.Values{"username": {"admin01"}, "password": {"password"}, "confirm_password": {"password"}}.Encode()))
	if resp.StatusCode != 302 {
		t.Fatalf("setup post: %d", resp.StatusCode)
	}
	resp, _ = e.do("GET", "/setup", "", nil)
	if resp.StatusCode != 403 {
		t.Fatalf("setup second: %d", resp.StatusCode)
	}
}
