package main

import (
	"log"
	"net/http"
	"os"

	"mygo/internal/config"
	"mygo/internal/server"
	"mygo/internal/storage"
)

func main() {
	rootPath, err := config.Load()
	if err != nil {
		log.Fatalf("Failed to load configuration: %v", err)
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		log.Fatalf("Failed to open %q: %v", rootPath, err)
	}
	defer root.Close()

	st := storage.New(root.FS())
	srv := server.New(st)

	log.Println("Server listening on :8080")
	log.Fatal(http.ListenAndServe("0.0.0.0:8080", srv.Handler()))
}
