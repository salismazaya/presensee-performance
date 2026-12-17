package admin

import (
	"bytes"
	"database/sql"
	"html/template"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/db"
)

func (s *Server) registerSiswa(g fiber.Router) {
	g.Get("/main/siswa/", s.siswaList)
	g.Post("/main/siswa/", s.siswaBulk)
	g.Get("/main/siswa/add/", s.siswaForm)
	g.Post("/main/siswa/add/", s.siswaSave)
	g.Get("/main/siswa/:id/change/", s.siswaForm)
	g.Post("/main/siswa/:id/change/", s.siswaSave)
	g.Post("/main/siswa/:id/delete/", s.siswaDelete)
}

func (s *Server) siswaList(c *fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q"))
	kelasFilter := c.Query("kelas")
	query := `SELECT s.id, s.fullname, k.name, COALESCE(s.nis, ''), COALESCE(s.nisn, '') FROM siswa s JOIN kelas k ON k.id = s.kelas_id WHERE 1=1`
	args := []any{}
	if q != "" {
		query += ` AND s.fullname LIKE ?`
		args = append(args, "%"+q+"%")
	}
	if kelasFilter != "" {
		query += ` AND s.kelas_id = ?`
		args = append(args, kelasFilter)
	}
	query += ` ORDER BY s.id LIMIT 100`

	var rows []Row
	err := s.Store.Read(func(dbc db.DBTX) error {
		rs, err := dbc.QueryContext(cronCtx(), query, args...)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var id int64
			var fullname, kelas, nis, nisn string
			if err := rs.Scan(&id, &fullname, &kelas, &nis, &nisn); err != nil {
				return err
			}
			rows = append(rows, Row{
				ID: strconv.FormatInt(id, 10),
				Cells: []template.HTML{
					esc(strconv.FormatInt(id, 10)),
					esc(fullname),
					esc(kelas),
					esc(nis),
					esc(nisn),
				},
				EditURL:   "/admin/main/siswa/" + strconv.FormatInt(id, 10) + "/change/",
				DeleteURL: "/admin/main/siswa/" + strconv.FormatInt(id, 10) + "/delete/",
			})
		}
		return rs.Err()
	})
	if err != nil {
		return err
	}
	return s.render(c, "list", "Siswa", "siswa", fiber.Map{
		"Columns":    []string{"ID", "Nama Lengkap", "Kelas", "NIS", "NISN"},
		"Rows":       rows,
		"SearchURL":  "/admin/main/siswa/",
		"Q":          q,
		"CanAdd":     true,
		"AddURL":     "/admin/main/siswa/add/",
		"HasEdit":    true,
		"Selectable": true,
		"BulkURL":    "/admin/main/siswa/",
	})
}

type siswaInput struct {
	Fullname string
	Kelas    int64
	Nis      string
	Nisn     string
}

func (s *Server) siswaForm(c *fiber.Ctx) error {
	id, _ := parseIDParam(c)
	in := siswaInput{}
	if id > 0 {
		err := s.Store.Read(func(q db.DBTX) error {
			return q.QueryRowContext(cronCtx(), `SELECT fullname, kelas_id, COALESCE(nis, ''), COALESCE(nisn, '') FROM siswa WHERE id = ?`, id).
				Scan(&in.Fullname, &in.Kelas, &in.Nis, &in.Nisn)
		})
		if err != nil {
			return s.redirectMsg(c, "/admin/main/siswa/", "", "Siswa tidak ditemukan")
		}
	}
	return s.renderSiswaForm(c, id, in, c.Query("err"))
}

func (s *Server) renderSiswaForm(c *fiber.Ctx, id int64, in siswaInput, errMsg string) error {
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
		{Name: "fullname", Label: "Nama Lengkap", Kind: "text", Value: in.Fullname, Required: true},
		{Name: "kelas", Label: "Kelas", Kind: "select", Options: kelasOpts},
		{Name: "nis", Label: "NIS", Kind: "text", Value: in.Nis},
		{Name: "nisn", Label: "NISN", Kind: "text", Value: in.Nisn},
		{Name: "photo", Label: "Foto", Kind: "file"},
	}
	title := "Tambah Siswa"
	if id > 0 {
		title = "Ubah Siswa"
	}
	return s.render(c, "form", title, "siswa", fiber.Map{
		"Fields":    fields,
		"Err":       errMsg,
		"CSRF":      s.ensureCSRF(c),
		"CancelURL": "/admin/main/siswa/",
	})
}

