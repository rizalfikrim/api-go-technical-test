package main

import (
	"log"
	"os"

	"product-api/internal/database"
	"product-api/internal/seed"
)

func main() {
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = database.DefaultPath
	}

	db, err := database.Open(dbPath)
	if err != nil {
		log.Fatalf("initialize database: %v", err)
	}

	inserted, skipped, err := seed.Run(db)
	if err != nil {
		log.Fatalf("seed database: %v", err)
	}

	log.Printf("seed selesai: %d produk ditambahkan, %d produk sudah ada (database: %s)", inserted, skipped, dbPath)
}
