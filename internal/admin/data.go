package admin

import (
	"database/sql"
	"html/template"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/db"
)

func (s *Server) registerData(g fiber.Router) {
	g.Get("/main/data/", s.dataList)
	g.Get("/main/data/add/", s.dataForm)
	g.Post("/main/data/add/", s.dataSave)
	g.Get("/main/data/:id/change/", s.dataForm)
	g.Post("/main/data/:id/change/", s.dataSave)
	g.Post("/main/data/:id/delete/", s.dataDeny)
}

func (s *Server) dataDeny(c *fiber.Ctx) error {
	return c.Status(fiber.StatusForbidden).SendString("Aksi tidak diizinkan")
}

func (s *Server) dataList(c *fiber.Ctx) error {
	var rows []Row
	count := 0
	_ = s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(cronCtx(), `SELECT id, nama_sekolah, nama_aplikasi FROM data ORDER BY id`)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var id int64
			var sekolah, app string
			if err := rs.Scan(&id, &sekolah, &app); err != nil {
				return err
			}
			count++
			rows = append(rows, Row{
				ID:      strconv.FormatInt(id, 10),
				Cells:   []template.HTML{esc(strconv.FormatInt(id, 10)), esc(sekolah), esc(app)},
				EditURL: "/admin/main/data/" + strconv.FormatInt(id, 10) + "/change/",
			})
		}
		return rs.Err()
	})
	return s.render(c, "list", "Data Sekolah", "data", fiber.Map{
		"Columns": []string{"ID", "Nama Sekolah", "Nama Aplikasi"},
		"Rows":    rows,
		"Q":       "",
		"CanAdd":  count == 0,
		"AddURL":  "/admin/main/data/add/",
		"HasEdit": true,
	})
}

type dataInput struct {
	NamaSekolah      string
	DeskripsiSekolah string
	NamaAplikasi     string
}

func (s *Server) dataForm(c *fiber.Ctx) error {
	id, _ := parseIDParam(c)
	in := dataInput{NamaAplikasi: "Presensee"}
	if id == 0 {
		if s.countRows("data") > 0 {
			return c.Status(fiber.StatusForbidden).SendString("Data sudah ada, silakan edit")
		}
	} else {
		err := s.Store.Read(func(q db.DBTX) error {
			var deskripsi sql.NullString
			err := q.QueryRowContext(cronCtx(), `SELECT nama_sekolah, deskripsi_sekolah, nama_aplikasi FROM data WHERE id = ?`, id).
				Scan(&in.NamaSekolah, &deskripsi, &in.NamaAplikasi)
			in.DeskripsiSekolah = deskripsi.String
			return err
		})
		if err != nil {
			return s.redirectMsg(c, "/admin/main/data/", "", "Data tidak ditemukan")
		}
	}
	fields := []Field{
		{Name: "nama_sekolah", Label: "Nama Sekolah", Kind: "text", Value: in.NamaSekolah, Required: true},
		{Name: "nama_aplikasi", Label: "Nama Aplikasi", Kind: "text", Value: in.NamaAplikasi},
		{Name: "deskripsi_sekolah", Label: "Deskripsi Sekolah", Kind: "textarea", Value: in.DeskripsiSekolah},
		{Name: "logo_sekolah", Label: "Logo Sekolah", Kind: "file"},
		{Name: "kop_sekolah", Label: "Kop Sekolah", Kind: "file", Help: "Disarankan gambar webp"},
	}
	title := "Tambah Data Sekolah"
	if id > 0 {
		title = "Ubah Data Sekolah"
	}
	return s.render(c, "form", title, "data", fiber.Map{
		"Fields":    fields,
		"Err":       c.Query("err"),
		"CSRF":      s.ensureCSRF(c),
		"CancelURL": "/admin/main/data/",
	})
}

func (s *Server) dataSave(c *fiber.Ctx) error {
	id, _ := parseIDParam(c)
	back := "/admin/main/data/add/"
	if id > 0 {
		back = "/admin/main/data/" + strconv.FormatInt(id, 10) + "/change/"
	}
	in := dataInput{
		NamaSekolah:      strings.TrimSpace(c.FormValue("nama_sekolah")),
		DeskripsiSekolah: c.FormValue("deskripsi_sekolah"),
		NamaAplikasi:     strings.TrimSpace(c.FormValue("nama_aplikasi")),
	}
	if in.NamaSekolah == "" {
		return s.redirectMsg(c, back, "", "Nama sekolah wajib diisi")
	}
	if in.NamaAplikasi == "" {
		in.NamaAplikasi = "Presensee"
	}
	var oldLogo, oldKop string
	if id > 0 {
		_ = s.Store.Read(func(q db.DBTX) error {
			return q.QueryRowContext(cronCtx(), `SELECT COALESCE(logo_sekolah, ''), COALESCE(kop_sekolah, '') FROM data WHERE id = ?`, id).Scan(&oldLogo, &oldKop)
		})
	}
	logo, err := saveUpload(c, s.Cfg.MediaDir, "logo_sekolah", oldLogo)
	if err != nil {
		return err
	}
	kop, err := saveUpload(c, s.Cfg.MediaDir, "kop_sekolah", oldKop)
	if err != nil {
		return err
	}
	err = s.Store.Write(func(tx *sql.Tx) error {
		if id > 0 {
			_, err := tx.Exec(`UPDATE data SET nama_sekolah = ?, deskripsi_sekolah = ?, nama_aplikasi = ?, logo_sekolah = ?, kop_sekolah = ? WHERE id = ?`,
				in.NamaSekolah, nullIfEmpty(in.DeskripsiSekolah), in.NamaAplikasi, nullIfEmpty(logo), nullIfEmpty(kop), id)
			return err
		}
		var n int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM data`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return errDuplicate
		}
		_, err := tx.Exec(`INSERT INTO data (nama_sekolah, deskripsi_sekolah, nama_aplikasi, logo_sekolah, kop_sekolah) VALUES (?, ?, ?, ?, ?)`,
			in.NamaSekolah, nullIfEmpty(in.DeskripsiSekolah), in.NamaAplikasi, nullIfEmpty(logo), nullIfEmpty(kop))
		return err
	})
	if err != nil {
		if err == errDuplicate {
			return c.Status(fiber.StatusForbidden).SendString("Data sudah ada")
		}
		return s.redirectMsg(c, back, "", "Gagal menyimpan data: "+err.Error())
	}
	return s.redirectMsg(c, "/admin/main/data/", "Data sekolah disimpan", "")
}
