package api

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/salismazaya/presensee-performance/internal/db"
	"github.com/salismazaya/presensee-performance/internal/lzstring"
)

func TestPingVersion(t *testing.T) {
	e := newTestEnv(t)
	resp, body := e.req("GET", "/api/ping", nil, "")
	if resp.StatusCode != 200 || string(body) != "PONG" {
		t.Fatalf("ping: %d %q", resp.StatusCode, body)
	}
	resp, body = e.req("GET", "/api/version", nil, "")
	if resp.StatusCode != 200 || !strings.HasPrefix(string(body), "2.0.0-performance") {
		t.Fatalf("version: %d %q", resp.StatusCode, body)
	}
}

func TestDatabaseVersionEndpoint(t *testing.T) {
	e := newTestEnv(t)
	e.seedUser("testuser", "guru_piket", "Test User", "testtoken")
	resp, body := e.req("GET", "/api/db_version", nil, "testtoken")
	if resp.StatusCode != 200 || strings.TrimSpace(string(body)) != "2" {
		t.Fatalf("db_version: %d %q", resp.StatusCode, body)
	}
	resp, _ = e.req("GET", "/api/data", nil, "testtoken")
	if resp.Header.Get("X-DB-Version") != "2" {
		t.Fatalf("X-DB-Version = %q", resp.Header.Get("X-DB-Version"))
	}
}

func TestLoginAndChangePassword(t *testing.T) {
	e := newTestEnv(t)
	e.seedUser("testuser", "guru_piket", "Test User", "")

	resp, body := e.req("POST", "/api/login", map[string]any{"username": "TestUser", "password": "testpassword"}, "")
	if resp.StatusCode != 200 {
		t.Fatalf("login status %d %s", resp.StatusCode, body)
	}
	data := decodeJSON(t, body)["data"].(map[string]any)
	token := data["token"].(string)
	if len(token) != 20 || data["username"] != "testuser" {
		t.Fatalf("unexpected login data: %v", data)
	}

	resp, body = e.req("POST", "/api/login", map[string]any{"username": "testuser", "password": "wrongpassword"}, "")
	if resp.StatusCode != 403 || decodeJSON(t, body)["detail"] != "Username/password salah" {
		t.Fatalf("bad login: %d %s", resp.StatusCode, body)
	}

	resp, body = e.req("POST", "/api/change-password", map[string]any{"old_password": "wrongpassword", "new_password": "newpassword"}, token)
	if resp.StatusCode != 403 || decodeJSON(t, body)["detail"] != "Password salah!" {
		t.Fatalf("bad change: %d %s", resp.StatusCode, body)
	}
	resp, body = e.req("POST", "/api/change-password", map[string]any{"old_password": "testpassword", "new_password": "newpassword"}, token)
	if resp.StatusCode != 200 || decodeJSON(t, body)["data"].(map[string]any)["success"] != true {
		t.Fatalf("change: %d %s", resp.StatusCode, body)
	}
	resp, _ = e.req("POST", "/api/login", map[string]any{"username": "testuser", "password": "newpassword"}, "")
	if resp.StatusCode != 200 {
		t.Fatal("login with new password failed")
	}
}

