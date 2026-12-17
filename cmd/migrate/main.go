package main

import (
	"context"
	"fmt"
	"os"
	"strconv"

	"github.com/salismazaya/presensee-performance/internal/config"
	"github.com/salismazaya/presensee-performance/internal/db"
)

const migrationsDir = "internal/db/migrations"

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) > 0 && args[0] == "create" {
		if len(args) < 2 {
			return fmt.Errorf("usage: migrate create <name>")
		}
		up, down, err := db.CreateMigration(migrationsDir, args[1])
		if err != nil {
			return err
		}
		fmt.Println(up)
		fmt.Println(down)
		fmt.Println("catatan: rebuild binary server agar migrasi baru ter-embed")
		return nil
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	store, err := db.Open(cfg.DatabasePath)
	if err != nil {
		return err
	}
	defer store.Close()

	fsys := os.DirFS(migrationsDir)
	ctx := context.Background()
	cmd := "up"
	if len(args) > 0 {
		cmd = args[0]
	}

	switch cmd {
	case "up", "migrate":
		ran, err := db.MigrateUp(ctx, store, fsys)
		if err != nil {
			return err
		}
		for _, v := range ran {
			fmt.Printf("applied: %d\n", v)
		}
		if len(ran) == 0 {
			fmt.Println("No migrations to apply.")
		}
	case "down":
		steps := 1
		if len(args) > 1 {
			if args[1] == "all" {
				steps = -1
			} else {
				n, err := strconv.Atoi(args[1])
				if err != nil || n < 1 {
					return fmt.Errorf("usage: migrate down [n|all]")
				}
				steps = n
			}
		}
		reverted, err := db.MigrateDown(ctx, store, fsys, steps)
		if err != nil {
			return err
		}
		for _, v := range reverted {
			fmt.Printf("reverted: %d\n", v)
		}
		if len(reverted) == 0 {
			fmt.Println("No migrations to revert.")
		}
	case "status":
		migrations, err := db.LoadMigrations(fsys)
		if err != nil {
			return err
		}
		applied, err := db.AppliedVersions(ctx, store)
		if err != nil {
			return err
		}
		done := map[int]bool{}
		for _, v := range applied {
			done[v] = true
		}
		for _, m := range migrations {
			mark := " "
			if done[m.Version] {
				mark = "X"
			}
			fmt.Printf("[%s] %04d_%s\n", mark, m.Version, m.Name)
		}
	default:
		return fmt.Errorf("usage: migrate [up|down [n|all]|status|create <name>]")
	}
	return nil
}
