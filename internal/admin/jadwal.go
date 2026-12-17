package admin

import (
	"database/sql"
	"html/template"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/salismazaya/presensee-performance/internal/db"
)

var dayNames = []string{"senin", "selasa", "rabu", "kamis", "jumat", "sabtu"}

func (s *Server) registerJadwal(g fiber.Router) {
	g.Get("/main/absensisession/", s.jadwalList)
	g.Get("/main/absensisession/add/", s.jadwalForm)
	g.Post("/main/absensisession/add/", s.jadwalSave)
	g.Get("/main/absensisession/:id/change/", s.jadwalForm)
	g.Post("/main/absensisession/:id/change/", s.jadwalSave)
	g.Post("/main/absensisession/:id/delete/", s.jadwalDelete)
}

func (s *Server) jadwalList(c *fiber.Ctx) error {
	query := `
		SELECT s.id,
		       COALESCE((SELECT group_concat(k.name, ', ') FROM absensi_session_kelas sk JOIN kelas k ON k.id = sk.kelas_id WHERE sk.session_id = s.id), '-'),
		       s.senin, s.selasa, s.rabu, s.kamis, s.jumat, s.sabtu,
		       s.jam_masuk, s.jam_masuk_toleransi, s.jam_keluar
		FROM absensi_sessions s ORDER BY s.rowid DESC LIMIT 100`
	var rows []Row
	err := s.Store.Read(func(dbc db.DBTX) error {
		rs, err := dbc.QueryContext(cronCtx(), query)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var id, kelas, jamMasuk, jamKeluar string
			var days [6]bool
			var toleransi int64
			if err := rs.Scan(&id, &kelas, &days[0], &days[1], &days[2], &days[3], &days[4], &days[5], &jamMasuk, &toleransi, &jamKeluar); err != nil {
				return err
			}
			var activeDays []string
			for i, d := range days {
				if d {
					activeDays = append(activeDays, strings.Title(dayNames[i]))
				}
			}
			shortID := id
			if len(shortID) > 8 {
				shortID = shortID[:8]
			}
			rows = append(rows, Row{
				ID: id,
				Cells: []template.HTML{
					esc(shortID),
					esc(kelas),
					esc(strings.Join(activeDays, ", ")),
					esc(jamMasuk),
					esc(strconv.FormatInt(toleransi/60, 10) + " mnt"),
					esc(jamKeluar),
				},
				EditURL:   "/admin/main/absensisession/" + id + "/change/",
				DeleteURL: "/admin/main/absensisession/" + id + "/delete/",
			})
		}
		return rs.Err()
	})
	if err != nil {
		return err
	}
	return s.render(c, "list", "Jadwal Absensi (QR)", "absensisession", fiber.Map{
		"Columns": []string{"ID", "Kelas", "Hari", "Jam Masuk", "Toleransi", "Jam Keluar"},
		"Rows":    rows,
		"Q":       "",
		"CanAdd":  true,
		"AddURL":  "/admin/main/absensisession/add/",
		"HasEdit": true,
	})
}

type jadwalInput struct {
	ID                   string
	Days                 [6]bool
	JamMasuk             string
	JamMasukToleransiDet int64
	JamKeluarMulaiAbsen  string
	JamKeluar            string
	Kelas                []int64
}

