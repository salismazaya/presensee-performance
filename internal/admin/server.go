package admin

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"html/template"
	"net/url"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/auth"
	"github.com/salismazaya/presensee-performance/internal/config"
	"github.com/salismazaya/presensee-performance/internal/db"
)

//go:embed templates/*.html static/*
var fs embed.FS

const sessionCookie = "presensee_admin"
const csrfCookie = "presensee_csrf"

type AdminUser struct {
	ID          int64
	Username    string
	FullName    string
	IsSuperuser bool
	IsStaff     bool
}

func (u *AdminUser) DisplayName() string {
	if u.FullName != "" {
		return u.FullName
	}
	return u.Username
}

type Server struct {
	Store *db.Store
	Cfg   *config.Config
}

func Register(app *fiber.App, store *db.Store, cfg *config.Config) {
	s := &Server{Store: store, Cfg: cfg}

	app.Get("/setup", s.setupGet)
	app.Post("/setup", s.setupPost)

	app.Get("/admin/login/", s.loginGet)
	app.Post("/admin/login/", s.loginPost)
	app.Get("/admin/static/*", s.static)

	g := app.Group("/admin", s.requireAuth, s.csrf)
	g.Get("/", s.dashboard)
	g.Post("/logout/", s.logout)
	s.registerUsers(g)
	s.registerKelas(g)
	s.registerSiswa(g)
	s.registerAbsensi(g)
	s.registerKunci(g)
	s.registerJadwal(g)
	s.registerData(g)
	s.registerExtras(g)
}

func (s *Server) static(c *fiber.Ctx) error {
	name := c.Params("*")
	b, err := fs.ReadFile("static/" + name)
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Not Found")
	}
	if strings.HasSuffix(name, ".css") {
		c.Set("Content-Type", "text/css; charset=utf-8")
	} else if strings.HasSuffix(name, ".js") {
		c.Set("Content-Type", "application/javascript")
	}
	return c.Send(b)
}

func (s *Server) ensureCSRF(c *fiber.Ctx) string {
	if v := c.Cookies(csrfCookie); v != "" {
		return v
	}
	v, err := auth.NewToken(40)
	if err != nil {
		v = "csrf"
	}
	c.Cookie(&fiber.Cookie{Name: csrfCookie, Value: v, Path: "/", SameSite: "Lax", HTTPOnly: true})
	return v
}

func (s *Server) requireAuth(c *fiber.Ctx) error {
	if c.Path() == "/admin/login/" {
		return c.Next()
	}
	token := c.Cookies(sessionCookie)
	if token == "" {
		return c.Redirect("/admin/login/?next="+url.QueryEscape(c.OriginalURL()), fiber.StatusFound)
	}
	var u AdminUser
	err := s.Store.Read(func(q db.DBTX) error {
		row := q.QueryRowContext(context.Background(), `
			SELECT u.id, u.username, COALESCE(u.full_name, ''), u.is_superuser, u.is_staff
			FROM admin_sessions ses JOIN users u ON u.id = ses.user_id
			WHERE ses.token = ? AND ses.expires_at > ?`, token, time.Now().Unix())
		return row.Scan(&u.ID, &u.Username, &u.FullName, &u.IsSuperuser, &u.IsStaff)
	})
	if err != nil || !u.IsStaff {
		if err == nil || err == sql.ErrNoRows {
			c.ClearCookie(sessionCookie)
			return c.Redirect("/admin/login/?next="+url.QueryEscape(c.OriginalURL()), fiber.StatusFound)
		}
		return err
	}
	c.Locals("admin_user", &u)
	s.ensureCSRF(c)
	return c.Next()
}

func (s *Server) csrf(c *fiber.Ctx) error {
	if c.Method() == "POST" {
		token := c.Get("X-CSRF-Token")
		if token == "" {
			token = c.FormValue("_csrf")
		}
		cookie := c.Cookies(csrfCookie)
		if token == "" || cookie == "" || token != cookie {
			return c.Status(fiber.StatusForbidden).SendString("CSRF token tidak valid")
		}
	}
	return c.Next()
}

