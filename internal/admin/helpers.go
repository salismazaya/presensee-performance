package admin

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"github.com/salismazaya/presensee-performance/internal/db"
)

type Option struct {
	Value     string
	Label     string
	Selected  bool
	Checked   bool
	FieldName string
}

type Field struct {
	Name      string
	Label     string
	Kind      string
	Value     string
	Help      string
	FieldName string
	Required  bool
	Options   []Option
	Values    []string
}

type Row struct {
	ID        string
	Cells     []template.HTML
	EditURL   string
	DeleteURL string
}

func esc(s string) template.HTML {
	return template.HTML(template.HTMLEscapeString(s))
}

func linkHTML(href, label string) template.HTML {
	return template.HTML(fmt.Sprintf(`<a href="%s">%s</a>`,
		template.HTMLEscapeString(href), template.HTMLEscapeString(label)))
}

func formMulti(c *fiber.Ctx, name string) []string {
	var out []string
	c.Context().PostArgs().VisitAll(func(k, v []byte) {
		if string(k) == name {
			out = append(out, string(v))
		}
	})
	return out
}

func parseIDParam(c *fiber.Ctx) (int64, error) {
	return strconv.ParseInt(c.Params("id"), 10, 64)
}

func parseFormInt64(s string) int64 {
	n, _ := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
	return n
}

func checkboxOn(c *fiber.Ctx, name string) bool {
	v := c.FormValue(name)
	return v == "1" || v == "on" || v == "true"
}

var allowedTypes = map[string]bool{
	"": true, "wali_kelas": true, "kesiswaan": true, "sekretaris": true, "guru_piket": true,
}

func saveUpload(c *fiber.Ctx, cfgDir, field, oldRel string) (string, error) {
	fh, err := c.FormFile(field)
	if err != nil || fh == nil || fh.Filename == "" {
		return oldRel, nil
	}
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	if ext == "" {
		ext = ".bin"
	}
	rel := "uploads/" + uuid.NewString() + ext
	full := filepath.Join(cfgDir, rel)
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		return "", err
	}
	src, err := fh.Open()
	if err != nil {
		return "", err
	}
	defer src.Close()
	dst, err := os.Create(full)
	if err != nil {
		return "", err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		os.Remove(full)
		return "", err
	}
	if err := dst.Close(); err != nil {
		return "", err
	}
	if oldRel != "" && oldRel != rel {
		_ = os.Remove(filepath.Join(cfgDir, oldRel))
	}
	return rel, nil
}

func removeUpload(cfgDir, rel string) {
	if rel == "" {
		return
	}
	_ = os.Remove(filepath.Join(cfgDir, rel))
}

var errDuplicate = errors.New("duplicate")

func isUniqueErr(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "constraint failed")
}

func (s *Server) countRows(table string) int {
	var n int
	_ = s.Store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(cronCtx(), "SELECT COUNT(*) FROM "+table).Scan(&n)
	})
	return n
}
