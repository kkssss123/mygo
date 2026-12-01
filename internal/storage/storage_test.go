package storage_test

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"testing/fstest"
	"time"

	"mygo/internal/storage"
	"mygo/internal/testutil"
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
