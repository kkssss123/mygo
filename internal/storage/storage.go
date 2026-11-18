package storage

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"
)

type Entry struct {
	IsDir          bool   `json:"id_dir"`
	Name           string `json:"name"`
	NormalizedName string `json:"-"`
	Size           int64  `json:"size"`
	ModTime        string `json:"mod_time"`
}

type Storage struct {
	fsys fs.FS
}

func New(fsys fs.FS) *Storage {
	return &Storage{fsys: fsys}
}

func (s *Storage) GetAllEntries(target string) ([]Entry, error) {
	target = normalizePath(target)
	if info, err := fs.Stat(s.fsys, target); err != nil {
		return nil, err // Target does not exist, attempting to move out of the root, etc.
	} else if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", target) // Not a directory.
	}
	de, err := fs.ReadDir(s.fsys, target)
	if err != nil {
		return nil, err
	}
	entries := []Entry{}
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

func (s *Storage) OpenFile(target string) (fs.File, fs.FileInfo, error) {
	target = normalizePath(target)
	stream, err := s.fsys.Open(target)
	// Target not exist, invalid path (e. g., escaping root), etc.
	if err != nil {
		return nil, nil, err
	}
	info, err := stream.Stat()
	// Failed to get file info.
	if err != nil {
		stream.Close()
		return nil, nil, err
	}
	// Reject non-regular files(e.g., directories, named pipes, devices, etc.).
	// Accepts symlinks unless they escape the root.
	if !info.Mode().IsRegular() {
		stream.Close()
		return nil, nil, fs.ErrInvalid
	}
	return stream, info, nil
}

func normalizePath(p string) string {
	normalized := strings.Trim(p, "/")
	if normalized == "" {
		return "."
	}
	return normalized
}
