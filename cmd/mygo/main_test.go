package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kkssss123/mygo/internal/config"
)

func TestResolveAccessURLs(t *testing.T) {
	tests := []struct {
		name string
		cfg  config.Config
		want []string
	}{
		{
			name: "public-url takes highest priority",
			cfg: config.Config{
				Host:      "127.0.0.1",
				Port:      8080,
				PublicURL: "https://mygo.tailnet.ts.net",
			},
			want: []string{"https://mygo.tailnet.ts.net"},
		},
		{
			name: "specific HTTP host",
			cfg: config.Config{
				Host: "127.0.0.1",
				Port: 1839,
			},
			want: []string{"http://127.0.0.1:1839"},
		},
		{
			name: "specific HTTPS host when TLSCert is set",
			cfg: config.Config{
				Host:    "192.168.0.10",
				Port:    8443,
				TLSCert: "cert.pem",
			},
			want: []string{"https://192.168.0.10:8443"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveAccessURLs(tt.cfg)
			if len(got) != len(tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("got[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestResolveAccessURLs_WildcardHost(t *testing.T) {
	got := resolveAccessURLs(config.Config{Host: "0.0.0.0", Port: 8080})
	if len(got) == 0 {
		t.Fatal("expected at least one fallback URL, got none")
	}
	if !strings.HasPrefix(got[0], "http://") || !strings.HasSuffix(got[0], ":8080") {
		t.Errorf("unexpected wildcard URL format: %q", got[0])
	}
}

func TestRun_InvalidRootAndHelp(t *testing.T) {
	if err := run([]string{"-h"}); err != nil {
		t.Errorf("expected nil error on -h, got %v", err)
	}

	missingDir := filepath.Join(t.TempDir(), "does-not-exist")
	logPath := filepath.Join(t.TempDir(), "test.log")
	err := run([]string{"-root", missingDir, "-log", logPath})
	if err == nil {
		t.Fatal("expected error when root directory does not exist, got nil")
	}
}

func TestRun_VersionFlag(t *testing.T) {
	org := config.Version
	config.Version = "v1.1.1-test"
	t.Cleanup(func() {
		config.Version = org
	})

	if err := run([]string{"-version"}); err != nil {
		t.Fatalf("expected nil error for -version flag, got: %v", err)
	}
}

func TestRun_ResetPassword(t *testing.T) {
	t.Run("removes auth file specified by -auth flag", func(t *testing.T) {
		authPath := filepath.Join(t.TempDir(), ".auth")
		if err := os.WriteFile(authPath, []byte("$2a$10$dummyhashvalue"), 0600); err != nil {
			t.Fatalf("failed to write dummy auth file: %v", err)
		}

		if err := run([]string{"reset-password", "-auth", authPath}); err != nil {
			t.Fatalf("run(reset-password) failed: %v", err)
		}
		if _, err := os.Stat(authPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected auth file to be removed, stat err = %v", err)
		}
	})

	t.Run("derives default .auth path from -log flag", func(t *testing.T) {
		dir := t.TempDir()
		logPath := filepath.Join(dir, "mygo.log")
		authPath := filepath.Join(dir, ".auth")
		if err := os.WriteFile(authPath, []byte("$2a$10$dummyhashvalue"), 0600); err != nil {
			t.Fatalf("failed to write dummy auth file: %v", err)
		}

		if err := run([]string{"reset-password", "-log", logPath}); err != nil {
			t.Fatalf("run(reset-password -log) failed: %v", err)
		}
		if _, err := os.Stat(authPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected derived auth file to be removed, stat err = %v", err)
		}
	})

	t.Run("uses MYGO_AUTH_FILE environment variable", func(t *testing.T) {
		authPath := filepath.Join(t.TempDir(), "env.auth")
		if err := os.WriteFile(authPath, []byte("$2a$10$dummyhashvalue"), 0600); err != nil {
			t.Fatalf("failed to write dummy auth file: %v", err)
		}
		t.Setenv("MYGO_AUTH_FILE", authPath)

		if err := run([]string{"reset-password"}); err != nil {
			t.Fatalf("run(reset-password) with env failed: %v", err)
		}
		if _, err := os.Stat(authPath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected env auth file to be removed, stat err = %v", err)
		}
	})

	t.Run("succeeds when auth file does not exist", func(t *testing.T) {
		authPath := filepath.Join(t.TempDir(), "nonexistent.auth")
		if err := run([]string{"reset-password", "-auth", authPath}); err != nil {
			t.Errorf("expected nil error when auth file is missing, got: %v", err)
		}
	})

	t.Run("returns error on invalid flag", func(t *testing.T) {
		if err := run([]string{"reset-password", "-unknown-flag"}); err == nil {
			t.Error("expected error on unknown flag, got nil")
		}
	})
}
