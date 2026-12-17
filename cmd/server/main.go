package main

import (
	"log"

	"github.com/salismazaya/presensee-performance/internal/admin"
	"github.com/salismazaya/presensee-performance/internal/api"
	"github.com/salismazaya/presensee-performance/internal/config"
	"github.com/salismazaya/presensee-performance/internal/db"
	"github.com/salismazaya/presensee-performance/internal/filestore"
	"github.com/salismazaya/presensee-performance/internal/web"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	store, err := db.Open(cfg.DatabasePath)
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer store.Close()

	files, err := filestore.New(cfg.FileStoreDir)
	if err != nil {
		log.Fatalf("filestore: %v", err)
	}

	apiSrv := api.NewServer(store, cfg, files)
	app := apiSrv.App()
	admin.Register(app, store, cfg)
	web.Register(app, store, cfg)

	log.Printf("Presensee listening on %s", cfg.Addr)
	log.Fatal(app.Listen(cfg.Addr))
}
