package admin

import (
	"database/sql"
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/db"
)

func (s *Server) registerAbsensi(g fiber.Router) {
	g.Get("/main/absensi/", s.absensiList)
	g.Get("/main/absensi/add/", s.absensiDeny)
	g.Post("/main/absensi/add/", s.absensiDeny)
	g.Get("/main/absensi/:id/change/", s.absensiReadOnly)
	g.Post("/main/absensi/:id/change/", s.absensiDeny)
	g.Post("/main/absensi/:id/delete/", s.absensiDeny)
}

func (s *Server) absensiDeny(c *fiber.Ctx) error {
	return c.Status(fiber.StatusForbidden).SendString("Absensi bersifat read-only")
}

func (s *Server) absensiList(c *fiber.Ctx) error {
	dateFilter := strings.TrimSpace(c.Query("date"))
	kelasFilter := c.Query("kelas")
	q := strings.TrimSpace(c.Query("q"))
	query := `SELECT a.id, a.date, s.fullname, k.name,
		CASE WHEN a._status != 'tunggu' THEN a._status
		WHEN a.wait_expired_at IS NOT NULL AND a.wait_expired_at <= ? THEN 'bolos'
		ELSE 'tunggu' END
		FROM absensi a JOIN siswa s ON s.id = a.siswa_id JOIN kelas k ON k.id = s.kelas_id WHERE 1=1`
	args := []any{time.Now().Unix()}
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
			rows = append(rows, Row{ID: strconv.FormatInt(id, 10), Cells: []template.HTML{
				esc(strconv.FormatInt(id, 10)), esc(date), esc(siswa), esc(kelas), esc(status),
			}, EditURL: "/admin/main/absensi/" + strconv.FormatInt(id, 10) + "/change/"})
		}
		return rs.Err()
	})
	if err != nil {
		return err
	}
	return s.render(c, "list", "Absensi", "absensi", fiber.Map{
		"Columns": []string{"ID", "Tanggal", "Siswa", "Kelas", "Status"},
		"Rows":    rows, "Q": q, "HasEdit": true,
	})
}

func (s *Server) absensiReadOnly(c *fiber.Ctx) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("ID tidak valid")
	}
	var date, siswa, kelas, by, status string
	var wait sql.NullInt64
	err = s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(cronCtx(), `SELECT a.date, s.fullname, k.name,
			COALESCE(NULLIF(u.full_name, ''), u.username, '-'),
			CASE WHEN a._status != 'tunggu' THEN a._status
			WHEN a.wait_expired_at IS NOT NULL AND a.wait_expired_at <= ? THEN 'bolos'
			ELSE 'tunggu' END, a.wait_expired_at
			FROM absensi a JOIN siswa s ON s.id = a.siswa_id JOIN kelas k ON k.id = s.kelas_id
			LEFT JOIN users u ON u.id = a.by_id WHERE a.id = ?`, time.Now().Unix(), id).
			Scan(&date, &siswa, &kelas, &by, &status, &wait)
	})
	if err != nil {
		return s.redirectMsg(c, "/admin/main/absensi/", "", "Absensi tidak ditemukan")
	}
	waitText := "-"
	if wait.Valid {
		waitText = time.Unix(wait.Int64, 0).In(s.Cfg.Loc).Format("02-01-2006 15:04")
	}
	return s.render(c, "absensi_readonly", "Detail Absensi", "absensi", fiber.Map{
		"ID": id, "Date": date, "Siswa": siswa, "Kelas": kelas, "By": by,
		"Status": status, "WaitUntil": waitText,
	})
}
