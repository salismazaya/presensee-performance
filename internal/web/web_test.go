package web

import (
	"context"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"github.com/salismazaya/presensee-performance/internal/config"
	"github.com/salismazaya/presensee-performance/internal/db"
)

func TestSSRAndStatic(t *testing.T) {
	dist := t.TempDir()
	os.MkdirAll(filepath.Join(dist, "assets"), 0o755)
	os.WriteFile(filepath.Join(dist, "index.html"), []byte(`<div id="root"></div><script>const baseApiUrl = "{{ BASE_API_URL }}";</script>`), 0o644)
	os.WriteFile(filepath.Join(dist, "piket.html"), []byte(`<div id="root">PIKET</div><script>"{{ BASE_API_URL }}"</script>`), 0o644)
	os.WriteFile(filepath.Join(dist, "assets", "app.js"), []byte("console.log(1)"), 0o644)
	os.WriteFile(filepath.Join(dist, "manifest.webmanifest"), []byte(`{"name":"Presensee","short_name":"Presensee","description":"x"}`), 0o644)

	store, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if _, err := db.MigrateUp(context.Background(), store, db.MigrationsFS()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.DB.Exec(`INSERT INTO data (nama_sekolah, deskripsi_sekolah, nama_aplikasi) VALUES ('SMA 1', 'Deskripsi', 'Presensee Sekolah')`); err != nil {
		t.Fatal(err)
	}

	cfg := &config.Config{FrontendDist: dist, BaseURL: "http://127.0.0.1:8000", MediaDir: t.TempDir(), ServeMedia: true}
	app := fiber.New()
	Register(app, store, cfg)

	get := func(path string, cookies ...string) (int, string, string) {
		req := httptest.NewRequest("GET", path, nil)
		for _, ck := range cookies {
			req.Header.Add("Cookie", ck)
		}
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b), resp.Header.Get("Location")
	}

	status, _, loc := get("/")
	if status != 302 || loc != "/login" {
		t.Fatalf("root no cookie: %d loc=%s", status, loc)
	}
	status, body, _ := get("/login")
	if status != 200 || !strings.Contains(body, `<div id="root">`) {
		t.Fatalf("/login: %d %s", status, body)
	}
	status, body, _ = get("/", "user_type=guru_piket")
	if status != 200 || !strings.Contains(body, "PIKET") || strings.Contains(body, "{{ BASE_API_URL }}") {
		t.Fatalf("piket html: %d %s", status, body)
	}
	if !strings.Contains(body, "http://127.0.0.1:8000/api") {
		t.Fatalf("base api not injected: %s", body)
	}
	status, body, _ = get("/assets/app.js")
	if status != 200 || body != "console.log(1)" {
		t.Fatalf("asset: %d %q", status, body)
	}
	status, body, _ = get("/manifest.webmanifest")
	if status != 200 || !strings.Contains(body, "Presensee Sekolah") || !strings.Contains(body, "Deskripsi") {
		t.Fatalf("manifest: %d %s", status, body)
	}
	status, _, _ = get("/assets/..%2f..%2fetc/passwd")
	if status != 404 {
		t.Fatalf("traversal status = %d", status)
	}
	status, _, _ = get("/api/nope")
	if status != 404 {
		t.Fatalf("api unknown status = %d", status)
	}
}
