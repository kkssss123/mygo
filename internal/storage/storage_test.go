package storage_test

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kkssss123/mygo/internal/storage"
	"github.com/kkssss123/mygo/internal/testutil"
)

func TestGetAllEntries(t *testing.T) {
	baseTime := time.Date(2026, 11, 17, 13, 37, 0, 0, time.Local)
	st, fixtures := testutil.SetupTestStorage(t, baseTime)
	wantRoot := testutil.WantEntries(fixtures, ".")
	wantDocs := testutil.WantEntries(fixtures, "Docs")

	tests := []struct {
		name    string
		path    string
		want    []storage.Entry
		wantErr bool
	}{
		{
			name: "root with empty string",
			path: "",
			want: wantRoot,
		},
		{
			name: "root with slash",
			path: "/",
			want: wantRoot,
		},
		{
			name: "root with dot",
			path: ".",
			want: wantRoot,
		},
		{
			name: "subdirectory",
			path: "Docs",
			want: wantDocs,
		},
		{
			name:    "does not exist",
			path:    "not-a-path",
			wantErr: true,
		},
		{
			name:    "not a directory",
			path:    "Docs/paper.pdf",
			wantErr: true,
		},
		{
			name:    "escape root",
			path:    "Docs/../../",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := st.GetAllEntries(tt.path, storage.SortOptions{})
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetAllEntries(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
			if !tt.wantErr && !testutil.SameEntrySet(got, tt.want) {
				t.Errorf("GetAllEntries(%q) \n[got]\n%+v \n[want]\n%+v", tt.path, got, tt.want)
			}
		})
	}
}

