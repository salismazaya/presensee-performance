package admin

import (
	"database/sql"
	"html/template"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/db"
)

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Server) registerKelas(g fiber.Router) {
	g.Get("/main/kelas/", s.kelasList)
	g.Get("/main/kelas/add/", s.kelasForm)
	g.Post("/main/kelas/add/", s.kelasSave)
	g.Get("/main/kelas/:id/change/", s.kelasForm)
	g.Post("/main/kelas/:id/change/", s.kelasSave)
	g.Post("/main/kelas/:id/delete/", s.kelasDelete)
}

func (s *Server) kelasList(c *fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q"))
	query := `
		SELECT k.id, k.name, COALESCE(NULLIF(u.full_name, ''), u.username, '-'),
		       COALESCE((SELECT group_concat(COALESCE(NULLIF(u2.full_name, ''), u2.username), ', ')
		                 FROM kelas_sekretaris ks JOIN users u2 ON u2.id = ks.user_id WHERE ks.kelas_id = k.id), '-'),
		       k.active
		FROM kelas k LEFT JOIN users u ON u.id = k.wali_kelas_id
		WHERE 1=1`
	args := []any{}
	if q != "" {
		query += ` AND k.name LIKE ?`
		args = append(args, "%"+q+"%")
	}
	query += ` ORDER BY k.active DESC, k.name LIMIT 100`

	var rows []Row
	err := s.Store.Read(func(dbc db.DBTX) error {
		rs, err := dbc.QueryContext(cronCtx(), query, args...)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var id int64
			var name, wali, sek string
			var active bool
			if err := rs.Scan(&id, &name, &wali, &sek, &active); err != nil {
				return err
			}
			label := name
			if !active {
				label += " (TIDAK AKTIF)"
			}
			rows = append(rows, Row{
				ID: strconv.FormatInt(id, 10),
				Cells: []template.HTML{
					esc(strconv.FormatInt(id, 10)),
					esc(label),
					esc(wali),
					esc(sek),
					esc(boolText(active)),
				},
				EditURL:   "/admin/main/kelas/" + strconv.FormatInt(id, 10) + "/change/",
				DeleteURL: "/admin/main/kelas/" + strconv.FormatInt(id, 10) + "/delete/",
			})
		}
		return rs.Err()
	})
	if err != nil {
		return err
	}
	return s.render(c, "list", "Kelas", "kelas", fiber.Map{
		"Columns":   []string{"ID", "Nama", "Wali Kelas", "Sekretaris", "Aktif"},
		"Rows":      rows,
		"SearchURL": "/admin/main/kelas/",
		"Q":         q,
		"CanAdd":    true,
		"AddURL":    "/admin/main/kelas/add/",
		"HasEdit":   true,
	})
}

type kelasInput struct {
	Name       string
	Active     bool
	Wali       int64
	Sekretaris []int64
	SiswaBaru  []string
}

func (s *Server) kelasForm(c *fiber.Ctx) error {
	id, _ := parseIDParam(c)
	in := kelasInput{Active: true}
	if id > 0 {
		err := s.Store.Read(func(q db.DBTX) error {
			var wali sql.NullInt64
			err := q.QueryRowContext(cronCtx(), `SELECT name, active, wali_kelas_id FROM kelas WHERE id = ?`, id).Scan(&in.Name, &in.Active, &wali)
			if err != nil {
				return err
			}
			if wali.Valid {
				in.Wali = wali.Int64
			}
			rs, err := q.QueryContext(cronCtx(), `SELECT user_id FROM kelas_sekretaris WHERE kelas_id = ?`, id)
			if err != nil {
				return err
			}
			defer rs.Close()
			for rs.Next() {
				var uid int64
				if err := rs.Scan(&uid); err != nil {
					return err
				}
				in.Sekretaris = append(in.Sekretaris, uid)
			}
			return rs.Err()
		})
		if err != nil {
			return s.redirectMsg(c, "/admin/main/kelas/", "", "Kelas tidak ditemukan")
		}
	}
	return s.renderKelasForm(c, id, in, c.Query("err"))
}

func (s *Server) renderKelasForm(c *fiber.Ctx, id int64, in kelasInput, errMsg string) error {
	waliOpts := []Option{{Value: "", Label: "— tidak ada —"}}
	sekOpts := []Option{}
	_ = s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(cronCtx(), `
			SELECT u.id, COALESCE(NULLIF(u.full_name, ''), u.username)
			FROM users u WHERE u.type = 'wali_kelas'
			AND NOT EXISTS (SELECT 1 FROM kelas k2 WHERE k2.wali_kelas_id = u.id AND k2.id != ?)
			ORDER BY u.username`, id)
		if err != nil {
			return err
		}
		for rs.Next() {
			var uid int64
			var name string
			rs.Scan(&uid, &name)
			waliOpts = append(waliOpts, Option{Value: strconv.FormatInt(uid, 10), Label: name, Selected: uid == in.Wali})
		}
		rs.Close()

		checked := map[int64]bool{}
		for _, x := range in.Sekretaris {
			checked[x] = true
		}
		rs2, err := q.QueryContext(cronCtx(), `
			SELECT u.id, COALESCE(NULLIF(u.full_name, ''), u.username)
			FROM users u WHERE u.type = 'sekretaris'
			AND NOT EXISTS (SELECT 1 FROM kelas_sekretaris ks WHERE ks.user_id = u.id AND ks.kelas_id != ?)
			ORDER BY u.username`, id)
		if err != nil {
			return err
		}
		defer rs2.Close()
		for rs2.Next() {
			var uid int64
			var name string
			rs2.Scan(&uid, &name)
			sekOpts = append(sekOpts, Option{Value: strconv.FormatInt(uid, 10), Label: name, Checked: checked[uid], FieldName: "sekretaris"})
		}
		return rs2.Err()
	})
	fields := []Field{
		{Name: "name", Label: "Nama Kelas", Kind: "text", Value: in.Name, Required: true},
		{Name: "active", Label: "Aktif", Kind: "checkbox", Value: boolCheck(in.Active)},
		{Name: "wali_kelas", Label: "Wali Kelas", Kind: "select", Options: waliOpts},
		{Name: "sekretaris", Label: "Sekretaris", Kind: "multiselect", Options: sekOpts},
		{Name: "siswa_baru", Label: "Tambah Siswa", Kind: "repeatable", Values: in.SiswaBaru, Help: "Opsional: tambah satu baris per nama siswa yang masuk kelas ini"},
	}
	title := "Tambah Kelas"
	if id > 0 {
		title = "Ubah Kelas"
	}
	return s.render(c, "form", title, "kelas", fiber.Map{
		"Fields":    fields,
		"Err":       errMsg,
		"CSRF":      s.ensureCSRF(c),
		"CancelURL": "/admin/main/kelas/",
	})
}

