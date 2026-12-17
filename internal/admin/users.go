package admin

import (
	"context"
	"database/sql"
	"html/template"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/auth"
	"github.com/salismazaya/presensee-performance/internal/db"
)

func cronCtx() context.Context { return context.Background() }

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9]{5,15}$`)

func (s *Server) registerUsers(g fiber.Router) {
	g.Get("/main/user/", s.usersList)
	g.Get("/main/user/add/", s.userForm)
	g.Post("/main/user/add/", s.userSave)
	g.Get("/main/user/:id/change/", s.userForm)
	g.Post("/main/user/:id/change/", s.userSave)
	g.Post("/main/user/:id/delete/", s.userDelete)
}

func (s *Server) usersList(c *fiber.Ctx) error {
	q := strings.TrimSpace(c.Query("q"))
	typ := c.Query("type")
	query := `SELECT id, COALESCE(NULLIF(full_name, ''), username), username, COALESCE(type, ''), is_staff, is_superuser FROM users WHERE 1=1`
	args := []any{}
	if q != "" {
		query += ` AND (username LIKE ? OR full_name LIKE ?)`
		args = append(args, "%"+q+"%", "%"+q+"%")
	}
	if typ != "" {
		query += ` AND type = ?`
		args = append(args, typ)
	}
	query += ` ORDER BY id LIMIT 50`

	var rows []Row
	err := s.Store.Read(func(dbc db.DBTX) error {
		rs, err := dbc.QueryContext(cronCtx(), query, args...)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var id int64
			var name, username, utype string
			var staff, super bool
			if err := rs.Scan(&id, &name, &username, &utype, &staff, &super); err != nil {
				return err
			}
			rows = append(rows, Row{
				ID: strconv.FormatInt(id, 10),
				Cells: []template.HTML{
					esc(strconv.FormatInt(id, 10)),
					esc(name),
					esc(username),
					esc(utype),
					esc(boolText(staff)),
					esc(boolText(super)),
				},
				EditURL:   "/admin/main/user/" + strconv.FormatInt(id, 10) + "/change/",
				DeleteURL: "/admin/main/user/" + strconv.FormatInt(id, 10) + "/delete/",
			})
		}
		return rs.Err()
	})
	if err != nil {
		return err
	}
	typeOpts := []Option{{Value: "", Label: "Semua"}}
	for _, t := range []string{"wali_kelas", "kesiswaan", "sekretaris", "guru_piket"} {
		typeOpts = append(typeOpts, Option{Value: t, Label: t, Selected: typ == t})
	}
	return s.render(c, "list", "Pengguna", "user", fiber.Map{
		"Columns":       []string{"ID", "Nama", "Username", "Tipe", "Staff", "Superuser"},
		"Rows":          rows,
		"SearchURL":     "/admin/main/user/",
		"FilterName":    "type",
		"FilterOptions": typeOpts,
		"Q":             q,
		"CanAdd":        true,
		"AddURL":        "/admin/main/user/add/",
		"HasEdit":       true,
	})
}

func boolText(b bool) string {
	if b {
		return "Ya"
	}
	return "Tidak"
}

type userInput struct {
	Username    string
	FullName    string
	Type        string
	Kelas       int64
	IsStaff     bool
	IsSuperuser bool
	Password    string
}

func (s *Server) userForm(c *fiber.Ctx) error {
	id, _ := parseIDParam(c)
	var in userInput
	photo := ""
	exists := false
	if id > 0 {
		err := s.Store.Read(func(q db.DBTX) error {
			var typ, fn sql.NullString
			err := q.QueryRowContext(cronCtx(), `SELECT username, COALESCE(full_name, ''), type, is_staff, is_superuser, COALESCE(photo, '') FROM users WHERE id = ?`, id).
				Scan(&in.Username, &fn, &typ, &in.IsStaff, &in.IsSuperuser, &photo)
			if err != nil {
				return err
			}
			in.FullName = fn.String
			in.Type = typ.String
			exists = true
			var kid sql.NullInt64
			_ = q.QueryRowContext(cronCtx(), `SELECT k.id FROM kelas k WHERE k.wali_kelas_id = ? UNION SELECT kelas_id FROM kelas_sekretaris WHERE user_id = ? LIMIT 1`, id, id).Scan(&kid)
			if kid.Valid {
				in.Kelas = kid.Int64
			}
			return nil
		})
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if err != nil {
			return c.Status(fiber.StatusNotFound).SendString("Pengguna tidak ditemukan")
		}
		_ = exists
	}
	return s.renderUserForm(c, id, in, c.Query("err"))
}

func (s *Server) renderUserForm(c *fiber.Ctx, id int64, in userInput, errMsg string) error {
	kelasOpts := []Option{{Value: "", Label: "— tidak ada —"}}
	_ = s.Store.Read(func(q db.DBTX) error {
		rs, err := q.QueryContext(cronCtx(), `SELECT id, name FROM kelas WHERE active = 1 ORDER BY name`)
		if err != nil {
			return err
		}
		defer rs.Close()
		for rs.Next() {
			var kid int64
			var name string
			if err := rs.Scan(&kid, &name); err != nil {
				return err
			}
			kelasOpts = append(kelasOpts, Option{Value: strconv.FormatInt(kid, 10), Label: name, Selected: kid == in.Kelas})
		}
		return nil
	})
	typeOpts := []Option{{Value: "", Label: "— pilih —"}}
	for _, t := range []string{"wali_kelas", "kesiswaan", "sekretaris", "guru_piket"} {
		typeOpts = append(typeOpts, Option{Value: t, Label: t, Selected: t == in.Type})
	}
	fields := []Field{
		{Name: "username", Label: "Username", Kind: "text", Value: in.Username, Required: true, Help: "5-15 karakter, hanya huruf dan angka"},
		{Name: "full_name", Label: "Nama Lengkap", Kind: "text", Value: in.FullName},
		{Name: "password", Label: "Password", Kind: "password", Help: "Kosongkan saat edit jika tidak ingin mengganti"},
		{Name: "type", Label: "Tipe", Kind: "select", Options: typeOpts},
		{Name: "kelas", Label: "Kelas", Kind: "select", Options: kelasOpts, Help: "Dipakai untuk wali kelas / sekretaris"},
		{Name: "is_staff", Label: "Akses admin panel", Kind: "checkbox", Value: boolCheck(in.IsStaff)},
		{Name: "is_superuser", Label: "Superuser", Kind: "checkbox", Value: boolCheck(in.IsSuperuser)},
		{Name: "photo", Label: "Foto", Kind: "file"},
	}
	title := "Tambah Pengguna"
	if id > 0 {
		title = "Ubah Pengguna"
	}
	return s.render(c, "form", title, "user", fiber.Map{
		"Fields":    fields,
		"Err":       errMsg,
		"CSRF":      s.ensureCSRF(c),
		"CancelURL": "/admin/main/user/",
	})
}

func boolCheck(b bool) string {
	if b {
		return "1"
	}
	return ""
}

func (s *Server) userSave(c *fiber.Ctx) error {
	id, _ := parseIDParam(c)
	back := "/admin/main/user/add/"
	if id > 0 {
		back = "/admin/main/user/" + strconv.FormatInt(id, 10) + "/change/"
	}
	in := userInput{
		Username:    strings.TrimSpace(c.FormValue("username")),
		FullName:    strings.TrimSpace(c.FormValue("full_name")),
		Type:        c.FormValue("type"),
		Kelas:       parseFormInt64(c.FormValue("kelas")),
		IsStaff:     checkboxOn(c, "is_staff"),
		IsSuperuser: checkboxOn(c, "is_superuser"),
		Password:    c.FormValue("password"),
	}
	if !usernameRe.MatchString(in.Username) {
		return s.redirectMsg(c, back, "", "Username harus 5-15 karakter alfanumerik")
	}
	if !allowedTypes[in.Type] {
		return s.redirectMsg(c, back, "", "Tipe tidak valid")
	}
	if in.Type != "wali_kelas" && in.Type != "sekretaris" {
		in.Kelas = 0
	}

	var oldPhoto string
	var existingHash string
	if id > 0 {
		err := s.Store.Read(func(q db.DBTX) error {
			return q.QueryRowContext(cronCtx(), `SELECT password, COALESCE(photo, '') FROM users WHERE id = ?`, id).Scan(&existingHash, &oldPhoto)
		})
		if err != nil {
			return c.Status(fiber.StatusNotFound).SendString("Pengguna tidak ditemukan")
		}
	}
	hash := existingHash
	if id == 0 || in.Password != "" {
		if in.Password == "" {
			return s.redirectMsg(c, back, "", "Password wajib diisi")
		}
		h, err := auth.HashPassword(in.Password)
		if err != nil {
			return err
		}
		hash = h
	}

	if in.Kelas > 0 {
		var exists int
		if err := s.Store.Read(func(q db.DBTX) error {
			return q.QueryRowContext(cronCtx(), `SELECT COUNT(*) FROM kelas WHERE id = ?`, in.Kelas).Scan(&exists)
		}); err != nil {
			return err
		}
		if exists == 0 {
			in.Kelas = 0
		}
	}

	photo, err := saveUpload(c, s.Cfg.MediaDir, "photo", oldPhoto)
	if err != nil {
		return err
	}

	var userID int64
	err = s.Store.Write(func(tx *sql.Tx) error {
		if id > 0 {
			if _, err := tx.Exec(`UPDATE users SET username=?, full_name=?, type=?, is_staff=?, is_superuser=?, password=?, photo=? WHERE id=?`,
				in.Username, in.FullName, nullIfEmpty(in.Type), boolInt(in.IsStaff), boolInt(in.IsSuperuser), hash, nullIfEmpty(photo), id); err != nil {
				return err
			}
			userID = id
		} else {
			res, err := tx.Exec(`INSERT INTO users (username, password, full_name, type, is_staff, is_superuser, is_active, date_joined, photo)
				VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
				in.Username, hash, in.FullName, nullIfEmpty(in.Type), boolInt(in.IsStaff), boolInt(in.IsSuperuser), time.Now().Unix(), nullIfEmpty(photo))
			if err != nil {
				return err
			}
			userID, _ = res.LastInsertId()
		}
		return syncUserRoleTx(tx, userID, in.Type, in.Kelas)
	})
	if err != nil {
		if isUniqueErr(err) {
			return s.redirectMsg(c, back, "", "Username sudah dipakai")
		}
		return err
	}
	return s.redirectMsg(c, "/admin/main/user/", "Pengguna disimpan", "")
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func syncUserRoleTx(tx *sql.Tx, userID int64, userType string, kelasID int64) error {
	if _, err := tx.Exec(`UPDATE kelas SET wali_kelas_id = NULL WHERE wali_kelas_id = ?`, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM kelas_sekretaris WHERE user_id = ?`, userID); err != nil {
		return err
	}
	if kelasID <= 0 {
		return nil
	}
	switch userType {
	case "wali_kelas":
		_, err := tx.Exec(`UPDATE kelas SET wali_kelas_id = ? WHERE id = ?`, userID, kelasID)
		return err
	case "sekretaris":
		_, err := tx.Exec(`INSERT OR IGNORE INTO kelas_sekretaris (kelas_id, user_id) VALUES (?, ?)`, kelasID, userID)
		return err
	}
	return nil
}

func (s *Server) userDelete(c *fiber.Ctx) error {
	id, err := parseIDParam(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).SendString("ID tidak valid")
	}
	var photo string
	_ = s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(cronCtx(), `SELECT COALESCE(photo, '') FROM users WHERE id = ?`, id).Scan(&photo)
	})
	err = s.Store.Write(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE kelas SET wali_kelas_id = NULL WHERE wali_kelas_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM kelas_sekretaris WHERE user_id = ?`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM admin_sessions WHERE user_id = ?`, id); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM users WHERE id = ?`, id)
		return err
	})
	if err != nil {
		return s.redirectMsg(c, "/admin/main/user/", "", "Gagal menghapus pengguna")
	}
	removeUpload(s.Cfg.MediaDir, photo)
	return s.redirectMsg(c, "/admin/main/user/", "Pengguna dihapus", "")
}