func TestAuthRequired(t *testing.T) {
	e := newTestEnv(t)
	resp, _ := e.req("GET", "/api/me", nil, "")
	if resp.StatusCode != 401 {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	resp, _ = e.req("GET", "/api/me", nil, "badtoken")
	if resp.StatusCode != 401 {
		t.Fatalf("bad token status = %d", resp.StatusCode)
	}
}

func TestMeKelas(t *testing.T) {
	e := newTestEnv(t)
	wali := e.seedUser("wali1", "wali_kelas", "Wali", "walitoken")
	k1 := e.seedKelas("X-1", wali, true)
	e.seedKelas("X-OLD", 0, false)
	e.seedUser("piket1", "guru_piket", "Piket", "pikettoken")

	resp, body := e.req("GET", "/api/me", nil, "walitoken")
	if resp.StatusCode != 200 {
		t.Fatalf("status %d", resp.StatusCode)
	}
	data := decodeJSON(t, body)["data"].(map[string]any)
	if data["kelas"].(float64) != float64(k1) {
		t.Fatalf("kelas = %v", data["kelas"])
	}
	resp, body = e.req("GET", "/api/me", nil, "pikettoken")
	if resp.StatusCode != 200 || decodeJSON(t, body)["data"].(map[string]any)["kelas"] != nil {
		t.Fatalf("piket me: %s", body)
	}
	_ = wali
}

func TestSiswasAndJadwal(t *testing.T) {
	e := newTestEnv(t)
	e.seedUser("piket1", "guru_piket", "Piket", "pikettoken")
	wali := e.seedUser("wali1", "wali_kelas", "Wali", "walitoken")
	k := e.seedKelas("X-1", wali, true)
	e.seedKelas("X-2", 0, false)
	e.seedSiswa("Andi", k)

	resp, _ := e.req("GET", "/api/siswas", nil, "walitoken")
	if resp.StatusCode != 403 {
		t.Fatalf("non piket status = %d", resp.StatusCode)
	}
	resp, body := e.req("GET", "/api/siswas", nil, "pikettoken")
	if resp.StatusCode != 200 {
		t.Fatalf("siswas: %d %s", resp.StatusCode, body)
	}
	data := decodeJSON(t, body)["data"].(map[string]any)
	if len(data) != 1 {
		t.Fatalf("siswas = %v", data)
	}

	// session Monday for class
	_, err := e.store.DB.Exec(`INSERT INTO absensi_sessions (id, senin, jam_masuk, jam_masuk_toleransi, jam_keluar)
		VALUES ('sess-1', 1, '07:00:00', 900, '14:00:00')`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.DB.Exec(`INSERT INTO absensi_session_kelas (session_id, kelas_id) VALUES ('sess-1', ?)`, k); err != nil {
		t.Fatal(err)
	}

	resp, body = e.req("GET", "/api/jadwal", nil, "walitoken")
	if resp.StatusCode != 403 {
		t.Fatalf("jadwal non piket = %d", resp.StatusCode)
	}
	resp, body = e.req("GET", "/api/jadwal", nil, "pikettoken")
	if resp.StatusCode != 200 {
		t.Fatalf("jadwal: %d %s", resp.StatusCode, body)
	}
	jd := decodeJSON(t, body)["data"].(map[string]any)
	kelas := jd[jsonInt(k)].(map[string]any)
	senin := kelas["senin"].(map[string]any)
	if senin["jam_masuk"] != "07:00" || senin["jam_masuk_sampai"] != "07:15" || senin["jam_keluar"] != "14:00" {
		t.Fatalf("senin = %v", senin)
	}
	if kelas["selasa"] != nil {
		t.Fatalf("selasa should be nil: %v", kelas["selasa"])
	}
}

func jsonInt(i int64) string {
	b, _ := json.Marshal(i)
	return string(b)
}

func TestBulanFilter(t *testing.T) {
	e := newTestEnv(t)
	wali := e.seedUser("wali1", "wali_kelas", "Wali", "walitoken")
	kes := e.seedUser("kes1", "kesiswaan", "Kes", "kestoken")
	k1 := e.seedKelas("X-1", wali, true)
	k2 := e.seedKelas("X-2", 0, true)
	s1 := e.seedSiswa("A", k1)
	s2 := e.seedSiswa("B", k2)
	e.seedAbsensi(s1, "2026-03-21", "hadir", wali, nil)
	e.seedAbsensi(s2, "2026-01-05", "hadir", kes, nil)

	_, body := e.req("GET", "/api/bulan", nil, "kestoken")
	data := decodeJSON(t, body)["data"].([]any)
	if len(data) != 2 || data[0].(map[string]any)["bulan"] != "01-26" || data[1].(map[string]any)["bulan_humanize"] != "Maret 2026" {
		t.Fatalf("kesiswaan bulan = %v", data)
	}
	_, body = e.req("GET", "/api/bulan", nil, "walitoken")
	data = decodeJSON(t, body)["data"].([]any)
	if len(data) != 1 || data[0].(map[string]any)["bulan"] != "03-26" {
		t.Fatalf("wali bulan = %v", data)
	}
}

func TestAbsensiEndpoints(t *testing.T) {
	e := newTestEnv(t)
	kes := e.seedUser("kes1", "kesiswaan", "Kes", "kestoken")
	k := e.seedKelas("X-1", 0, true)
	s := e.seedSiswa("Siswa 1", k)
	e.seedAbsensi(s, "2026-03-21", "hadir", kes, nil)

	resp, body := e.req("GET", "/api/absensi?date=2026-03-21&kelas_id="+jsonInt(k), nil, "kestoken")
	if resp.StatusCode != 200 {
		t.Fatalf("absensi: %d %s", resp.StatusCode, body)
	}
	got := decodeJSON(t, body)["data"].(map[string]any)
	if got[jsonInt(s)] != "hadir" {
		t.Fatalf("absensi data = %v", got)
	}

	resp, _ = e.req("GET", "/api/absensi?date=invalid&kelas_id="+jsonInt(k), nil, "kestoken")
	if resp.StatusCode != 403 {
		t.Fatalf("invalid date status = %d", resp.StatusCode)
	}
	resp, _ = e.req("GET", "/api/absensi?date=2026-03-21&kelas_id=999", nil, "kestoken")
	if resp.StatusCode != 404 {
		t.Fatalf("missing kelas status = %d", resp.StatusCode)
	}

	resp, body = e.req("GET", "/api/absensi/progress?kelas_id="+jsonInt(k)+"&dates=Sen,%2021-03-26", nil, "kestoken")
	if resp.StatusCode != 200 {
		t.Fatalf("progress: %d %s", resp.StatusCode, body)
	}
	pr := decodeJSON(t, body)["data"].(map[string]any)["Sen, 21-03-26"].(map[string]any)
	if pr["is_complete"] != true || pr["total_tidak_masuk"].(float64) != 0 {
		t.Fatalf("progress = %v", pr)
	}

	var many []string
	for i := 0; i < 32; i++ {
		many = append(many, "2026-03-21")
	}
	resp, _ = e.req("GET", "/api/absensi/progress?kelas_id="+jsonInt(k)+"&dates="+strings.Join(many, ","), nil, "kestoken")
	if resp.StatusCode != 400 {
		t.Fatalf("too many dates status = %d", resp.StatusCode)
	}
	resp, _ = e.req("GET", "/api/absensi/progress?kelas_id="+jsonInt(k)+"&dates=xx-xx-xx", nil, "kestoken")
	if resp.StatusCode != 400 {
		t.Fatalf("bad date status = %d", resp.StatusCode)
	}
}

func TestDumpData(t *testing.T) {
	e := newTestEnv(t)
	kes := e.seedUser("kes1", "kesiswaan", "Kes", "kestoken")
	wali := e.seedUser("wali1", "wali_kelas", "Wali", "walitoken")
	e.seedUser("piket1", "guru_piket", "Piket", "pikettoken")
	k := e.seedKelas("XI-A", wali, true)
	kin := e.seedKelas("XI-OLD", 0, false)
	s := e.seedSiswa("Siswa-A", k)
	sin := e.seedSiswa("Siswa-Old", kin)
	e.seedAbsensi(s, "2026-03-21", "hadir", kes, nil)
	e.seedAbsensi(sin, "2026-03-21", "hadir", kes, nil)
	if _, err := e.store.DB.Exec(`INSERT INTO kunci_absensi (date, kelas_id, locked) VALUES ('2026-03-21', ?, 1)`, k); err != nil {
		t.Fatal(err)
	}

	resp, body := e.req("GET", "/api/data", nil, "kestoken")
	if resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "text/plain") {
		t.Fatalf("dump: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	if !strings.Contains(string(body), "INSERT INTO kelas") || !strings.Contains(string(body), "Siswa-A") || strings.Contains(string(body), "Siswa-Old") {
		t.Fatalf("unexpected dump: %s", body)
	}
	// execute dump into a fresh sqlite db
	mem, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer mem.Close()
	if _, err := mem.DB.Exec(string(body)); err != nil {
		t.Fatalf("dump not executable: %v", err)
	}
	var kelasCount, siswaCount, absensiCount, kunciCount int
	mem.DB.QueryRow(`SELECT COUNT(*) FROM kelas`).Scan(&kelasCount)
	mem.DB.QueryRow(`SELECT COUNT(*) FROM siswa`).Scan(&siswaCount)
	mem.DB.QueryRow(`SELECT COUNT(*) FROM absensi`).Scan(&absensiCount)
	mem.DB.QueryRow(`SELECT COUNT(*) FROM kunci_absensi`).Scan(&kunciCount)
	if kelasCount != 1 || siswaCount != 1 || absensiCount != 1 || kunciCount != 1 {
		t.Fatalf("counts = %d %d %d %d", kelasCount, siswaCount, absensiCount, kunciCount)
	}
	// wali own class only
	_, body = e.req("GET", "/api/data", nil, "walitoken")
	if !strings.Contains(string(body), "Siswa-A") || strings.Contains(string(body), "Siswa-Old") {
		t.Fatalf("wali dump wrong")
	}
	// piket gets empty dump but valid SQL
	resp, body = e.req("GET", "/api/data", nil, "pikettoken")
	if resp.StatusCode != 200 {
		t.Fatalf("piket dump status %d", resp.StatusCode)
	}
	mem2, _ := db.Open(":memory:")
	defer mem2.Close()
	if _, err := mem2.DB.Exec(string(body)); err != nil {
		t.Fatalf("empty dump not executable: %v", err)
	}
	var n int
	mem2.DB.QueryRow(`SELECT COUNT(*) FROM kelas`).Scan(&n)
	if n != 0 {
		t.Fatalf("piket dump kelas = %d", n)
	}
}

func TestUploadSecretaryAndConflict(t *testing.T) {
	e := newTestEnv(t)
	wali := e.seedUser("wali", "wali_kelas", "Wali", "walitoken")
	sek := e.seedUser("sek", "sekretaris", "Sek", "sektoken")
	other := e.seedUser("other", "sekretaris", "Other", "othertoken")
	_ = other
	k := e.seedKelas("X-1", wali, true)
	e.addSekretaris(k, sek)
	s := e.seedSiswa("Siswa 1", k)

	resp, body := e.req("POST", "/api/upload", uploadBody(mkUploadItem("absen", map[string]any{
		"date": "21-03-26", "siswa": s, "status": "hadir", "updated_at": time.Now().Unix(),
	})), "sektoken")
	if resp.StatusCode != 200 || len(decodeJSON(t, body)["data"].(map[string]any)["conflicts"].([]any)) != 0 {
		t.Fatalf("upload: %d %s", resp.StatusCode, body)
	}
	var status string
	if err := e.store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(context.Background(), `SELECT _status FROM absensi WHERE siswa_id = ? AND date = '2026-03-21'`, s).Scan(&status)
	}); err != nil || status != "hadir" {
		t.Fatalf("db status = %q err=%v", status, err)
	}

	// unauthorized secretary skipped
	resp, _ = e.req("POST", "/api/upload", uploadBody(mkUploadItem("absen", map[string]any{
		"date": "21-03-26", "siswa": s, "status": "sakit",
	})), "othertoken")
	if resp.StatusCode != 200 {
		t.Fatalf("other upload status = %d", resp.StatusCode)
	}
	if status != "hadir" {
		t.Fatalf("status changed by other user: %s", status)
	}

	// conflict: wali previously? wali owns and by is sek → wali changes without prev → conflict
	resp, body = e.req("POST", "/api/upload", uploadBody(mkUploadItem("absen", map[string]any{
		"date": "21-03-26", "siswa": s, "status": "sakit",
	})), "walitoken")
	conflicts := decodeJSON(t, body)["data"].(map[string]any)["conflicts"].([]any)
	if resp.StatusCode != 200 || len(conflicts) != 1 {
		t.Fatalf("conflict expected: %d %s", resp.StatusCode, body)
	}
	c0 := conflicts[0].(map[string]any)
	if c0["other"].(map[string]any)["absensi_status"] != "hadir" || c0["absensi_date"] != "2026-03-21" {
		t.Fatalf("conflict shape = %v", c0)
	}

	// resolve with previous_status
	resp, body = e.req("POST", "/api/upload", uploadBody(mkUploadItem("absen", map[string]any{
		"date": "21-03-26", "siswa": s, "status": "sakit", "previous_status": "hadir",
	})), "walitoken")
	if len(decodeJSON(t, body)["data"].(map[string]any)["conflicts"].([]any)) != 0 {
		t.Fatalf("resolve failed: %s", body)
	}
	// stale previous_status
	e.req("POST", "/api/upload", uploadBody(mkUploadItem("absen", map[string]any{
		"date": "21-03-26", "siswa": s, "status": "izin",
	})), "walitoken")
	resp, body = e.req("POST", "/api/upload", uploadBody(mkUploadItem("absen", map[string]any{
		"date": "21-03-26", "siswa": s, "status": "alfa", "previous_status": "hadir",
	})), "sektoken")
	conflicts = decodeJSON(t, body)["data"].(map[string]any)["conflicts"].([]any)
	if len(conflicts) != 1 {
		t.Fatalf("stale conflict expected: %s", body)
	}
}