func (s *Server) siswaSave(c *fiber.Ctx) error {
	id, _ := parseIDParam(c)
	back := "/admin/main/siswa/add/"
	if id > 0 {
		back = "/admin/main/siswa/" + strconv.FormatInt(id, 10) + "/change/"
	}
	in := siswaInput{
		Fullname: strings.TrimSpace(c.FormValue("fullname")),
		Kelas:    parseFormInt64(c.FormValue("kelas")),
		Nis:      strings.TrimSpace(c.FormValue("nis")),
		Nisn:     strings.TrimSpace(c.FormValue("nisn")),
	}
	if in.Fullname == "" || in.Kelas == 0 {
		return s.redirectMsg(c, back, "", "Nama dan kelas wajib diisi")
	}
	var oldPhoto string
	if id > 0 {
		_ = s.Store.Read(func(q db.DBTX) error {
			return q.QueryRowContext(cronCtx(), `SELECT COALESCE(photo, '') FROM siswa WHERE id = ?`, id).Scan(&oldPhoto)
		})
	}
	photo, err := saveUpload(c, s.Cfg.MediaDir, "photo", oldPhoto)
	if err != nil {
		return err
	}
	err = s.Store.Write(func(tx *sql.Tx) error {
		if id > 0 {
			_, err := tx.Exec(`UPDATE siswa SET fullname = ?, kelas_id = ?, nis = ?, nisn = ?, photo = ? WHERE id = ?`,
				in.Fullname, in.Kelas, nullIfEmpty(in.Nis), nullIfEmpty(in.Nisn), nullIfEmpty(photo), id)
			return err
		}
		_, err := tx.Exec(`INSERT INTO siswa (fullname, kelas_id, nis, nisn, photo) VALUES (?, ?, ?, ?, ?)`,
			in.Fullname, in.Kelas, nullIfEmpty(in.Nis), nullIfEmpty(in.Nisn), nullIfEmpty(photo))
		return err
	})
	if err != nil {
		return s.redirectMsg(c, back, "", "Gagal menyimpan siswa: "+err.Error())
	}
	return s.redirectMsg(c, "/admin/main/siswa/", "Siswa disimpan", "")
}

func (s *Server) siswaDelete(c *fiber.Ctx) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("ID tidak valid")
	}
	var absensiCount int
	var photo string
	_ = s.Store.Read(func(q db.DBTX) error {
		if err := q.QueryRowContext(cronCtx(), `SELECT COUNT(*) FROM absensi WHERE siswa_id = ?`, id).Scan(&absensiCount); err != nil {
			return err
		}
		return q.QueryRowContext(cronCtx(), `SELECT COALESCE(photo, '') FROM siswa WHERE id = ?`, id).Scan(&photo)
	})
	if absensiCount > 0 {
		return s.redirectMsg(c, "/admin/main/siswa/", "", "Tidak bisa menghapus siswa yang sudah punya absensi")
	}
	err = s.Store.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`DELETE FROM siswa WHERE id = ?`, id)
		return err
	})
	if err != nil {
		return s.redirectMsg(c, "/admin/main/siswa/", "", "Gagal menghapus siswa")
	}
	removeUpload(s.Cfg.MediaDir, photo)
	return s.redirectMsg(c, "/admin/main/siswa/", "Siswa dihapus", "")
}

func (s *Server) siswaBulk(c *fiber.Ctx) error {
	action := c.FormValue("action")
	idsRaw := formMulti(c, "ids")
	if action != "export_kartu" || len(idsRaw) == 0 {
		return s.redirectMsg(c, "/admin/main/siswa/", "", "Pilih siswa dan aksi terlebih dahulu")
	}
	if len(idsRaw) > 100 {
		return s.redirectMsg(c, "/admin/main/siswa/", "", "Hanya bisa memproses maksimal 100 siswa")
	}
	var ids []any
	for _, v := range idsRaw {
		if n := parseFormInt64(v); n > 0 {
			ids = append(ids, n)
		}
	}
	type kartuSiswa struct {
		Fullname string
		Kelas    string
	}
	var siswas []kartuSiswa
	var kop string
	err := s.Store.Read(func(q db.DBTX) error {
		placeholders := strings.TrimSuffix(strings.Repeat("?,", len(ids)), ",")
		rs, err := q.QueryContext(cronCtx(), `SELECT s.fullname, k.name FROM siswa s JOIN kelas k ON k.id = s.kelas_id WHERE s.id IN (`+placeholders+`) ORDER BY k.name, s.fullname`, ids...)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var k kartuSiswa
			if err := rs.Scan(&k.Fullname, &k.Kelas); err != nil {
				return err
			}
			siswas = append(siswas, k)
		}
		_ = q.QueryRowContext(cronCtx(), `SELECT COALESCE(kop_sekolah, '') FROM data ORDER BY id DESC LIMIT 1`).Scan(&kop)
		return rs.Err()
	})
	if err != nil {
		return err
	}
	tmpl, err := template.New("kartu").ParseFS(fs, "templates/kartu.html")
	if err != nil {
		return err
	}
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, fiber.Map{"Siswas": siswas, "Kop": kop}); err != nil {
		return err
	}
	c.Type("html")
	return c.Send(buf.Bytes())
}
