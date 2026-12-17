package admin

import (
	"database/sql"
	"html/template"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/db"
)

func (s *Server) registerKunci(g fiber.Router) {
	g.Get("/main/kunciabsensi/", s.kunciList)
	g.Get("/main/kunciabsensi/add/", s.kunciForm)
	g.Post("/main/kunciabsensi/add/", s.kunciSave)
	g.Get("/main/kunciabsensi/:id/change/", s.kunciForm)
	g.Post("/main/kunciabsensi/:id/change/", s.kunciSave)
	g.Post("/main/kunciabsensi/:id/delete/", s.kunciDelete)
}

func (s *Server) kunciList(c *fiber.Ctx) error {
	kelasFilter := c.Query("kelas")
	query := `SELECT ka.id, k.name, ka.date, ka.locked FROM kunci_absensi ka JOIN kelas k ON k.id = ka.kelas_id WHERE 1=1`
	args := []any{}
	if kelasFilter != "" {
		query += ` AND ka.kelas_id = ?`
		args = append(args, kelasFilter)
	}
	query += ` ORDER BY ka.date DESC, ka.id DESC LIMIT 100`
	var rows []Row
	err := s.Store.Read(func(dbc db.DBTX) error {
		rs, err := dbc.QueryContext(cronCtx(), query, args...)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var id int64
			var kelas, date string
			var locked bool
			if err := rs.Scan(&id, &kelas, &date, &locked); err != nil {
				return err
			}
			rows = append(rows, Row{
				ID:        strconv.FormatInt(id, 10),
				Cells:     []template.HTML{esc(strconv.FormatInt(id, 10)), esc(kelas), esc(date), esc(boolText(locked))},
				EditURL:   "/admin/main/kunciabsensi/" + strconv.FormatInt(id, 10) + "/change/",
				DeleteURL: "/admin/main/kunciabsensi/" + strconv.FormatInt(id, 10) + "/delete/",
			})
		}
		return rs.Err()
	})
	if err != nil {
		return err
	}
	return s.render(c, "list", "Kunci Absensi", "kunciabsensi", fiber.Map{
		"Columns":   []string{"ID", "Kelas", "Tanggal", "Locked"},
		"Rows":      rows,
		"SearchURL": "/admin/main/kunciabsensi/",
		"Q":         "",
		"CanAdd":    true,
		"AddURL":    "/admin/main/kunciabsensi/add/",
		"HasEdit":   true,
	})
}

type kunciInput struct {
	Kelas  int64
	Date   string
	Locked bool
}

func (s *Server) kunciForm(c *fiber.Ctx) error {
	id, _ := parseIDParam(c)
	in := kunciInput{Locked: true}
	if id > 0 {
		err := s.Store.Read(func(q db.DBTX) error {
			return q.QueryRowContext(cronCtx(), `SELECT kelas_id, date, locked FROM kunci_absensi WHERE id = ?`, id).Scan(&in.Kelas, &in.Date, &in.Locked)
		})
		if err != nil {
			return s.redirectMsg(c, "/admin/main/kunciabsensi/", "", "Data tidak ditemukan")
		}
	}
	kelasOpts := []Option{{Value: "", Label: "— pilih —"}}
	_ = s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(cronCtx(), `SELECT id, name FROM kelas WHERE active = 1 ORDER BY name`)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var kid int64
			var name string
			rs.Scan(&kid, &name)
			kelasOpts = append(kelasOpts, Option{Value: strconv.FormatInt(kid, 10), Label: name, Selected: kid == in.Kelas})
		}
		return nil
	})
	fields := []Field{
		{Name: "kelas", Label: "Kelas", Kind: "select", Options: kelasOpts},
		{Name: "date", Label: "Tanggal", Kind: "date", Value: in.Date, Required: true},
		{Name: "locked", Label: "Locked", Kind: "checkbox", Value: boolCheck(in.Locked)},
	}
	title := "Tambah Kunci Absensi"
	if id > 0 {
		title = "Ubah Kunci Absensi"
	}
	return s.render(c, "form", title, "kunciabsensi", fiber.Map{
		"Fields":    fields,
		"Err":       c.Query("err"),
		"CSRF":      s.ensureCSRF(c),
		"CancelURL": "/admin/main/kunciabsensi/",
	})
}

func (s *Server) kunciSave(c *fiber.Ctx) error {
	id, _ := parseIDParam(c)
	back := "/admin/main/kunciabsensi/add/"
	if id > 0 {
		back = "/admin/main/kunciabsensi/" + strconv.FormatInt(id, 10) + "/change/"
	}
	in := kunciInput{
		Kelas:  parseFormInt64(c.FormValue("kelas")),
		Date:   strings.TrimSpace(c.FormValue("date")),
		Locked: checkboxOn(c, "locked"),
	}
	if in.Kelas == 0 || in.Date == "" {
		return s.redirectMsg(c, back, "", "Kelas dan tanggal wajib diisi")
	}
	err := s.Store.Write(func(tx *sql.Tx) error {
		if id > 0 {
			_, err := tx.Exec(`UPDATE kunci_absensi SET kelas_id = ?, date = ?, locked = ? WHERE id = ?`, in.Kelas, in.Date, boolInt(in.Locked), id)
			return err
		}
		_, err := tx.Exec(`INSERT INTO kunci_absensi (kelas_id, date, locked) VALUES (?, ?, ?)`, in.Kelas, in.Date, boolInt(in.Locked))
		return err
	})
	if err != nil {
		if isUniqueErr(err) {
			return s.redirectMsg(c, back, "", "Kunci untuk kelas dan tanggal tersebut sudah ada")
		}
		return s.redirectMsg(c, back, "", "Gagal menyimpan: "+err.Error())
	}
	return s.redirectMsg(c, "/admin/main/kunciabsensi/", "Kunci absensi disimpan", "")
}

func (s *Server) kunciDelete(c *fiber.Ctx) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("ID tidak valid")
	}
	if err := s.Store.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`DELETE FROM kunci_absensi WHERE id = ?`, id)
		return err
	}); err != nil {
		return s.redirectMsg(c, "/admin/main/kunciabsensi/", "", "Gagal menghapus")
	}
	return s.redirectMsg(c, "/admin/main/kunciabsensi/", "Kunci absensi dihapus", "")
}
