package storage

import (
	"archive/zip"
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

var (
	caser            = cases.Fold()
	maxSearchResults = 200
)

type Storage struct {
	fsys fs.FS
}

func New(fsys fs.FS) *Storage {
	return &Storage{fsys: fsys}
}

type Entry struct {
	IsDir   bool   `json:"is_dir"`
	Name    string `json:"name"`
	Path    string `json:"path"`
	Size    int64  `json:"size"`
	ModTime string `json:"mod_time"`
}

type sortEntry struct {
	entry    Entry
	foldName string
	modTime  time.Time
}

type SortOptions struct {
	Field string // "" or "name" | "mod_time"
	Order string // "" or "asc" | "desc"
}

func NormalizePath(p string) string {
	normalized := strings.Trim(p, "/")
	if normalized == "" {
		return "."
	}
	return normalized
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

type zipEntryItem struct {
	path string
	info fs.FileInfo
}

func (s *Storage) WriteZip(ctx context.Context, paths []string, w io.Writer, onReady func(filename string)) error {
	items, err := s.resolveZipItems(paths)
	if err != nil {
		return err
	}

	if onReady != nil {
		onReady(buildZipFilename(items))
	}

	zw := zip.NewWriter(w)
	seen := make(map[string]struct{})

	for _, item := range items {
		if ctx.Err() != nil {
			_ = zw.Close()
			return ctx.Err()
		}

		if err := s.addItemToZip(ctx, zw, seen, item); err != nil {
			_ = zw.Close()
			return err
		}
	}

	return zw.Close()
}

func (s *Storage) resolveZipItems(paths []string) ([]zipEntryItem, error) {
	if len(paths) == 0 {
		return nil, fmt.Errorf("%w: paths must not be empty", fs.ErrInvalid)
	}

	items := make([]zipEntryItem, 0, len(paths))
	for _, raw := range paths {
		p := NormalizePath(raw)
		if p == "." {
			return nil, fmt.Errorf("%w: cannot archive root directly", fs.ErrInvalid)
		}

		info, err := fs.Stat(s.fsys, p)
		if err != nil {
			return nil, err
		}

		if !info.IsDir() && !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%w: %q is not a regular file or directory", fs.ErrInvalid, p)
		}

		items = append(items, zipEntryItem{path: p, info: info})
	}

	return items, nil
}

func buildZipFilename(items []zipEntryItem) string {
	if len(items) != 1 {
		return "MyGo.zip"
	}

	item := items[0]
	base := path.Base(item.path)

	if !item.info.IsDir() {
		if ext := path.Ext(base); ext != "" {
			if stem := strings.TrimSuffix(base, ext); stem != "" {
				return stem + ".zip"
			}
		}
	}
	return base + ".zip"
}

func (s *Storage) addItemToZip(ctx context.Context, zw *zip.Writer, seen map[string]struct{}, item zipEntryItem) error {
	if !item.info.IsDir() {
		zipName := uniqueZipName(seen, path.Base(item.path), false)
		return s.writeFileEntry(zw, item.path, zipName, item.info)
	}

	rootName := uniqueZipName(seen, path.Base(item.path), true)
	return fs.WalkDir(s.fsys, item.path, func(p string, d fs.DirEntry, walkErr error) error {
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

		var relPath string
		if p == item.path {
			relPath = rootName
		} else {
			relPath = path.Join(rootName, strings.TrimPrefix(p, item.path+"/"))
		}

		fi, err := d.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
				return nil
			}
			return err
		}

		if fi.IsDir() {
			seen[relPath+"/"] = struct{}{}
			fh, err := zip.FileInfoHeader(fi)
			if err != nil {
				return err
			}
			fh.Name = relPath + "/"
			fh.Method = zip.Store
			_, err = zw.CreateHeader(fh)
			return err
		}

		if !fi.Mode().IsRegular() {
			return nil
		}

		seen[relPath] = struct{}{}
		return s.writeFileEntry(zw, p, relPath, fi)
	})
}

func uniqueZipName(seen map[string]struct{}, base string, isDir bool) string {
	key := base
	if isDir {
		key += "/"
	}
	if _, exists := seen[key]; !exists {
		seen[key] = struct{}{}
		return base
	}

	ext := ""
	stem := base
	if !isDir {
		ext = path.Ext(stem)
		stem = strings.TrimSuffix(base, ext)
	}

	for i := 1; ; i++ {
		candidate := fmt.Sprintf("%s (%d)%s", stem, i, ext)
		candKey := candidate
		if isDir {
			candKey += "/"
		}
		if _, exists := seen[candKey]; !exists {
			seen[candKey] = struct{}{}
			return candidate
		}
	}
}

func (s *Storage) writeFileEntry(zw *zip.Writer, srcPath, zipPath string, fi fs.FileInfo) error {
	fr, err := s.fsys.Open(srcPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission) {
			return nil
		}
		return err
	}
	defer fr.Close()

	fh, err := zip.FileInfoHeader(fi)
	if err != nil {
		return err
	}
	fh.Name = zipPath
	fh.Method = chooseZipMethod(fi.Name())

	fw, err := zw.CreateHeader(fh)
	if err != nil {
		return err
	}

	_, err = io.Copy(fw, fr)
	return err
}

func chooseZipMethod(name string) uint16 {
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".avif",
		".mp4", ".mkv", ".mov", ".avi", ".webm",
		".mp3", ".aac", ".flac", ".ogg", ".m4a",
		".zip", ".gz", ".7z", ".rar", ".zst", ".pdf":
		return zip.Store
	default:
		return zip.Deflate
	}
}
