package config_test

import (
	"net/netip"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/kkssss123/mygo/internal/config"
)

var allEnvKeys = []string{
	"MYGO_ROOT_DIR", "MYGO_LOG_FILE", "MYGO_AUTH_FILE", "MYGO_SESSION_TTL",
	"MYGO_HOST", "MYGO_PORT", "MYGO_PUBLIC_URL", "MYGO_TLS_CERT",
	"MYGO_TLS_KEY", "MYGO_DEV", "MYGO_TRUSTED_PROXIES",
}

func TestLoad(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	cacheDir, err := os.UserCacheDir()
	if err != nil {
		cacheDir = os.TempDir()
	}

	tests := []struct {
		name string
		envs map[string]string
		args []string
		want config.Config
	}{
		{
			name: "defaults when neither env nor flags are set",
			envs: map[string]string{},
			args: nil,
			want: config.Config{
				RootDir:    cwd,
				LogPath:    filepath.Join(cacheDir, "mygo", "mygo.log"),
				AuthPath:   filepath.Join(cacheDir, "mygo", ".auth"),
				SessionTTL: 24 * time.Hour,
				Host:       "",
				Port:       8080,
				PublicURL:  "",
				TLSCert:    "",
				TLSKey:     "",
				Dev:        false,
			},
		},
		{
			name: "env set with absolute path returns as is",
			envs: map[string]string{
				"MYGO_ROOT_DIR":   filepath.Join(cwd, "mygo"),
				"MYGO_LOG_FILE":   filepath.Join(cwd, "mygo.log"),
				"MYGO_AUTH_FILE":  filepath.Join(cwd, ".auth"),
				"MYGO_HOST":       "127.0.0.1",
				"MYGO_PORT":       "9090",
				"MYGO_PUBLIC_URL": "https://192.168.0.10:9090",
				"MYGO_TLS_CERT":   filepath.Join(cwd, "cert.pem"),
				"MYGO_TLS_KEY":    filepath.Join(cwd, "key.pem"),
				"MYGO_DEV":        "true",
			},
			args: nil,
			want: config.Config{
				RootDir:    filepath.Join(cwd, "mygo"),
				LogPath:    filepath.Join(cwd, "mygo.log"),
				AuthPath:   filepath.Join(cwd, ".auth"),
				SessionTTL: 24 * time.Hour,
				Host:       "127.0.0.1",
				Port:       9090,
				PublicURL:  "https://192.168.0.10:9090",
				TLSCert:    filepath.Join(cwd, "cert.pem"),
				TLSKey:     filepath.Join(cwd, "key.pem"),
				Dev:        true,
			},
		},
		{
			name: "relative paths convert to absolute",
			envs: map[string]string{
				"MYGO_ROOT_DIR":  "relative/root",
				"MYGO_LOG_FILE":  "relative/log",
				"MYGO_AUTH_FILE": "relative/.auth",
				"MYGO_TLS_CERT":  "certs/cert.pem",
				"MYGO_TLS_KEY":   "certs/key.pem",
			},
			args: nil,
			want: config.Config{
				RootDir:    filepath.Join(cwd, "relative", "root"),
				LogPath:    filepath.Join(cwd, "relative", "log"),
				AuthPath:   filepath.Join(cwd, "relative", ".auth"),
				SessionTTL: 24 * time.Hour,
				Port:       8080,
				TLSCert:    filepath.Join(cwd, "certs", "cert.pem"),
				TLSKey:     filepath.Join(cwd, "certs", "key.pem"),
			},
		},
		{
			name: "CLI flags override environment variables",
			envs: map[string]string{
				"MYGO_ROOT_DIR":    "env/root",
				"MYGO_LOG_FILE":    "env/log",
				"MYGO_AUTH_FILE":   "env/.auth",
				"MYGO_SESSION_TTL": "3h",
				"MYGO_HOST":        "127.0.0.1",
				"MYGO_PORT":        "9090",
				"MYGO_PUBLIC_URL":  "http://192.168.0.10:9090",
				"MYGO_TLS_CERT":    "env/cert.pem",
				"MYGO_TLS_KEY":     "env/key.pem",
				"MYGO_DEV":         "false",
			},
			args: []string{
				"-root", "flag/root",
				"-log", "flag/log",
				"-auth", "flag/.auth",
				"-session-ttl", "1h",
				"-host", "0.0.0.0",
				"-port", "3000",
				"-public-url", "https://mygo.local:3000",
				"-tls-cert", "flag/cert.pem",
				"-tls-key", "flag/key.pem",
				"-dev",
			},
			want: config.Config{
				RootDir:    filepath.Join(cwd, "flag", "root"),
				LogPath:    filepath.Join(cwd, "flag", "log"),
				AuthPath:   filepath.Join(cwd, "flag", ".auth"),
				SessionTTL: time.Hour,
				Host:       "0.0.0.0",
				Port:       3000,
				PublicURL:  "https://mygo.local:3000",
				TLSCert:    filepath.Join(cwd, "flag", "cert.pem"),
				TLSKey:     filepath.Join(cwd, "flag", "key.pem"),
				Dev:        true,
			},
		},
		{
			name: "auth path defaults to log file directory when custom log path is set",
			envs: map[string]string{
				"MYGO_LOG_FILE": "custom/logs/mygo.log",
			},
			args: nil,
			want: config.Config{
				RootDir:    cwd,
				LogPath:    filepath.Join(cwd, "custom", "logs", "mygo.log"),
				AuthPath:   filepath.Join(cwd, "custom", "logs", ".auth"),
				SessionTTL: 24 * time.Hour,
				Port:       8080,
			},
		},
		{
			name: "trusted proxies parsed from env with whitespace and empty entries ignored",
			envs: map[string]string{
				"MYGO_TRUSTED_PROXIES": " 172.17.0.1/32 , , 172.20.0.0/16 ",
			},
			args: nil,
			want: config.Config{
				RootDir:    cwd,
				LogPath:    filepath.Join(cacheDir, "mygo", "mygo.log"),
				AuthPath:   filepath.Join(cacheDir, "mygo", ".auth"),
				SessionTTL: 24 * time.Hour,
				Port:       8080,
				TrustedProxies: []netip.Prefix{
					netip.MustParsePrefix("172.17.0.1/32"),
					netip.MustParsePrefix("172.20.0.0/16"),
				},
			},
		},
		{
			name: "trusted proxies flag overrides env",
			envs: map[string]string{
				"MYGO_TRUSTED_PROXIES": "172.17.0.1/32",
			},
			args: []string{"-trusted-proxies", "10.0.0.0/8"},
			want: config.Config{
				RootDir:    cwd,
				LogPath:    filepath.Join(cacheDir, "mygo", "mygo.log"),
				AuthPath:   filepath.Join(cacheDir, "mygo", ".auth"),
				SessionTTL: 24 * time.Hour,
				Port:       8080,
				TrustedProxies: []netip.Prefix{
					netip.MustParsePrefix("10.0.0.0/8"),
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range allEnvKeys {
				t.Setenv(k, "")
			}
			for k, v := range tt.envs {
				t.Setenv(k, v)
			}

			got, err := config.Load(tt.args)
			if err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Load() =\n  %+v\nwant\n  %+v", got, tt.want)
			}
		})
	}
}