func (s *Server) jadwalForm(c *fiber.Ctx) error {
	id := c.Params("id")
	in := jadwalInput{JamMasukToleransiDet: 900}
	if id != "" {
		err := s.Store.Read(func(q db.DBTX) error {
			var tol int64
			var mulai sql.NullString
			err := q.QueryRowContext(cronCtx(), `
				SELECT senin, selasa, rabu, kamis, jumat, sabtu, jam_masuk, jam_masuk_toleransi, jam_keluar_mulai_absen, jam_keluar
				FROM absensi_sessions WHERE id = ?`, id).Scan(
				&in.Days[0], &in.Days[1], &in.Days[2], &in.Days[3], &in.Days[4], &in.Days[5],
				&in.JamMasuk, &tol, &mulai, &in.JamKeluar)
			if err != nil {
				return err
			}
			in.ID = id
			in.JamMasukToleransiDet = tol
			in.JamKeluarMulaiAbsen = mulai.String
			rs, err := q.QueryContext(cronCtx(), `SELECT kelas_id FROM absensi_session_kelas WHERE session_id = ?`, id)
			if err != nil {
				return err
			}
			defer rs.Close()
			for rs.Next() {
				var kid int64
				if err := rs.Scan(&kid); err != nil {
					return err
				}
				in.Kelas = append(in.Kelas, kid)
			}
			return rs.Err()
		})
		if err != nil {
			return s.redirectMsg(c, "/admin/main/absensisession/", "", "Jadwal tidak ditemukan")
		}
	}

	kelasChecked := map[int64]bool{}
	for _, k := range in.Kelas {
		kelasChecked[k] = true
	}
	kelasOpts := []Option{}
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
			kelasOpts = append(kelasOpts, Option{Value: strconv.FormatInt(kid, 10), Label: name, Checked: kelasChecked[kid], FieldName: "kelas"})
		}
		return nil
	})
	var fields []Field
	for i, d := range dayNames {
		fields = append(fields, Field{Name: d, Label: strings.Title(d), Kind: "checkbox", Value: boolCheck(in.Days[i])})
	}
	fields = append(fields,
		Field{Name: "jam_masuk", Label: "Jam Masuk", Kind: "time", Value: hhmm(in.JamMasuk), Required: true},
		Field{Name: "toleransi_menit", Label: "Toleransi (menit)", Kind: "number", Value: strconv.FormatInt(in.JamMasukToleransiDet/60, 10)},
		Field{Name: "jam_keluar_mulai_absen", Label: "Jam Pulang Mulai Absen", Kind: "time", Value: hhmm(in.JamKeluarMulaiAbsen)},
		Field{Name: "jam_keluar", Label: "Jam Keluar", Kind: "time", Value: hhmm(in.JamKeluar), Required: true},
		Field{Name: "kelas", Label: "Kelas", Kind: "multiselect", Options: kelasOpts, Required: true},
	)
	title := "Tambah Jadwal Absensi"
	if id != "" {
		title = "Ubah Jadwal Absensi"
	}
	return s.render(c, "form", title, "absensisession", fiber.Map{
		"Fields":    fields,
		"Err":       c.Query("err"),
		"CSRF":      s.ensureCSRF(c),
		"CancelURL": "/admin/main/absensisession/",
	})
}

func hhmm(v string) string {
	if len(v) >= 5 {
		return v[:5]
	}
	return v
}

