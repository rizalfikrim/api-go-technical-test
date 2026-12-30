package main

import (
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"product-api/internal/database"
	"product-api/internal/product"
)

func main() {
	dbPath := envOrDefault("DB_PATH", database.DefaultPath)
	port := envOrDefault("PORT", "8080")

	db, err := database.Open(dbPath)
	if err != nil {
		log.Fatalf("initialize database: %v", err)
	}

	server := &http.Server{
		Addr:              listenAddr(port),
		Handler:           product.NewHandler(db).Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	log.Printf("product API listening on %s (database: %s)", server.Addr, dbPath)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("server error: %v", err)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func listenAddr(port string) string {
	port = strings.TrimSpace(port)
	if port == "" {
		return ":8080"
	}
	if strings.Contains(port, ":") {
		return port
	}
	return ":" + port
}
