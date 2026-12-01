package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/zuhdiemara/rasad/internal/platform"
)

func main() {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		fmt.Fprintln(os.Stderr, "DATABASE_URL is required")
		os.Exit(2)
	}
	backend, err := platform.NewPostgresBackend(context.Background(), databaseURL)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	defer backend.Close()
	result, err := backend.VerifyAudit(context.Background())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	_ = json.NewEncoder(os.Stdout).Encode(result)
	if !result.Valid {
		os.Exit(1)
	}
}
