package main

import (
	"fmt"
	"log"
	"os"

	pgdatabase "universal-curriculum/internal/infrastructure/database"
	"universal-curriculum/internal/infrastructure/config"
	"universal-curriculum/internal/infrastructure/database/migrations"
)

func main() {
	if len(os.Args) != 2 {
		usage()
		os.Exit(2)
	}

	cfg, err := config.LoadConfig()
	if err != nil {
		log.Fatalf("Load configuration: %v", err)
	}

	database, err := pgdatabase.Open(cfg.PostgresConnString())
	if err != nil {
		log.Fatalf("Open database: %v", err)
	}
	defer database.Close()

	switch os.Args[1] {
	case "up":
		err = migrations.Up(database)
	case "status":
		err = migrations.Status(database)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		log.Fatalf("Run migration command %q: %v", os.Args[1], err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "Usage: migrate <up|status>")
}