func TestGetAllEntries_Sort(t *testing.T) {
	t1 := time.Date(2026, 11, 20, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 20, 11, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

	mapFS := fstest.MapFS{
		"dirB/keep":        {Mode: fs.ModeDir, ModTime: t1},
		"dirA/keep":        {Mode: fs.ModeDir, ModTime: t3},
		"1.jpg":            {Data: []byte("1"), ModTime: t2},
		"01.jpg":           {Data: []byte("01"), ModTime: t2},
		"2.jpg":            {Data: []byte("2"), ModTime: t1},
		"10.jpg":           {Data: []byte("10"), ModTime: t3},
		"B.txt":            {Data: []byte("B"), ModTime: t2},
		"a.txt":            {Data: []byte("a"), ModTime: t2},
		"가.txt":            {Data: []byte("nfc"), ModTime: t1},
		"\u1102\u1161.txt": {Data: []byte("nfd-na"), ModTime: t1}, // NFD "나.txt"
	}

	mapFS["dirA"] = &fstest.MapFile{Mode: fs.ModeDir, ModTime: t3}
	mapFS["dirB"] = &fstest.MapFile{Mode: fs.ModeDir, ModTime: t1}

	st := storage.New(mapFS)

	tests := []struct {
		name string
		opts storage.SortOptions
		want []string
	}{
		{
			name: "default (name asc): dirs first, natural order, case-insensitive, NFC/NFD",
			opts: storage.SortOptions{},
			want: []string{
				"dirA",
				"dirB",
				"1.jpg",
				"01.jpg",
				"2.jpg",
				"10.jpg",
				"a.txt",
				"B.txt",
				"가.txt",
				"\u1102\u1161.txt",
			},
		},
		{
			name: "name desc: files first, reverse natural order",
			opts: storage.SortOptions{Field: "name", Order: "desc"},
			want: []string{
				"\u1102\u1161.txt",
				"가.txt",
				"B.txt",
				"a.txt",
				"10.jpg",
				"2.jpg",
				"01.jpg",
				"1.jpg",
				"dirB",
				"dirA",
			},
		},
		{
			name: "mod_time asc: dirs first, oldest first, name tie-breaker",
			opts: storage.SortOptions{Field: "mod_time", Order: "asc"},
			want: []string{
				"dirB",             // t1
				"dirA",             // t3
				"2.jpg",            // t1
				"가.txt",            // t1
				"\u1102\u1161.txt", // t1
				"1.jpg",            // t2
				"01.jpg",           // t2
				"a.txt",            // t2
				"B.txt",            // t2
				"10.jpg",           // t3
			},
		},
		{
			name: "mod_time desc: files first, newest first, reverse name tie-breaker",
			opts: storage.SortOptions{Field: "mod_time", Order: "desc"},
			want: []string{
				"10.jpg",           // t3
				"B.txt",            // t2
				"a.txt",            // t2
				"01.jpg",           // t2
				"1.jpg",            // t2
				"\u1102\u1161.txt", // t1
				"가.txt",            // t1
				"2.jpg",            // t1
				"dirA",             // t3
				"dirB",             // t1
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotEntries, err := st.GetAllEntries(".", tt.opts)
			if err != nil {
				t.Fatalf("GetAllEntries() unexpected error: %v", err)
			}

			gotNames := make([]string, len(gotEntries))
			for i, e := range gotEntries {
				gotNames[i] = e.Name
			}

			if !slices.Equal(gotNames, tt.want) {
				t.Errorf("GetAllEntries(%+v)\n[got]  %v\n[want] %v", tt.opts, gotNames, tt.want)
			}
		})
	}
}

func TestSearchEntries(t *testing.T) {
	baseTime := time.Date(2026, 12, 4, 19, 0, 0, 0, time.Local)
	st, fixtures := testutil.SetupTestStorage(t, baseTime)

	tests := []struct {
		name    string
		target  string
		query   string
		opts    storage.SortOptions
		want    []storage.Entry
		wantErr bool
	}{
		{
			name:   "recursive match across nested subdirectories (case-insensitive)",
			target: ".",
			query:  "NOTE",
			want:   []storage.Entry{fixtures["Docs/archive/2026/note.txt"].ToEntry()}, // 또는 testutil 헬퍼
		},
		{
			name:   "scoped to target subdirectory",
			target: "images",
			query:  "note",
			want:   []storage.Entry{},
		},
		{
			name:   "matches directory name as well as files",
			target: "",
			query:  "2026",
			want:   []storage.Entry{fixtures["Docs/archive/2026"].ToEntry()},
		},
		{
			name:   "matches NFC filename with NFD query",
			target: "images",
			query:  "가\u110c\u1169\u11a8", // NFD "가족"
			want:   []storage.Entry{fixtures["images/사진/가족여행.jpg"].ToEntry()},
		},
		{
			name:   "blank query returns empty slice without error",
			target: ".",
			query:  "   ",
			want:   []storage.Entry{},
		},
		{
			name:    "invalid target path returns error",
			target:  "Docs/../../",
			query:   "note",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := st.SearchEntries(t.Context(), tt.target, tt.query, tt.opts)
			if (err != nil) != tt.wantErr {
				t.Fatalf("SearchEntries(%q, %q) error = %v, wantErr %v", tt.target, tt.query, err, tt.wantErr)
			}
			if !tt.wantErr && !testutil.SameEntrySet(got, tt.want) {
				t.Errorf("SearchEntries(%q, %q)\n[got]  %+v\n[want] %+v", tt.target, tt.query, got, tt.want)
			}
		})
	}

	t.Run("stops immediately when context is canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		_, err := st.SearchEntries(ctx, ".", "paper", storage.SortOptions{})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("SearchEntries() with canceled ctx error = %v, want context.Canceled", err)
		}
	})

	t.Run("caps results at maxSearchResults", func(t *testing.T) {
		mapFS := make(fstest.MapFS, 250)
		for i := range 250 {
			name := fmt.Sprintf("item_%03d.txt", i)
			mapFS[name] = &fstest.MapFile{Data: []byte("x"), ModTime: baseTime}
		}

		largeSt := storage.New(mapFS)
		got, err := largeSt.SearchEntries(t.Context(), ".", "item", storage.SortOptions{})
		if err != nil {
			t.Fatalf("SearchEntries() unexpected error: %v", err)
		}
		if len(got) != 200 {
			t.Errorf("len(got) = %d, want 200", len(got))
		}
	})
}

