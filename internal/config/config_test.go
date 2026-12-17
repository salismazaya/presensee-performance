package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	dir := t.TempDir()
	oldWD, _ := os.Getwd()
	defer os.Chdir(oldWD)
	os.Chdir(dir)

	t.Setenv("PORT", "")
	t.Setenv("BASE_URL", "http://example.test/")
	t.Setenv("DATABASE_PATH", "")
	t.Setenv("TIME_ZONE", "")
	os.WriteFile(filepath.Join(dir, ".version"), []byte("2.1.33.14\r\n"), 0o644)

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":8000" {
		t.Fatalf("Addr = %q", cfg.Addr)
	}
	if cfg.BaseURL != "http://example.test" {
		t.Fatalf("BaseURL = %q", cfg.BaseURL)
	}
	if cfg.DatabasePath != "./presensee.db" {
		t.Fatalf("DatabasePath = %q", cfg.DatabasePath)
	}
	if cfg.TimeZone != "Asia/Jakarta" {
		t.Fatalf("TimeZone = %q", cfg.TimeZone)
	}
	if cfg.Version() != "2.1.33.14" {
		t.Fatalf("Version = %q", cfg.Version())
	}
}

func TestVersionFromEnvOverridesFile(t *testing.T) {
	dir := t.TempDir()
	oldWD, _ := os.Getwd()
	defer os.Chdir(oldWD)
	os.Chdir(dir)
	os.WriteFile(filepath.Join(dir, ".version"), []byte("2.1.3"), 0o644)
	t.Setenv("VERSION", "2.0.0-performance")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Version() != "2.0.0-performance" {
		t.Fatalf("Version = %q", cfg.Version())
	}
}