func currentAdmin(c *fiber.Ctx) *AdminUser {
	u, _ := c.Locals("admin_user").(*AdminUser)
	return u
}

func (s *Server) render(c *fiber.Ctx, page, title, active string, data fiber.Map) error {
	if data == nil {
		data = fiber.Map{}
	}
	if _, ok := data["CSRF"]; !ok {
		data["CSRF"] = s.ensureCSRF(c)
	}
	pageTmpl, err := template.New(page).ParseFS(fs, "templates/"+page+".html")
	if err != nil {
		return err
	}
	var body bytes.Buffer
	if page == "login" {
		if err := pageTmpl.ExecuteTemplate(&body, "login.html", data); err != nil {
			return err
		}
		c.Type("html")
		return c.Send(body.Bytes())
	}
	if err := pageTmpl.ExecuteTemplate(&body, page+".html", data); err != nil {
		return err
	}
	baseTmpl, err := template.New("base").ParseFS(fs, "templates/base.html")
	if err != nil {
		return err
	}
	baseData := fiber.Map{
		"Title":  title,
		"Active": active,
		"CSRF":   data["CSRF"],
		"User":   currentAdmin(c),
		"Body":   template.HTML(body.String()),
		"Flash":  c.Query("msg"),
		"Err":    c.Query("err"),
	}
	var out bytes.Buffer
	if err := baseTmpl.ExecuteTemplate(&out, "base.html", baseData); err != nil {
		return err
	}
	c.Type("html")
	return c.Send(out.Bytes())
}

func (s *Server) redirectMsg(c *fiber.Ctx, path, msg, errMsg string) error {
	q := url.Values{}
	if msg != "" {
		q.Set("msg", msg)
	}
	if errMsg != "" {
		q.Set("err", errMsg)
	}
	if len(q) > 0 {
		path += "?" + q.Encode()
	}
	return c.Redirect(path, fiber.StatusFound)
}

func (s *Server) loginGet(c *fiber.Ctx) error {
	s.ensureCSRF(c)
	return s.render(c, "login", "Masuk Admin", "", fiber.Map{"Next": c.Query("next")})
}

func (s *Server) loginPost(c *fiber.Ctx) error {
	username := strings.ToLower(strings.TrimSpace(c.FormValue("username")))
	password := c.FormValue("password")
	next := c.FormValue("next")

	var id int64
	var hash string
	var isStaff, isActive bool
	err := s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(context.Background(), `
			SELECT id, password, is_staff, is_active FROM users WHERE lower(trim(username)) = ?`, username).
			Scan(&id, &hash, &isStaff, &isActive)
	})
	if err != nil || !isStaff || !isActive || !auth.VerifyPassword(hash, password) {
		return s.render(c, "login", "Masuk Admin", "", fiber.Map{"Next": next, "Err": "Username/password salah"})
	}

	token, err := auth.NewToken(64)
	if err != nil {
		return err
	}
	now := time.Now()
	if err := s.Store.Write(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO admin_sessions (token, user_id, expires_at, created_at) VALUES (?, ?, ?, ?)`,
			token, id, now.Add(7*24*time.Hour).Unix(), now.Unix()); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE users SET last_login = ? WHERE id = ?`, now.Unix(), id)
		return err
	}); err != nil {
		return err
	}
	c.Cookie(&fiber.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HTTPOnly: true,
		SameSite: "Lax",
		Expires:  now.Add(7 * 24 * time.Hour),
		Secure:   strings.HasPrefix(s.Cfg.BaseURL, "https://"),
	})
	if next != "" && strings.HasPrefix(next, "/") && !strings.HasPrefix(next, "//") {
		return c.Redirect(next, fiber.StatusFound)
	}
	return c.Redirect("/admin/", fiber.StatusFound)
}