func TestUploadLockUnlock(t *testing.T) {
	e := newTestEnv(t)
	wali := e.seedUser("wali", "wali_kelas", "Wali", "walitoken")
	k := e.seedKelas("X-1", wali, true)
	s := e.seedSiswa("Siswa", k)

	resp, body := e.req("POST", "/api/upload", uploadBody(mkUploadItem("lock", map[string]any{"kelas": k, "date": "21-03-26"})), "walitoken")
	if resp.StatusCode != 200 {
		t.Fatalf("lock: %d %s", resp.StatusCode, body)
	}
	resp, _ = e.req("POST", "/api/upload", uploadBody(mkUploadItem("absen", map[string]any{"date": "21-03-26", "siswa": s, "status": "hadir"})), "walitoken")
	if resp.StatusCode != 403 {
		t.Fatalf("locked upload status = %d", resp.StatusCode)
	}
	e.req("POST", "/api/upload", uploadBody(mkUploadItem("unlock", map[string]any{"kelas": k, "date": "21-03-26"})), "walitoken")
	resp, body = e.req("POST", "/api/upload", uploadBody(mkUploadItem("absen", map[string]any{"date": "21-03-26", "siswa": s, "status": "hadir"})), "walitoken")
	if resp.StatusCode != 200 {
		t.Fatalf("unlocked upload: %d %s", resp.StatusCode, body)
	}
	// non-wali cannot lock
	sek := e.seedUser("sek", "sekretaris", "Sek", "sektoken")
	e.addSekretaris(k, sek)
	resp, _ = e.req("POST", "/api/upload", uploadBody(mkUploadItem("lock", map[string]any{"kelas": k, "date": "22-03-26"})), "sektoken")
	if resp.StatusCode != 403 {
		t.Fatalf("sek lock status = %d", resp.StatusCode)
	}
}

