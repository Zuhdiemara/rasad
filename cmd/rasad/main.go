package main

import (
	"context"
	"embed"
	"flag"
	"log"
	"net/http"
	"os"

	"github.com/zuhdiemara/rasad/internal/platform"
)

//go:embed web/*
var web embed.FS

func main() {
	ctx := context.Background()
	shutdownTelemetry, err := platform.InitTelemetry(ctx)
	if err != nil {
		log.Fatalf("initialize OpenTelemetry: %v", err)
	}
	defer func() { _ = shutdownTelemetry(context.Background()) }()
	addr := flag.String("addr", env("RASAD_ADDR", ":8080"), "HTTP listen address")
	flag.Parse()

	backend := platform.Backend(platform.NewMemoryBackend())
	if databaseURL := os.Getenv("DATABASE_URL"); databaseURL != "" {
		postgres, err := platform.NewPostgresBackend(ctx, databaseURL)
		if err != nil {
			log.Fatalf("connect PostgreSQL: %v", err)
		}
		backend = postgres
		log.Printf("persistent audit store: PostgreSQL")
	} else {
		log.Printf("persistent audit store: memory (set DATABASE_URL for PostgreSQL)")
	}
	store := platform.NewStoreWithBackend(backend)
	defer store.Close()
	server := platform.NewServer(store, web)
	log.Printf("Rasad listening on %s", *addr)
	if err := http.ListenAndServe(*addr, server.Handler()); err != nil {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
