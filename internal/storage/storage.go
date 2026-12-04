package storage

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"

	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
)

type Entry struct {
	IsDir   bool   `json:"is_dir"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
}

var (
	caser = cases.Fold()
	maxSearchResults = 200
)

type sortEntry struct {
	entry    Entry
	foldName string
	modTime  time.Time
}

type SortOptions struct {
	Field string // "" or "name" | "mod_time"
	Order string // "" or "asc" | "desc"
}

type Storage struct {
	fsys fs.FS
}

func New(fsys fs.FS) *Storage {
	return &Storage{fsys: fsys}
}

func (s *Storage) GetAllEntries(target string, opts SortOptions) ([]Entry, error) {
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

	wrapped := make([]sortEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		info, err := de.Info()
		if err != nil {
			return nil, err
		}
		isDir := info.IsDir()
		name := info.Name()
		relPath := name
		if target != "." {
			relPath = path.Join(target, name)
		}
		var size int64
		if !isDir {
			size = info.Size()
		}

		wrapped = append(wrapped, sortEntry{
			entry: Entry{
				IsDir:   isDir,
				Name:    name,
				Path:    relPath,
				Size:    size,
				ModTime: info.ModTime().UTC().Format(time.RFC3339),
			},
			foldName: caser.String(norm.NFC.String(name)),
			modTime:  info.ModTime(),
		})
	}

	sortEntries(wrapped, opts)

	entries := make([]Entry, len(wrapped))
	for i, w := range wrapped {
		entries[i] = w.entry
	}
	return entries, nil
}

func (s *Storage) SearchEntries(ctx context.Context, target, query string, opts SortOptions) ([]Entry, error) {
	target = NormalizePath(target)
	if info, err := fs.Stat(s.fsys, target); err != nil {
		return nil, err
	} else if !info.IsDir() {
		return nil, fmt.Errorf("%w: %q is not a directory", fs.ErrInvalid, target)
	}

	foldedQuery := caser.String(norm.NFC.String(strings.TrimSpace(query)))
	if foldedQuery == "" {
		return []Entry{}, nil
	}

	var wrapped []sortEntry
	err := fs.WalkDir(s.fsys, target, func(p string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			if errors.Is(walkErr, fs.ErrPermission) {
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			return walkErr
		}

		if p == target {
			return nil
		}

		info, err := d.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
				return nil
			}
			return err
		}

		name := info.Name()
		foldName := caser.String(norm.NFC.String(name))
		if !strings.Contains(foldName, foldedQuery) {
			return nil
		}
		isDir := info.IsDir()
		var size int64
		if !isDir {
			size = info.Size()
		}

		wrapped = append(wrapped, sortEntry{
			entry: Entry{
				IsDir:   isDir,
				Name:    name,
				Path:    p,
				Size:    size,
				ModTime: info.ModTime().UTC().Format(time.RFC3339),
			},
			foldName: foldName,
			modTime:  info.ModTime(),
		})

		if len(wrapped) >= maxSearchResults {
			return fs.SkipAll
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sortEntries(wrapped, opts)

	entries := make([]Entry, len(wrapped))
	for i, w := range wrapped {
		entries[i] = w.entry
	}
	return entries, nil
}

func sortEntries(entries []sortEntry, opts SortOptions) {
	isDesc := opts.Order == "desc"
	slices.SortFunc(entries, func(a, b sortEntry) int {
		if a.entry.IsDir != b.entry.IsDir {
			res := 1
			if a.entry.IsDir {
				res = -1
			}
			if isDesc {
				return -res
			}
			return res
		}

		var res int
		switch opts.Field {
		case "mod_time":
			if res = a.modTime.Compare(b.modTime); res == 0 {
				res = compareNatural(a, b)
			}
		default:
			res = compareNatural(a, b)
		}

		if isDesc {
			return -res
		}
		return res
	})
}

func compareNatural(a, b sortEntry) int {
	fa, fb := a.foldName, b.foldName
	ia, ib := 0, 0

	for ia < len(fa) && ib < len(fb) {
		ca, cb := fa[ia], fb[ib]

		if isDigit(ca) && isDigit(cb) {
			ja, jb := ia+1, ib+1
			for ja < len(fa) && isDigit(fa[ja]) {
				ja++
			}
			for jb < len(fb) && isDigit(fb[jb]) {
				jb++
			}

			if res := compareNumeric(fa[ia:ja], fb[ib:jb]); res != 0 {
				return res
			}
			ia, ib = ja, jb
			continue
		}

		if ca != cb {
			return cmp.Compare(ca, cb)
		}
		ia++
		ib++
	}

	if res := cmp.Compare(len(fa), len(fb)); res != 0 {
		return res
	}
	return cmp.Compare(a.entry.Name, b.entry.Name)
}

func isDigit(b byte) bool {
	return '0' <= b && b <= '9'
}

func compareNumeric(a, b string) int {
	ta := strings.TrimLeft(a, "0")
	tb := strings.TrimLeft(b, "0")

	if res := cmp.Compare(len(ta), len(tb)); res != 0 {
		return res
	}
	if res := cmp.Compare(ta, tb); res != 0 {
		return res
	}
	return cmp.Compare(len(a), len(b))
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