func TestCompressedUpload(t *testing.T) {
	e := newTestEnv(t)
	wali := e.seedUser("wali", "wali_kelas", "Wali", "walitoken")
	k := e.seedKelas("X-1", wali, true)
	s := e.seedSiswa("Siswa", k)

	payload := []map[string]any{mkUploadItem("absen", map[string]any{"date": "21-03-26", "siswa": s, "status": "hadir"})}
	raw, _ := json.Marshal(payload)
	_ = raw
	// reuse a lz-string compressed payload from Bun for an absen action
	compressed := "NobwRAhgxgLglgewHZgFyQEYGcCmKA0YAJhDBGmCADphZxYDuENqAjPjSTDizQEysAtAAYAzIL4A2Gh1pkYAVyy8wACwhE4AJxoBfMLoC6QA"
	dec, err := lzstring.DecompressFromBase64(compressed)
	if err != nil {
		t.Fatal(err)
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(dec), &items); err != nil {
		t.Fatal(err)
	}
	// fix siswa id in payload to our seeded siswa
	var inner map[string]any
	json.Unmarshal([]byte(items[0]["data"].(string)), &inner)
	inner["siswa"] = s
	items[0]["data"], _ = json.Marshal(inner)
	// compress via Go? we only have decompress, so build via known static vector is tied to siswa 1.
	// seed siswa id 1 is our siswa, so original vector works if ids match.
	resp, body := e.req("POST", "/api/compressed-upload", map[string]any{"data": compressed}, "walitoken")
	if resp.StatusCode != 200 {
		t.Fatalf("compressed: %d %s", resp.StatusCode, body)
	}
	var n int
	e.store.DB.QueryRow(`SELECT COUNT(*) FROM absensi WHERE siswa_id = ? AND _status='hadir'`, s).Scan(&n)
	if n != 1 {
		t.Fatalf("absensi count = %d", n)
	}
}

