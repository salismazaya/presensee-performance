package api

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/auth"
	"github.com/salismazaya/presensee-performance/internal/db"
)

type loginInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) login(c *fiber.Ctx) error {
	var in loginInput
	if err := c.BodyParser(&in); err != nil {
		return fail(c, fiber.StatusBadRequest, "data tidak valid")
	}
	username := strings.ToLower(strings.TrimSpace(in.Username))

	var u *User
	err := s.Store.Read(func(q db.DBTX) error {
		row := q.QueryRowContext(context.Background(), `
			SELECT id, username, password, full_name, type, is_staff, is_superuser, is_active, token, photo
			FROM users WHERE lower(trim(username)) = ?`, username)
		var err error
		u, err = scanUser(row)
		return err
	})
	if err != nil || u == nil || !u.IsActive || !auth.VerifyPassword(u.Password, in.Password) {
		return fail(c, fiber.StatusForbidden, "Username/password salah")
	}

	token, err := auth.NewToken(20)
	if err != nil {
		return err
	}
	if err := s.updateLogin(u.ID, token); err != nil {
		return err
	}
	return ok(c, fiber.Map{
		"token":    token,
		"username": u.Username,
		"type":     nullString(u.Type),
	})
}

func (s *Server) updateLogin(id int64, token string) error {
	return s.Store.Write(func(tx *sql.Tx) error {
		_, err := tx.ExecContext(context.Background(),
			`UPDATE users SET token = ?, last_login = ? WHERE id = ?`, token, time.Now().Unix(), id)
		return err
	})
}

type changePasswordInput struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

func (s *Server) changePassword(c *fiber.Ctx) error {
	var in changePasswordInput
	if err := c.BodyParser(&in); err != nil {
		return fail(c, fiber.StatusBadRequest, "data tidak valid")
	}
	u := currentUser(c)
	if !auth.VerifyPassword(u.Password, in.OldPassword) {
		return fail(c, fiber.StatusForbidden, "Password salah!")
	}
	newHash, err := auth.HashPassword(in.NewPassword)
	if err != nil {
		return err
	}
	if err := s.Store.Write(func(tx *sql.Tx) error {
		_, err := tx.ExecContext(context.Background(), `UPDATE users SET password = ? WHERE id = ?`, newHash, u.ID)
		return err
	}); err != nil {
		return err
	}
	return ok(c, fiber.Map{"success": true})
}