func (s *Server) logout(c *fiber.Ctx) error {
	token := c.Cookies(sessionCookie)
	if token != "" {
		_ = s.Store.Write(func(tx *sql.Tx) error {
			_, err := tx.Exec(`DELETE FROM admin_sessions WHERE token = ?`, token)
			return err
		})
	}
	c.ClearCookie(sessionCookie)
	return c.Redirect("/admin/login/", fiber.StatusFound)
}

func (s *Server) dashboard(c *fiber.Ctx) error {
	counts := map[string]int{}
	tables := []string{"users", "kelas", "siswa", "absensi", "kunci_absensi", "absensi_sessions"}
	_ = s.Store.Read(func(q db.DBTX) error {
		for _, tb := range tables {
			var n int
			if err := q.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM `+tb).Scan(&n); err == nil {
				counts[tb] = n
			}
		}
		return nil
	})
	return s.render(c, "dashboard", "Dashboard", "dashboard", fiber.Map{"Counts": counts})
}

func (s *Server) setupGet(c *fiber.Ctx) error {
	var n int
	_ = s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM users`).Scan(&n)
	})
	if n > 0 {
		return c.Status(fiber.StatusForbidden).SendString("Setup sudah dilakukan")
	}
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return c.Status(fiber.StatusOK).SendString(setupHTML(""))
}

func (s *Server) setupPost(c *fiber.Ctx) error {
	username := strings.TrimSpace(c.FormValue("username"))
	password := c.FormValue("password")
	confirm := c.FormValue("confirm_password")

	if password != confirm {
		return setupResponse(c, fiber.StatusOK, "Password tidak cocok.")
	}
	if len(password) < 6 {
		return setupResponse(c, fiber.StatusOK, "Password minimal 6 karakter.")
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return err
	}
	var created bool
	err = s.Store.Write(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(context.Background(), `SELECT COUNT(*) FROM users`).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
		if _, err := tx.Exec(`INSERT INTO users (username, password, date_joined, is_active, is_staff, is_superuser)
			VALUES (?, ?, ?, 1, 1, 1)`, username, hash, time.Now().Unix()); err != nil {
			return err
		}
		created = true
		return nil
	})
	if err != nil {
		return err
	}
	if !created {
		return c.Status(fiber.StatusForbidden).SendString("Setup sudah dilakukan")
	}
	return c.Redirect("/admin/login/", fiber.StatusFound)
}

func setupResponse(c *fiber.Ctx, status int, errMsg string) error {
	c.Set(fiber.HeaderContentType, fiber.MIMETextHTMLCharsetUTF8)
	return c.Status(status).SendString(setupHTML(errMsg))
}

func setupHTML(errMsg string) string {
	msg := ""
	if errMsg != "" {
		msg = `<p style="color:#b91c1c">` + template.HTMLEscapeString(errMsg) + `</p>`
	}
	return `<!doctype html><html lang="id"><head><meta charset="utf-8"><title>Setup Presensee</title>
<style>body{font-family:system-ui,sans-serif;background:#f1f5f9;display:flex;align-items:center;justify-content:center;min-height:100vh;margin:0}
.card{background:#fff;padding:2rem;border-radius:12px;box-shadow:0 4px 20px rgba(0,0,0,.08);width:100%;max-width:380px}
h2{margin-top:0}label{display:block;font-size:.85rem;margin:.75rem 0 .25rem;color:#475569}
input{width:100%;padding:.55rem;border:1px solid #cbd5e1;border-radius:8px;box-sizing:border-box}
button{margin-top:1rem;width:100%;padding:.65rem;border:0;border-radius:8px;background:#0f172a;color:#fff;font-weight:600;cursor:pointer}</style>
</head><body><div class="card"><h2>Setup Presensee</h2>` + msg + `
<form method="post" action="/setup">
<label>Username</label><input name="username" required>
<label>Password</label><input type="password" name="password" required>
<label>Konfirmasi Password</label><input type="password" name="confirm_password" required>
<button type="submit">Buat Admin</button></form></div></body></html>`
}
