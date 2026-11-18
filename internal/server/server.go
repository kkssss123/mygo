package server

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"

	"mygo/internal/storage"
)

type Server struct {
	storage *storage.Storage
}

func New(storage *storage.Storage) *Server {
	return &Server{storage: storage}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/entries", s.ReadEntries)
	return mux
}

func (s *Server) ReadEntries(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("path")
	entries, err := s.storage.GetAllEntries(target)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(w, err.Error(), http.StatusNotFound)
		} else {
			http.Error(w, err.Error(), http.StatusBadRequest)
		}
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	if err := json.NewEncoder(w).Encode(entries); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