func TestLoad_Errors(t *testing.T) {
	tests := []struct {
		name string
		envs map[string]string
		args []string
	}{
		{
			name: "invalid MYGO_PORT env",
			envs: map[string]string{"MYGO_PORT": "not-a-number"},
		},
		{
			name: "invalid MYGO_DEV env",
			envs: map[string]string{"MYGO_DEV": "not-a-bool"},
		},
		{
			name: "invalid MYGO_SESSION_TTL env",
			envs: map[string]string{"MYGO_SESSION_TTL": "not-a-duration"},
		},
		{
			name: "invalid MYGO_TRUSTED_PROXIES missing prefix length",
			envs: map[string]string{"MYGO_TRUSTED_PROXIES": "172.17.0.1"},
		},
		{
			name: "invalid trusted-proxies flag CIDR",
			args: []string{"-trusted-proxies", "172.17.0.1/32,not-a-cidr"},
		},
		{
			name: "port below range (0)",
			args: []string{"-port", "0"},
		},
		{
			name: "port above range (65536)",
			args: []string{"-port", "65536"},
		},
		{
			name: "tls-cert provided without tls-key",
			args: []string{"-tls-cert", "cert.pem"},
		},
		{
			name: "tls-key provided without tls-cert",
			args: []string{"-tls-key", "key.pem"},
		},
		{
			name: "public-url missing scheme",
			args: []string{"-public-url", "192.168.0.10:8080"},
		},
		{
			name: "public-url uses http when TLS is enabled",
			args: []string{
				"-tls-cert", "cert.pem",
				"-tls-key", "key.pem",
				"-public-url", "http://192.168.0.10:8080",
			},
		},
		{
			name: "unknown flag",
			args: []string{"-unknown-flag"},
		},
		{
			name: "zero session TTL",
			args: []string{"-session-ttl", "0s"},
		},
		{
			name: "negative session TTL",
			args: []string{"-session-ttl", "-500ms"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for _, k := range allEnvKeys {
				t.Setenv(k, "")
			}
			for k, v := range tt.envs {
				t.Setenv(k, v)
			}

			if _, err := config.Load(tt.args); err == nil {
				t.Errorf("Load() expected error, got nil")
			}
		})
	}
}

func TestLoad_PrintVersion(t *testing.T) {
	t.Run("default is false", func(t *testing.T) {
		cfg, err := config.Load([]string{})
		if err != nil {
			t.Fatalf("Load() unexpected error: %v", err)
		}
		if cfg.PrintVersion {
			t.Errorf("expected PrintVersion to be false, got true")
		}
	})

	t.Run("flag -version sets PrintVersion to true", func(t *testing.T) {
		cfg, err := config.Load([]string{"-version"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !cfg.PrintVersion {
			t.Errorf("expected PrintVersion to be true, got false")
		}
	})
}