func (s *Server) jadwalSave(c *fiber.Ctx) error {
	id := c.Params("id")
	back := "/admin/main/absensisession/add/"
	if id != "" {
		back = "/admin/main/absensisession/" + id + "/change/"
	}
	in := jadwalInput{
		JamMasuk:            c.FormValue("jam_masuk"),
		JamKeluarMulaiAbsen: c.FormValue("jam_keluar_mulai_absen"),
		JamKeluar:           c.FormValue("jam_keluar"),
	}
	for i, d := range dayNames {
		in.Days[i] = checkboxOn(c, d)
	}
	tolMenit := parseFormInt64(c.FormValue("toleransi_menit"))
	if tolMenit < 0 {
		tolMenit = 0
	}
	in.JamMasukToleransiDet = tolMenit * 60
	for _, v := range formMulti(c, "kelas") {
		if kid := parseFormInt64(v); kid > 0 {
			in.Kelas = append(in.Kelas, kid)
		}
	}
	if in.JamMasuk == "" || in.JamKeluar == "" {
		return s.redirectMsg(c, back, "", "Jam masuk dan jam keluar wajib diisi")
	}
	if len(in.Kelas) == 0 {
		return s.redirectMsg(c, back, "", "Pilih minimal satu kelas")
	}

	// conflict check
	hasDay := false
	for _, d := range in.Days {
		if d {
			hasDay = true
		}
	}
	if hasDay {
		var conflictClass string
		_ = s.Store.Read(func(q db.DBTX) error {
			rs, err := q.QueryContext(cronCtx(), `
				SELECT k.name, s.id, s.senin, s.selasa, s.rabu, s.kamis, s.jumat, s.sabtu
				FROM absensi_sessions s
				JOIN absensi_session_kelas sk ON sk.session_id = s.id
				JOIN kelas k ON k.id = sk.kelas_id
				WHERE s.id != ?`, id)
			if err != nil {
				return err
			}
			defer rs.Close()
			wanted := map[int64]bool{}
			for _, kid := range in.Kelas {
				wanted[kid] = true
			}
			for rs.Next() {
				var name, sid string
				var days [6]bool
				if err := rs.Scan(&name, &sid, &days[0], &days[1], &days[2], &days[3], &days[4], &days[5]); err != nil {
					return err
				}
				for i := 0; i < 6; i++ {
					if days[i] && in.Days[i] {
						conflictClass = name
					}
				}
			}
			return nil
		})
		if conflictClass != "" {
			return s.redirectMsg(c, back, "", "Jadwal kelas "+conflictClass+" bentrok")
		}
	}

	var mulai any
	if in.JamKeluarMulaiAbsen != "" {
		mulai = in.JamKeluarMulaiAbsen
	}
	newID := id
	if newID == "" {
		newID = uuid.NewString()
	}
	err := s.Store.Write(func(tx *sql.Tx) error {
		if id != "" {
			if _, err := tx.Exec(`UPDATE absensi_sessions SET senin=?, selasa=?, rabu=?, kamis=?, jumat=?, sabtu=?,
				jam_masuk=?, jam_masuk_toleransi=?, jam_keluar_mulai_absen=?, jam_keluar=? WHERE id = ?`,
				boolInt(in.Days[0]), boolInt(in.Days[1]), boolInt(in.Days[2]), boolInt(in.Days[3]), boolInt(in.Days[4]), boolInt(in.Days[5]),
				in.JamMasuk, in.JamMasukToleransiDet, mulai, in.JamKeluar, id); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(`INSERT INTO absensi_sessions (id, senin, selasa, rabu, kamis, jumat, sabtu,
				jam_masuk, jam_masuk_toleransi, jam_keluar_mulai_absen, jam_keluar) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				newID, boolInt(in.Days[0]), boolInt(in.Days[1]), boolInt(in.Days[2]), boolInt(in.Days[3]), boolInt(in.Days[4]), boolInt(in.Days[5]),
				in.JamMasuk, in.JamMasukToleransiDet, mulai, in.JamKeluar); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM absensi_session_kelas WHERE session_id = ?`, newID); err != nil {
			return err
		}
		for _, kid := range in.Kelas {
			if _, err := tx.Exec(`INSERT OR IGNORE INTO absensi_session_kelas (session_id, kelas_id) VALUES (?, ?)`, newID, kid); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return s.redirectMsg(c, back, "", "Gagal menyimpan jadwal: "+err.Error())
	}
	return s.redirectMsg(c, "/admin/main/absensisession/", "Jadwal disimpan", "")
}

func (s *Server) jadwalDelete(c *fiber.Ctx) error {
	id := c.Params("id")
	if err := s.Store.Write(func(tx *sql.Tx) error {
		_, err := tx.Exec(`DELETE FROM absensi_sessions WHERE id = ?`, id)
		return err
	}); err != nil {
		return s.redirectMsg(c, "/admin/main/absensisession/", "", "Gagal menghapus jadwal")
	}
	return s.redirectMsg(c, "/admin/main/absensisession/", "Jadwal dihapus", "")
}
