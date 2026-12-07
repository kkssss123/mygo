package main

import (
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
