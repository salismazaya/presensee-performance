package config

import (
	"os"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/joho/godotenv"
)

type Config struct {
	Addr         string
	DatabasePath string
	MediaDir     string
	FileStoreDir string
	FrontendDist string
	BaseURL      string
	TimeZone     string
	Debug        bool
	ServeMedia   bool
	VersionFile  string
	Loc          *time.Location
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return strings.EqualFold(strings.TrimSpace(v), "true")
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	port := env("PORT", "8000")
	addr := port
	if !strings.HasPrefix(addr, ":") {
		addr = ":" + addr
	}

	tz := env("TIME_ZONE", "Asia/Jakarta")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil, err
	}

	return &Config{
		Addr:         addr,
		DatabasePath: env("DATABASE_PATH", "./presensee.db"),
		MediaDir:     env("MEDIA_DIR", "./media"),
		FileStoreDir: env("FILE_STORE_DIR", "./var/files"),
		FrontendDist: env("FRONTEND_DIST", "./frontend/dist"),
		BaseURL:      strings.TrimRight(env("BASE_URL", ""), "/"),
		TimeZone:     tz,
		Debug:        envBool("DEBUG", false),
		ServeMedia:   envBool("SERVE_MEDIA", true),
		VersionFile:  env("VERSION_FILE", ".version"),
		Loc:          loc,
	}, nil
}

func (c *Config) Version() string {
	if v := strings.TrimSpace(env("VERSION", "")); v != "" {
		return v
	}
	b, err := os.ReadFile(c.VersionFile)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func ParseBool(s string) bool {
	b, _ := strconv.ParseBool(s)
	return b
}
