package api

import (
	"errors"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/filestore"
)

func (s *Server) getFile(c *fiber.Ctx) error {
	meta, content, err := s.Files.Get(c.Params("file_id"))
	if errors.Is(err, filestore.ErrNotFound) {
		return c.Status(fiber.StatusNotFound).SendString("File tidak ditemukan atau sudah kadaluarsa")
	}
	if err != nil {
		return err
	}
	c.Set("Content-Type", meta.Mimetype)
	c.Set("Content-Disposition", "filename="+meta.Filename)
	return c.Send(content)
}