func TestPiketUpload(t *testing.T) {
	e := newTestEnv(t)
	piket := e.seedUser("piket", "guru_piket", "Piket", "pikettoken")
	_ = piket
	wali := e.seedUser("wali", "wali_kelas", "Wali", "walitoken")
	k := e.seedKelas("X-1", wali, true)
	s := e.seedSiswa("Siswa", k)
	if _, err := e.store.DB.Exec(`INSERT INTO absensi_sessions (id, senin, jam_masuk, jam_keluar) VALUES ('sess-1', 1, '07:00:00', '14:00:00')`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.store.DB.Exec(`INSERT INTO absensi_session_kelas (session_id, kelas_id) VALUES ('sess-1', ?)`, k); err != nil {
		t.Fatal(err)
	}
	// Monday 2026-03-23 08:00 Jakarta
	ts := time.Date(2026, 3, 23, 8, 0, 0, 0, e.loc).Unix()

	resp, body := e.req("POST", "/api/piket/upload", []map[string]any{{"siswa": s, "timestamp": ts, "type": "absen_masuk"}}, "pikettoken")
	if resp.StatusCode != 200 || string(body) != `{"data":{"invalids":[]}}` {
		t.Fatalf("masuk: %d %s", resp.StatusCode, body)
	}
	var st string
	var waitExp sql.NullInt64
	e.store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(context.Background(), `SELECT _status, wait_expired_at FROM absensi WHERE siswa_id=? AND date='2026-03-23'`, s).Scan(&st, &waitExp)
	})
	if st != "tunggu" || !waitExp.Valid {
		t.Fatalf("after masuk: status=%s wait=%v", st, waitExp)
	}

	resp, _ = e.req("POST", "/api/piket/upload", []map[string]any{{"siswa": s, "timestamp": ts, "type": "absen_pulang"}}, "pikettoken")
	if resp.StatusCode != 200 {
		t.Fatalf("pulang status %d", resp.StatusCode)
	}
	e.store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(context.Background(), `SELECT _status FROM absensi WHERE siswa_id=? AND date='2026-03-23'`, s).Scan(&st)
	})
	if st != "hadir" {
		t.Fatalf("after pulang status=%s", st)
	}

	// pulang without masuk → pending, no new record
	s2 := e.seedSiswa("Siswa 2", k)
	resp, _ = e.req("POST", "/api/piket/upload", []map[string]any{{"siswa": s2, "timestamp": ts, "type": "absen_pulang"}}, "pikettoken")
	var cnt int
	e.store.DB.QueryRow(`SELECT COUNT(*) FROM absensi WHERE siswa_id=?`, s2).Scan(&cnt)
	var pend int
	e.store.DB.QueryRow(`SELECT COUNT(*) FROM piket_pending WHERE siswa_id=?`, s2).Scan(&pend)
	if cnt != 0 || pend != 1 {
		t.Fatalf("invalid handling cnt=%d pending=%d", cnt, pend)
	}
}

