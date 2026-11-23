package storage

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
	"time"
)

type Entry struct {
	IsDir   bool   `json:"is_dir"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
}

type Storage struct {
	fsys fs.FS
}

func New(fsys fs.FS) *Storage {
	return &Storage{fsys: fsys}
}

func (s *Storage) GetAllEntries(target string) ([]Entry, error) {
	target = NormalizePath(target)
	if info, err := fs.Stat(s.fsys, target); err != nil {
		return nil, err // Target does not exist, attempting to move out of the root, etc.
	} else if !info.IsDir() {
		return nil, fmt.Errorf("%w: %q is not a directory", fs.ErrInvalid, target) // Not a directory.
	}
	dirEntries, err := fs.ReadDir(s.fsys, target)
	if err != nil {
		return nil, err
	}

	type sortEntry struct {
		entry    Entry
		normName string
	}

	wrapped := make([]sortEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		info, err := de.Info()
		if err != nil {
			return nil, err
		}
		isDir := info.IsDir()
		name := info.Name()
		var size int64
		if !isDir {
			size = info.Size()
		}
		wrapped = append(wrapped, sortEntry{
			entry: Entry{
				IsDir:   isDir,
				Name:    name,
				Size:    size,
				ModTime: info.ModTime().UTC().Format(time.RFC3339),
			},
			normName: strings.ToLower(name),
		})
	}

	slices.SortFunc(wrapped, func(a, b sortEntry) int {
		if a.entry.IsDir != b.entry.IsDir {
			if a.entry.IsDir {
				return -1
			}
			return 1
		}
		return strings.Compare(a.normName, b.normName)
	})

	entries := make([]Entry, len(wrapped))
	for i, w := range wrapped {
		entries[i] = w.entry
	}
	return entries, nil
}

func (s *Storage) OpenFile(target string) (io.ReadSeekCloser, fs.FileInfo, error) {
	target = NormalizePath(target)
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
		return nil, nil, fmt.Errorf("%w: %q is not a regular file", fs.ErrInvalid, target)
	}
	rsc, ok := stream.(io.ReadSeekCloser)
	if !ok {
		stream.Close()
		return nil, nil, errors.New("file does not support seeking")
	}
	return rsc, info, nil
}

func NormalizePath(p string) string {
	normalized := strings.Trim(p, "/")
	if normalized == "" {
		return "."
	}
	return normalized
}
