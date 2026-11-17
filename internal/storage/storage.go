package storage

import (
	"io/fs"
	"slices"
	"strings"
	"time"
)

type Entry struct {
	IsDir          bool
	Name           string
	NormalizedName string
	Size           int64
	ModTime        string
}

type Storage struct {
	fsys fs.FS
}

func New(fsys fs.FS) *Storage {
	return &Storage{fsys: fsys}
}

func (s *Storage) GetAllEntries(target string) ([]Entry, error) {
	target = normalizePath(target)
	entries := []Entry{}
	de, err := fs.ReadDir(s.fsys, target)
	// Target does not exist, attempting to move out of the root, not a folder, etc.
	if err != nil {
		return nil, err
	}
	for _, entry := range de {
		info, err := entry.Info()
		if err != nil {
			return nil, err
		}
		var size int64
		if !entry.IsDir() {
			size = info.Size()
		}
		entries = append(entries, Entry{
			IsDir:          entry.IsDir(),
			Name:           entry.Name(),
			NormalizedName: strings.ToLower(entry.Name()),
			Size:           size,
			ModTime:        info.ModTime().UTC().Format(time.RFC3339),
		})
	}
	slices.SortFunc(entries, func(a, b Entry) int {
		if a.IsDir != b.IsDir {
			if a.IsDir {
				return -1
			}
			return 1
		}
		return strings.Compare(a.NormalizedName, b.NormalizedName)
	})
	return entries, nil
}

func normalizePath(p string) string {
	normalized := strings.Trim(p, "/")
	if normalized == "" {
		return "."
	}
	return normalized
}
