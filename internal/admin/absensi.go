package admin

import (
	"database/sql"
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee/internal/db"
)

func (s *Server) registerAbsensi(g fiber.Router) {
	g.Get("/main/absensi/", s.absensiList)
	g.Get("/main/absensi/add/", s.absensiDeny)
	g.Post("/main/absensi/add/", s.absensiDeny)
	g.Get("/main/absensi/:id/change/", s.absensiForm)
	g.Post("/main/absensi/:id/change/", s.absensiSave)
	g.Post("/main/absensi/:id/delete/", s.absensiDeny)
}

func (s *Server) absensiDeny(c *fiber.Ctx) error {
	return c.Status(fiber.StatusForbidden).SendString("Aksi tidak diizinkan")
}

func (s *Server) absensiList(c *fiber.Ctx) error {
	dateFilter := strings.TrimSpace(c.Query("date"))
	kelasFilter := c.Query("kelas")
	q := strings.TrimSpace(c.Query("q"))
	now := time.Now().Unix()

	query := `
		SELECT a.id, a.date, s.fullname, k.name,
		       CASE WHEN a._status != 'tunggu' THEN a._status
		            WHEN a.wait_expired_at IS NOT NULL AND a.wait_expired_at <= ? THEN 'bolos'
		            ELSE 'tunggu' END
		FROM absensi a
		JOIN siswa s ON s.id = a.siswa_id
		JOIN kelas k ON k.id = s.kelas_id
		WHERE 1=1`
	args := []any{now}
	if dateFilter != "" {
		query += ` AND a.date = ?`
		args = append(args, dateFilter)
	}
	if kelasFilter != "" {
		query += ` AND k.id = ?`
		args = append(args, kelasFilter)
	}
	if q != "" {
		query += ` AND (s.fullname LIKE ? OR a._status LIKE ?)`
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	query += ` ORDER BY a.date DESC, a.id DESC LIMIT 100`

	var rows []Row
	err := s.Store.Read(func(dbc db.DBTX) error {
		rs, err := dbc.QueryContext(cronCtx(), query, args...)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var id int64
			var date, siswa, kelas, status string
			if err := rs.Scan(&id, &date, &siswa, &kelas, &status); err != nil {
				return err
			}
			rows = append(rows, Row{
				ID: strconv.FormatInt(id, 10),
				Cells: []template.HTML{
					esc(strconv.FormatInt(id, 10)),
					esc(date),
					esc(siswa),
					esc(kelas),
					esc(status),
				},
				EditURL: "/admin/main/absensi/" + strconv.FormatInt(id, 10) + "/change/",
			})
		}
		return rs.Err()
	})
	if err != nil {
		return err
	}
	return s.render(c, "list", "Absensi", "absensi", fiber.Map{
		"Columns": []string{"ID", "Tanggal", "Siswa", "Kelas", "Status"},
		"Rows":    rows,
		"Q":       q,
		"HasEdit": true,
	})
}

