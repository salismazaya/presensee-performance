package api

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"github.com/salismazaya/presensee-performance/internal/config"
	"github.com/salismazaya/presensee-performance/internal/db"
	"github.com/salismazaya/presensee-performance/internal/filestore"
)

type Server struct {
	Store *db.Store
	Cfg   *config.Config
	Files *filestore.Store
	pdfMu chan struct{}
}

func NewServer(store *db.Store, cfg *config.Config, files *filestore.Store) *Server {
	return &Server{
		Store: store,
		Cfg:   cfg,
		Files: files,
		pdfMu: make(chan struct{}, 1),
	}
}

func (s *Server) App() *fiber.App {
	app := fiber.New(fiber.Config{
		ErrorHandler: func(c *fiber.Ctx, err error) error {
			code := fiber.StatusInternalServerError
			msg := "Internal Server Error"
			var fe *fiber.Error
			if errors.As(err, &fe) {
				code = fe.Code
				msg = fe.Message
			}
			return c.Status(code).JSON(fiber.Map{"detail": msg})
		},
	})
	app.Use(recover.New())

	api := app.Group("/api")
	api.Get("/ping", s.ping)
	api.Get("/version", s.version)
	api.Post("/login", s.login)

	auth := app.Group("/api", s.bearer)
	auth.Post("/change-password", s.changePassword)
	auth.Get("/me", s.me)
	auth.Get("/bulan", s.getBulan)
	auth.Get("/siswas", s.getSiswas)
	auth.Get("/jadwal", s.getJadwal)
	auth.Get("/absensi", s.getAbsensi)
	auth.Get("/absensi/progress", s.getAbsensiProgress)
	auth.Get("/data", s.getData)
	auth.Get("/db_version", s.dbVersion)
	auth.Post("/upload", s.upload)
	auth.Post("/compressed-upload", s.compressedUpload)
	auth.Post("/piket/upload", s.piketUpload)
	auth.Get("/get-rekap", s.getRekap)

	app.Get("/files/:file_id", s.getFile)

	return app
}

func (s *Server) ping(c *fiber.Ctx) error {
	return c.SendString("PONG")
}

func (s *Server) version(c *fiber.Ctx) error {
	return c.SendString(s.Cfg.Version())
}

func (s *Server) bearer(c *fiber.Ctx) error {
	header := c.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return fail(c, fiber.StatusUnauthorized, "Unauthorized")
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if token == "" {
		return fail(c, fiber.StatusUnauthorized, "Unauthorized")
	}
	var u User
	err := s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(context.Background(), `
			SELECT id, username, password, full_name, type, is_staff, is_superuser, is_active, token, photo
			FROM users WHERE token = ?`, token).
			Scan(&u.ID, &u.Username, &u.Password, &u.FullName, &u.Type, &u.IsStaff, &u.IsSuperuser, &u.IsActive, &u.Token, &u.Photo)
	})
	if err != nil {
		return fail(c, fiber.StatusUnauthorized, "Unauthorized")
	}
	if !u.IsActive {
		return fail(c, fiber.StatusUnauthorized, "Unauthorized")
	}
	c.Locals("user", &u)
	return c.Next()
}

func scanUser(row interface{ Scan(...any) error }) (*User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Username, &u.Password, &u.FullName, &u.Type, &u.IsStaff, &u.IsSuperuser, &u.IsActive, &u.Token, &u.Photo)
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nullString(s sql.NullString) any {
	if s.Valid {
		return s.String
	}
	return nil
}

var errNoRows = sql.ErrNoRows