func TestRekapAndFiles(t *testing.T) {
	e := newTestEnv(t)
	kes := e.seedUser("kes", "kesiswaan", "Kes", "kestoken")
	wali := e.seedUser("wali", "wali_kelas", "Wali", "walitoken")
	e.seedUser("other", "wali_kelas", "Other", "othertoken")
	k := e.seedKelas("X-1", wali, true)
	s := e.seedSiswa("Siswa Satu", k)
	e.seedAbsensi(s, "2026-03-21", "hadir", kes, nil)

	resp, _ := e.req("GET", "/api/get-rekap?bulan=3&kelas="+jsonInt(k)+"&tahun=26", nil, "othertoken")
	if resp.StatusCode != 404 {
		t.Fatalf("other rekap status = %d", resp.StatusCode)
	}
	resp, body := e.req("GET", "/api/get-rekap?bulan=3&kelas="+jsonInt(k)+"&tahun=26", nil, "walitoken")
	if resp.StatusCode != 200 {
		t.Fatalf("rekap: %d %s", resp.StatusCode, body)
	}
	fid := decodeJSON(t, body)["data"].(map[string]any)["file_id"].(string)
	if !strings.HasPrefix(fid, "rekap-") {
		t.Fatalf("file_id = %s", fid)
	}
	resp, body = e.req("GET", "/files/"+fid, nil, "")
	if resp.StatusCode != 200 || !strings.HasPrefix(string(body), "%PDF-") {
		t.Fatalf("file: %d body=%q", resp.StatusCode, body[:min(20, len(body))])
	}
	if ct := resp.Header.Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("content-type = %s", ct)
	}
	resp, body = e.req("GET", "/files/rekap-ngawur", nil, "")
	if resp.StatusCode != 404 || !strings.Contains(string(body), "File tidak ditemukan") {
		t.Fatalf("missing file: %d %s", resp.StatusCode, body)
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