func TestOpenFile(t *testing.T) {
	baseTime := time.Date(2026, 11, 17, 21, 11, 0, 0, time.Local)
	st, fixtures := testutil.SetupTestStorage(t, baseTime)

	tests := []struct {
		name        string
		path        string
		wantFixture testutil.Fixture
		wantErr     bool
	}{
		{
			name:        "open regular file",
			path:        "Docs/paper.pdf",
			wantFixture: fixtures["Docs/paper.pdf"],
		},
		{
			name:        "trimmed leading and trailing slashes",
			path:        "/README.md/",
			wantFixture: fixtures["README.md"],
		},
		{
			name:    "reject directory",
			path:    "Docs",
			wantErr: true,
		},
		{
			name:    "cannot open root",
			path:    "/",
			wantErr: true,
		},
		{
			name:    "missing file",
			path:    "Docs/missing-file.txt",
			wantErr: true,
		},
		{
			name:    "escape root",
			path:    "Docs/../../no.txt",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stream, info, err := st.OpenFile(tt.path)
			if (err != nil) != tt.wantErr {
				t.Fatalf("OpenFile(%q) error = %v, wantErr %v", tt.path, err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			defer stream.Close()

			if info.Name() != tt.wantFixture.Name {
				t.Errorf("name = %q, want %q", info.Name(), tt.wantFixture.Name)
			}
			if info.Size() != tt.wantFixture.Size {
				t.Errorf("size() = %v, want %v", info.Size(), tt.wantFixture.Size)
			}
			if !info.ModTime().Equal(tt.wantFixture.ModTime) {
				t.Errorf("mtime() = %v, want %v", info.ModTime(), tt.wantFixture.ModTime)
			}

			gotBytes, err := io.ReadAll(stream)
			if err != nil {
				t.Fatalf("failed to read stream: %v", err)
			}
			if string(gotBytes) != tt.wantFixture.Content {
				t.Errorf("content = %q, want %q", string(gotBytes), tt.wantFixture.Content)
			}
		})
	}
}

func TestPathTraversals(t *testing.T) {
	outsideDir := t.TempDir()
	secretPath := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(secretPath, []byte("SECRET"), 0644); err != nil {
		t.Fatal(err)
	}

	rootDir := t.TempDir()
	safePath := filepath.Join(rootDir, "safe.txt")
	if err := os.WriteFile(safePath, []byte("SAFE"), 0644); err != nil {
		t.Fatal(err)
	}

	symlinks := map[string]string{
		"escape_abs_file": secretPath,
		"escape_rel_file": filepath.Join("..", filepath.Base(outsideDir), "secret.txt"),
		"escape_dir":      outsideDir,
		"safe":            "safe.txt",
	}

	for name, target := range symlinks {
		if err := os.Symlink(target, filepath.Join(rootDir, name)); err != nil {
			t.Skipf("skip symlink test: %v", err)
		}
	}

	root, err := os.OpenRoot(rootDir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	st := storage.New(root.FS())

	t.Run("block external file symlink via OpenFile", func(t *testing.T) {
		for _, name := range []string{"escape_abs_file", "escape_rel_file"} {
			if stream, _, err := st.OpenFile(name); err == nil {
				stream.Close()
				t.Errorf("OpenFile(%q) succeeded, want error blocking symlink escape", name)
			}
		}
	})

	t.Run("block external dir symlink via GetAllEntries", func(t *testing.T) {
		entries, err := st.GetAllEntries("escape_dir", storage.SortOptions{})
		if runtime.GOOS != "windows" && err == nil {
			t.Errorf("GetAllEntries(\"escape_dir\") succeeded, want error blocking symlink escape")
		}
		if len(entries) > 0 {
			t.Errorf("GetAllEntries(\"escape_dir\") leaked external entries: %+v", entries)
		}
	})

	t.Run("allow internal symlink within root", func(t *testing.T) {
		rc, _, err := st.OpenFile("safe")
		if err != nil {
			t.Fatalf("OpenFile(\"safe\") failed: %v", err)
		}
		rc.Close()
	})

	t.Run("block external symlink via WriteZip", func(t *testing.T) {
		for _, name := range []string{"escape_abs_file", "escape_dir"} {
			var buf bytes.Buffer
			if err := st.WriteZip(t.Context(), []string{name}, &buf, nil); err == nil {
				t.Errorf("WriteZip(%q) succeeded, want error blocking symlink escape", name)
			}
		}
	})
}

func TestPermissionDenied(t *testing.T) {
	st := storage.New(testutil.ErrFS{Err: fs.ErrPermission})

	if _, _, err := st.OpenFile("file.txt"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Openfile() error = %v, want fs.ErrPermission", err)
	}
	if _, err := st.GetAllEntries("dir", storage.SortOptions{}); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("GetAllEntries() error = %v, want fs.ErrPermission", err)
	}
}

func TestWriteZip(t *testing.T) {
	mapFS := fstest.MapFS{
		"README.md":             {Data: []byte("# MyGo")},
		"Docs/paper.pdf":        {Data: []byte("%PDF-1.7")},
		"Docs/archive/note.txt": {Data: []byte("nested note")},
		"sub1/report.txt":       {Data: []byte("report from sub1")},
		"sub2/report.txt":       {Data: []byte("report from sub2")},
		"sub1/dup":              {Mode: fs.ModeDir},
		"sub1/dup/a.txt":        {Data: []byte("dir1 file")},
		"sub2/dup":              {Mode: fs.ModeDir},
		"sub2/dup/b.txt":        {Data: []byte("dir2 file")},
		"emptyDir":              {Mode: fs.ModeDir},
		".gitignore":            {Data: []byte("*.log")},
		"v1.2.0/a.txt":          {Data: []byte("release")},
	}
	st := storage.New(mapFS)

	readZipEntries := func(t *testing.T, data []byte) map[string]struct {
		content string
		method  uint16
	} {
		t.Helper()
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			t.Fatalf("zip.NewReader() failed: %v", err)
		}
		got := make(map[string]struct {
			content string
			method  uint16
		}, len(zr.File))
		for _, f := range zr.File {
			rc, err := f.Open()
			if err != nil {
				t.Fatalf("open zip entry %q: %v", f.Name, err)
			}
			b, err := io.ReadAll(rc)
			rc.Close()
			if err != nil {
				t.Fatalf("read zip entry %q: %v", f.Name, err)
			}
			got[f.Name] = struct {
				content string
				method  uint16
			}{
				content: string(b),
				method:  f.Method,
			}
		}
		return got
	}

	t.Run("single file uses Deflate for text", func(t *testing.T) {
		var buf bytes.Buffer
		if err := st.WriteZip(t.Context(), []string{"/README.md/"}, &buf, nil); err != nil {
			t.Fatalf("WriteZip() unexpected error: %v", err)
		}

		entries := readZipEntries(t, buf.Bytes())
		if len(entries) != 1 {
			t.Fatalf("len(entries) = %d, want 1", len(entries))
		}
		got, ok := entries["README.md"]
		if !ok {
			t.Fatalf("missing entry README.md in %+v", entries)
		}
		if got.content != "# MyGo" {
			t.Errorf("content = %q, want %q", got.content, "# MyGo")
		}
		if got.method != zip.Deflate {
			t.Errorf("method = %d, want zip.Deflate (%d)", got.method, zip.Deflate)
		}
	})

	t.Run("nested directory preserves hierarchy and chooses Store for pre-compressed files", func(t *testing.T) {
		var buf bytes.Buffer
		if err := st.WriteZip(t.Context(), []string{"Docs"}, &buf, nil); err != nil {
			t.Fatalf("WriteZip() unexpected error: %v", err)
		}

		entries := readZipEntries(t, buf.Bytes())
		wantEntries := map[string]struct {
			content string
			method  uint16
		}{
			"Docs/":                 {content: "", method: zip.Store},
			"Docs/paper.pdf":        {content: "%PDF-1.7", method: zip.Store},
			"Docs/archive/":         {content: "", method: zip.Store},
			"Docs/archive/note.txt": {content: "nested note", method: zip.Deflate},
		}

		if len(entries) != len(wantEntries) {
			t.Fatalf("len(entries) = %d, want %d (%+v)", len(entries), len(wantEntries), entries)
		}
		for name, want := range wantEntries {
			got, ok := entries[name]
			if !ok {
				t.Errorf("missing entry %q", name)
				continue
			}
			if got.content != want.content || got.method != want.method {
				t.Errorf("entry %q = %+v, want %+v", name, got, want)
			}
		}
	})

	t.Run("preserves empty directory entry", func(t *testing.T) {
		var buf bytes.Buffer
		if err := st.WriteZip(t.Context(), []string{"emptyDir"}, &buf, nil); err != nil {
			t.Fatalf("WriteZip() unexpected error: %v", err)
		}

		entries := readZipEntries(t, buf.Bytes())
		if _, ok := entries["emptyDir/"]; !ok {
			t.Errorf("missing emptyDir/ entry in %+v", entries)
		}
	})

	t.Run("deduplicates colliding file and directory basenames across paths", func(t *testing.T) {
		var buf bytes.Buffer
		paths := []string{"sub1/report.txt", "sub2/report.txt", "sub1/dup", "sub2/dup"}
		if err := st.WriteZip(t.Context(), paths, &buf, nil); err != nil {
			t.Fatalf("WriteZip() unexpected error: %v", err)
		}

		entries := readZipEntries(t, buf.Bytes())
		wantContents := map[string]string{
			"report.txt":     "report from sub1",
			"report (1).txt": "report from sub2",
			"dup/":           "",
			"dup/a.txt":      "dir1 file",
			"dup (1)/":       "",
			"dup (1)/b.txt":  "dir2 file",
		}

		if len(entries) != len(wantContents) {
			t.Fatalf("len(entries) = %d, want %d (%+v)", len(entries), len(wantContents), entries)
		}
		for name, wantBody := range wantContents {
			got, ok := entries[name]
			if !ok {
				t.Errorf("missing entry %q", name)
				continue
			}
			if got.content != wantBody {
				t.Errorf("entry %q content = %q, want %q", name, got.content, wantBody)
			}
		}
	})

	t.Run("validation and error cases", func(t *testing.T) {
		invalidCases := []struct {
			name    string
			paths   []string
			wantErr error
		}{
			{
				name:    "empty paths slice",
				paths:   nil,
				wantErr: fs.ErrInvalid,
			},
			{
				name:    "root directory rejected",
				paths:   []string{"."},
				wantErr: fs.ErrInvalid,
			},
			{
				name:    "missing path rejected before writing",
				paths:   []string{"README.md", "does-not-exist.txt"},
				wantErr: fs.ErrNotExist,
			},
		}

		for _, tc := range invalidCases {
			t.Run(tc.name, func(t *testing.T) {
				var buf bytes.Buffer
				err := st.WriteZip(t.Context(), tc.paths, &buf, nil)
				if !errors.Is(err, tc.wantErr) {
					t.Errorf("WriteZip(%v) error = %v, want %v", tc.paths, err, tc.wantErr)
				}
				if buf.Len() != 0 {
					t.Errorf("expected 0 bytes written on pre-validation error, got %d", buf.Len())
				}
			})
		}
	})

	t.Run("stops immediately when context is canceled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		var buf bytes.Buffer
		err := st.WriteZip(ctx, []string{"Docs"}, &buf, nil)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("WriteZip() with canceled ctx error = %v, want context.Canceled", err)
		}
	})

	t.Run("resolves archive filename via onReady callback", func(t *testing.T) {
		cases := []struct {
			name  string
			paths []string
			want  string
		}{
			{
				name:  "single file strips extension",
				paths: []string{"README.md"},
				want:  "README.zip",
			},
			{
				name:  "dotfile keeps full name",
				paths: []string{".gitignore"},
				want:  ".gitignore.zip",
			},
			{
				name:  "directory with dots keeps full name",
				paths: []string{"v1.2.0"},
				want:  "v1.2.0.zip",
			},
			{
				name:  "multiple items use MyGo.zip",
				paths: []string{"README.md", "Docs"},
				want:  "MyGo.zip",
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				var buf bytes.Buffer
				var gotName string
				err := st.WriteZip(t.Context(), tc.paths, &buf, func(filename string) {
					gotName = filename
				})
				if err != nil {
					t.Fatalf("WriteZip() unexpected error: %v", err)
				}
				if gotName != tc.want {
					t.Errorf("onReady filename = %q, want %q", gotName, tc.want)
				}
			})
		}
	})
}