func (s *Server) absensiForm(c *fiber.Ctx) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("ID tidak valid")
	}
	var date, status, siswaName, kelasName, byName string
	var siswaID, kelasID, byID int64
	var wait sql.NullInt64
	err = s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(cronCtx(), `
			SELECT a.date, a.siswa_id, s.fullname, s.kelas_id, k.name, COALESCE(a.by_id, 0),
			       COALESCE(NULLIF(u.full_name, ''), u.username, '-'), a._status, a.wait_expired_at
			FROM absensi a
			JOIN siswa s ON s.id = a.siswa_id
			JOIN kelas k ON k.id = s.kelas_id
			LEFT JOIN users u ON u.id = a.by_id
			WHERE a.id = ?`, id).Scan(&date, &siswaID, &siswaName, &kelasID, &kelasName, &byID, &byName, &status, &wait)
	})
	if err != nil {
		return s.redirectMsg(c, "/admin/main/absensi/", "", "Absensi tidak ditemukan")
	}
	_ = kelasName

	siswaOpts := []Option{}
	userOpts := []Option{{Value: "0", Label: "— tidak ada —"}}
	_ = s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(cronCtx(), `SELECT id, fullname FROM siswa ORDER BY fullname`)
		if err != nil {
			return err
		}
		for rs.Next() {
			var sid int64
			var name string
			rs.Scan(&sid, &name)
			siswaOpts = append(siswaOpts, Option{Value: strconv.FormatInt(sid, 10), Label: name, Selected: sid == siswaID})
		}
		rs.Close()
		rs2, err := q.QueryContext(cronCtx(), `SELECT id, COALESCE(NULLIF(full_name, ''), username) FROM users ORDER BY username`)
		if err != nil {
			return err
		}
		defer rs2.Close()
		for rs2.Next() {
			var uid int64
			var name string
			rs2.Scan(&uid, &name)
			userOpts = append(userOpts, Option{Value: strconv.FormatInt(uid, 10), Label: name, Selected: uid == byID})
		}
		return rs2.Err()
	})
	statusOpts := []Option{}
	for _, st := range []string{"hadir", "sakit", "izin", "alfa", "bolos", "tunggu"} {
		statusOpts = append(statusOpts, Option{Value: st, Label: st, Selected: st == status})
	}
	waitVal := ""
	if wait.Valid {
		waitVal = time.Unix(wait.Int64, 0).In(s.Cfg.Loc).Format("2006-01-02T15:04")
	}
	fields := []Field{
		{Name: "date", Label: "Tanggal", Kind: "date", Value: date},
		{Name: "siswa", Label: "Siswa", Kind: "select", Options: siswaOpts},
		{Name: "by", Label: "Oleh", Kind: "select", Options: userOpts},
		{Name: "_status", Label: "Status", Kind: "select", Options: statusOpts},
		{Name: "wait_expired_at", Label: "Batas Tunggu (opsional)", Kind: "datetime", Value: waitVal, Help: "Wajib jika status tunggu"},
	}
	return s.render(c, "form", "Ubah Absensi", "absensi", fiber.Map{
		"Fields":    fields,
		"CSRF":      s.ensureCSRF(c),
		"CancelURL": "/admin/main/absensi/",
	})
}

func (s *Server) absensiSave(c *fiber.Ctx) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("ID tidak valid")
	}
	back := "/admin/main/absensi/" + strconv.FormatInt(id, 10) + "/change/"
	date := strings.TrimSpace(c.FormValue("date"))
	siswaID := parseFormInt64(c.FormValue("siswa"))
	byID := parseFormInt64(c.FormValue("by"))
	status := c.FormValue("_status")
	waitRaw := strings.TrimSpace(c.FormValue("wait_expired_at"))

	if status != "hadir" && status != "sakit" && status != "izin" && status != "alfa" && status != "bolos" && status != "tunggu" {
		return s.redirectMsg(c, back, "", "Status tidak valid")
	}
	var wait any
	if waitRaw != "" {
		t, perr := time.ParseInLocation("2006-01-02T15:04", waitRaw, s.Cfg.Loc)
		if perr != nil {
			return s.redirectMsg(c, back, "", "Format batas tunggu tidak valid")
		}
		wait = t.Unix()
	}
	if status == "tunggu" && wait == nil {
		return s.redirectMsg(c, back, "", "Status tunggu membutuhkan batas tunggu")
	}
	var by any
	if byID > 0 {
		by = byID
	}
	err = s.Store.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`UPDATE absensi SET date = ?, siswa_id = ?, by_id = ?, _status = ?, wait_expired_at = ?, updated_at = ? WHERE id = ?`,
			date, siswaID, by, status, wait, time.Now().Unix(), id)
		return err
	})
	if err != nil {
		return s.redirectMsg(c, back, "", "Gagal menyimpan absensi: "+err.Error())
	}
	return s.redirectMsg(c, "/admin/main/absensi/", "Absensi diperbarui", "")
}