func (s *Server) kelasSave(c *fiber.Ctx) error {
	id, _ := parseIDParam(c)
	back := "/admin/main/kelas/add/"
	if id > 0 {
		back = "/admin/main/kelas/" + strconv.FormatInt(id, 10) + "/change/"
	}
	in := kelasInput{
		Name:      strings.TrimSpace(c.FormValue("name")),
		Active:    checkboxOn(c, "active"),
		Wali:      parseFormInt64(c.FormValue("wali_kelas")),
		SiswaBaru: formMulti(c, "siswa_baru"),
	}
	if in.Name == "" {
		return s.redirectMsg(c, back, "", "Nama kelas wajib diisi")
	}
	for _, v := range formMulti(c, "sekretaris") {
		if n := parseFormInt64(v); n > 0 {
			in.Sekretaris = append(in.Sekretaris, n)
		}
	}

	// validate wali type
	if in.Wali > 0 {
		var typ sql.NullString
		err := s.Store.Read(func(q db.DBTX) error {
			return q.QueryRowContext(cronCtx(), `SELECT type FROM users WHERE id = ?`, in.Wali).Scan(&typ)
		})
		if err != nil || typ.String != "wali_kelas" {
			return s.redirectMsg(c, back, "", "User wali kelas tidak valid")
		}
	}
	for _, sid := range in.Sekretaris {
		var typ sql.NullString
		err := s.Store.Read(func(q db.DBTX) error {
			return q.QueryRowContext(cronCtx(), `SELECT type FROM users WHERE id = ?`, sid).Scan(&typ)
		})
		if err != nil || typ.String != "sekretaris" {
			return s.redirectMsg(c, back, "", "User sekretaris tidak valid")
		}
		var other int
		_ = s.Store.Read(func(q db.DBTX) error {
			return q.QueryRowContext(cronCtx(), `SELECT COUNT(*) FROM kelas_sekretaris WHERE user_id = ? AND kelas_id != ?`, sid, id).Scan(&other)
		})
		if other > 0 {
			return s.redirectMsg(c, back, "", "Sekretaris sudah terdaftar di kelas lain")
		}
	}

	err := s.Store.Write(func(tx *sql.Tx) error {
		var kelasID = id
		if id > 0 {
			if _, err := tx.Exec(`UPDATE kelas SET name = ?, active = ? WHERE id = ?`, in.Name, boolInt(in.Active), id); err != nil {
				return err
			}
		} else {
			res, err := tx.Exec(`INSERT INTO kelas (name, active) VALUES (?, ?)`, in.Name, boolInt(in.Active))
			if err != nil {
				return err
			}
			kelasID, _ = res.LastInsertId()
		}
		if in.Wali > 0 {
			if _, err := tx.Exec(`UPDATE kelas SET wali_kelas_id = ? WHERE id = ?`, in.Wali, kelasID); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(`UPDATE kelas SET wali_kelas_id = NULL WHERE id = ?`, kelasID); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM kelas_sekretaris WHERE kelas_id = ?`, kelasID); err != nil {
			return err
		}
		for _, sid := range in.Sekretaris {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO kelas_sekretaris (kelas_id, user_id) VALUES (?, ?)`, kelasID, sid); err != nil {
				return err
			}
		}
		for _, name := range in.SiswaBaru {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if _, err := tx.Exec(`INSERT INTO siswa (fullname, kelas_id) VALUES (?, ?)`, name, kelasID); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		if isUniqueErr(err) {
			return s.redirectMsg(c, back, "", "Nama kelas sudah dipakai")
		}
		return err
	}
	return s.redirectMsg(c, "/admin/main/kelas/", "Kelas disimpan", "")
}

func (s *Server) kelasDelete(c *fiber.Ctx) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("ID tidak valid")
	}
	var siswaCount int
	_ = s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(cronCtx(), `SELECT COUNT(*) FROM siswa WHERE kelas_id = ?`, id).Scan(&siswaCount)
	})
	if siswaCount > 0 {
		return s.redirectMsg(c, "/admin/main/kelas/", "", "Tidak bisa menghapus kelas yang masih punya siswa")
	}
	if err := s.Store.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`DELETE FROM kelas WHERE id = ?`, id)
		return err
	}); err != nil {
		return s.redirectMsg(c, "/admin/main/kelas/", "", "Gagal menghapus kelas")
	}
	return s.redirectMsg(c, "/admin/main/kelas/", "Kelas dihapus", "")
}
