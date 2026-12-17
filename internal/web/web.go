package web

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"mime"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/config"
	"github.com/salismazaya/presensee-performance/internal/db"
	"github.com/salismazaya/presensee-performance/internal/filestore"
)

//go:embed assets/logo.png
var assetsFS embed.FS

type Handler struct {
	store *db.Store
	cfg   *config.Config
}

func New(store *db.Store, cfg *config.Config) *Handler {
	return &Handler{store: store, cfg: cfg}
}

func Register(app *fiber.App, store *db.Store, cfg *config.Config) {
	h := New(store, cfg)
	app.Get("/", h.indexView)
	app.Get("/index.html", func(c *fiber.Ctx) error { return c.Redirect("/", fiber.StatusFound) })
	app.Get("/manifest.webmanifest", h.manifest)
	app.Get("/logo.png", h.logo)
	app.Get("/img/logo.png", h.logo)
	app.Get("/assets/*", h.serveAsset)
	app.Get("/public/*", h.servePublic)
	if cfg.ServeMedia {
		app.Get("/media/*", h.serveMedia)
	}
	app.Get("/*", h.spa)
}

func (h *Handler) readDist(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(h.cfg.FrontendDist, name))
}

func (h *Handler) apiBase(c *fiber.Ctx) string {
	if h.cfg.BaseURL != "" {
		return h.cfg.BaseURL + "/api"
	}
	return c.Protocol() + "://" + c.Get("Host") + "/api"
}

func (h *Handler) renderHTML(c *fiber.Ctx, name string) error {
	raw, err := h.readDist(name)
	if err != nil {
		return c.Status(fiber.StatusServiceUnavailable).
			SendString("frontend/dist belum dibuild: jalankan cd frontend && bun run build")
	}
	out := bytes.ReplaceAll(raw, []byte("{{ BASE_API_URL }}"), []byte(h.apiBase(c)))
	c.Set("Content-Type", "text/html; charset=utf-8")
	c.Set("Cache-Control", "no-store")
	return c.Send(out)
}

func (h *Handler) templateForRequest(c *fiber.Ctx) string {
	if c.Cookies("user_type") == "guru_piket" {
		return "piket.html"
	}
	return "index.html"
}

func (h *Handler) indexView(c *fiber.Ctx) error {
	if c.Cookies("user_type") == "" {
		return c.Redirect("/login", fiber.StatusFound)
	}
	return h.renderHTML(c, h.templateForRequest(c))
}

func (h *Handler) spa(c *fiber.Ctx) error {
	p := c.Path()
	for _, prefix := range []string{"/api/", "/files/", "/admin/", "/setup", "/media/"} {
		if strings.HasPrefix(p, prefix) {
			return c.Status(fiber.StatusNotFound).SendString("Not Found")
		}
	}
	clean := strings.TrimPrefix(path.Clean("/"+p), "/")
	if clean != "" && strings.Contains(filepath.Base(clean), ".") {
		if !h.serveDistFile(c, clean) {
			return c.Status(fiber.StatusNotFound).SendString("Not Found")
		}
		return nil
	}
	return h.renderHTML(c, h.templateForRequest(c))
}

func (h *Handler) serveDistFile(c *fiber.Ctx, rel string) bool {
	full, ok := safeJoin(h.cfg.FrontendDist, rel)
	if !ok {
		return false
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return false
	}
	ct := mime.TypeByExtension(filepath.Ext(full))
	if ct == "" {
		ct = "application/octet-stream"
	}
	if strings.HasSuffix(full, ".wasm") {
		ct = "application/wasm"
	}
	c.Set("Content-Type", ct)
	_ = c.Send(b)
	return true
}

func (h *Handler) serveAsset(c *fiber.Ctx) error {
	rel := strings.TrimPrefix(c.Params("*"), "/")
	if rel == "" {
		return c.Status(fiber.StatusNotFound).SendString("Not Found")
	}
	if !h.serveDistFile(c, path.Join("assets", rel)) {
		return c.Status(fiber.StatusNotFound).SendString("Not Found")
	}
	return nil
}

func (h *Handler) servePublic(c *fiber.Ctx) error {
	rel := strings.TrimPrefix(c.Params("*"), "/")
	if rel == "" {
		return c.Status(fiber.StatusNotFound).SendString("Not Found")
	}
	if !h.serveDistFile(c, rel) {
		return c.Status(fiber.StatusNotFound).SendString("Not Found")
	}
	return nil
}

func (h *Handler) manifest(c *fiber.Ctx) error {
	raw, err := h.readDist("manifest.webmanifest")
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Not Found")
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return c.Status(fiber.StatusInternalServerError).SendString("manifest tidak valid")
	}
	var nama, deskripsi string
	_ = h.store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(context.Background(),
			`SELECT nama_aplikasi, COALESCE(deskripsi_sekolah, '') FROM data ORDER BY id DESC LIMIT 1`).Scan(&nama, &deskripsi)
	})
	if nama != "" {
		m["name"] = nama
		m["short_name"] = nama
	}
	if deskripsi != "" {
		m["description"] = deskripsi
	}
	c.Set("Content-Type", "application/json")
	return c.JSON(m)
}

func (h *Handler) logo(c *fiber.Ctx) error {
	var photo string
	_ = h.store.Read(func(q db.DBTX) error {
		return q.QueryRowContext(context.Background(),
			`SELECT COALESCE(logo_sekolah, '') FROM data ORDER BY id DESC LIMIT 1`).Scan(&photo)
	})
	if photo != "" {
		full, ok := safeJoin(h.cfg.MediaDir, photo)
		if ok {
			if b, err := os.ReadFile(full); err == nil {
				c.Set("Content-Type", mime.TypeByExtension(filepath.Ext(full)))
				return c.Send(b)
			}
		}
	}
	b, err := assetsFS.ReadFile("assets/logo.png")
	if err != nil {
		return err
	}
	c.Set("Content-Type", "image/png")
	return c.Send(b)
}

func (h *Handler) serveMedia(c *fiber.Ctx) error {
	rel := strings.TrimPrefix(c.Params("*"), "/")
	full, ok := safeJoin(h.cfg.MediaDir, rel)
	if !ok {
		return c.Status(fiber.StatusNotFound).SendString("Not Found")
	}
	b, err := os.ReadFile(full)
	if err != nil {
		return c.Status(fiber.StatusNotFound).SendString("Not Found")
	}
	ct := mime.TypeByExtension(filepath.Ext(full))
	if ct == "" {
		ct = "application/octet-stream"
	}
	c.Set("Content-Type", ct)
	return c.Send(b)
}

func safeJoin(root, rel string) (string, bool) {
	clean := filepath.Clean(strings.TrimPrefix(path.Clean("/"+rel), "/"))
	if clean == "." || strings.HasPrefix(clean, "..") {
		return "", false
	}
	full := filepath.Join(root, clean)
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return "", false
	}
	absFull, err := filepath.Abs(full)
	if err != nil {
		return "", false
	}
	if absFull != absRoot && !strings.HasPrefix(absFull, absRoot+string(os.PathSeparator)) {
		return "", false
	}
	return full, true
}

var _ = filestore.ValidID
