package api

import (
	"database/sql"

	"github.com/gofiber/fiber/v2"
)

type User struct {
	ID          int64
	Username    string
	Password    string
	FullName    sql.NullString
	Type        sql.NullString
	IsStaff     bool
	IsSuperuser bool
	IsActive    bool
	Token       sql.NullString
	Photo       sql.NullString
}

func (u *User) DisplayName() string {
	if u.FullName.Valid && u.FullName.String != "" {
		return u.FullName.String
	}
	return u.Username
}

func (u *User) TypeStr() string {
	if u.Type.Valid {
		return u.Type.String
	}
	return ""
}

func currentUser(c *fiber.Ctx) *User {
	u, _ := c.Locals("user").(*User)
	return u
}

func ok(c *fiber.Ctx, data any) error {
	return c.JSON(fiber.Map{"data": data})
}

func fail(c *fiber.Ctx, status int, detail string) error {
	return c.Status(status).JSON(fiber.Map{"detail": detail})
}
