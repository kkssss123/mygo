package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"mygo/internal/config"
	"mygo/internal/server"
	"mygo/internal/storage"
)

func main() {
	if err := run(); err != nil {
		log.Fatalf("server exited with error: %v", err)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("failed to load configuration: %v", err)
	}

	if err := os.MkdirAll(filepath.Dir(cfg.LogPath), 0755); err != nil {
		log.Fatalf("failed to create log directory: %v", err)
	}

	logFile, err := os.OpenFile(cfg.LogPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		log.Fatalf("failed to open log file: %v", err)
	}
	defer logFile.Close()

	root, err := os.OpenRoot(cfg.RootDir)
	if err != nil {
		log.Fatalf("failed to open %q: %v", cfg.RootDir, err)
	}
	defer root.Close()

	st := storage.New(root.FS())
	logger := server.NewLogger(os.Stdout, logFile)
	srv := server.New(st, logger)

	log.Println("Server listening on :8080")
	log.Printf("Log file at %s", cfg.LogPath)
	return http.ListenAndServe("0.0.0.0:8080", srv.Handler())
}
