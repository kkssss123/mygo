package config

import (
	"errors"
	"flag"
	"fmt"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var Version = "dev"

type Config struct {
	RootDir        string
	LogPath        string
	AuthPath       string
	SessionTTL     time.Duration
	Host           string
	Port           int
	PublicURL      string
	TLSCert        string
	TLSKey         string
	TrustedProxies []netip.Prefix
	Dev            bool
	PrintVersion   bool
}

func Load(args []string) (Config, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return Config{}, err
	}

	ttl := 24 * time.Hour
	if v := os.Getenv("MYGO_SESSION_TTL"); v != "" {
		ttl, err = time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid MYGO_SESSION_TTL: %w", err)
		}
	}

	port := 8080
	if v := os.Getenv("MYGO_PORT"); v != "" {
		port, err = strconv.Atoi(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid MYGO_PORT: %w", err)
		}
	}

	dev := false
	if v := os.Getenv("MYGO_DEV"); v != "" {
		dev, err = strconv.ParseBool(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid MYGO_DEV: %w", err)
		}
	}

	var cfg Config
	fs := flag.NewFlagSet("MyGo", flag.ContinueOnError)
	fs.StringVar(&cfg.RootDir, "root", os.Getenv("MYGO_ROOT_DIR"), "root directory (env: MYGO_ROOT_DIR)")
	fs.StringVar(&cfg.LogPath, "log", os.Getenv("MYGO_LOG_FILE"), "log file path (env: MYGO_LOG_FILE)")
	fs.StringVar(&cfg.AuthPath, "auth", os.Getenv("MYGO_AUTH_FILE"), "auth file path (env: MYGO_AUTH_FILE)")
	fs.DurationVar(&cfg.SessionTTL, "session-ttl", ttl, "session TTL (e.g. 1h30m, 72h) (env: MYGO_SESSION_TTL)")
	fs.StringVar(&cfg.Host, "host", os.Getenv("MYGO_HOST"), "bind host (env: MYGO_HOST)")
	fs.IntVar(&cfg.Port, "port", port, "server port (env: MYGO_PORT)")
	fs.StringVar(&cfg.PublicURL, "public-url", os.Getenv("MYGO_PUBLIC_URL"), "public URL for QR/console (env: MYGO_PUBLIC_URL)")
	fs.StringVar(&cfg.TLSCert, "tls-cert", os.Getenv("MYGO_TLS_CERT"), "TLS cert path (env: MYGO_TLS_CERT)")
	fs.StringVar(&cfg.TLSKey, "tls-key", os.Getenv("MYGO_TLS_KEY"), "TLS key path (env: MYGO_TLS_KEY)")
	fs.BoolVar(&cfg.Dev, "dev", dev, "enable dev mode (env: MYGO_DEV)")
	fs.BoolVar(&cfg.PrintVersion, "version", false, "print build version")

	var rawTrustedProxies string
	fs.StringVar(&rawTrustedProxies, "trusted-proxies", os.Getenv("MYGO_TRUSTED_PROXIES"), "comma-separated trusted proxy CIDRs (e.g. 172.17.0.1/32,172.20.0.0/16) (env: MYGO_TRUSTED_PROXIES)")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	if !filepath.IsAbs(cfg.RootDir) {
		cfg.RootDir = filepath.Join(cwd, cfg.RootDir)
	}
	if cfg.TLSCert != "" && !filepath.IsAbs(cfg.TLSCert) {
		cfg.TLSCert = filepath.Join(cwd, cfg.TLSCert)
	}
	if cfg.TLSKey != "" && !filepath.IsAbs(cfg.TLSKey) {
		cfg.TLSKey = filepath.Join(cwd, cfg.TLSKey)
	}

	if cfg.LogPath == "" {
		cacheDir, err := os.UserCacheDir()
		if err != nil {
			cacheDir = os.TempDir()
		}
		cfg.LogPath = filepath.Join(cacheDir, "mygo", "mygo.log")
	} else if !filepath.IsAbs(cfg.LogPath) {
		cfg.LogPath = filepath.Join(cwd, cfg.LogPath)
	}

	if cfg.AuthPath == "" {
		cfg.AuthPath = filepath.Join(filepath.Dir(cfg.LogPath), ".auth")
	} else if !filepath.IsAbs(cfg.AuthPath) {
		cfg.AuthPath = filepath.Join(cwd, cfg.AuthPath)
	}

	if cfg.SessionTTL <= 0 {
		return Config{}, errors.New("session-ttl must be positive")
	}

	if cfg.Port < 1 || cfg.Port > 65535 {
		return Config{}, fmt.Errorf("invalid port: %d", cfg.Port)
	}

	if (cfg.TLSCert == "") != (cfg.TLSKey == "") {
		return Config{}, errors.New("both tls-cert and tls-key must be empty or provided")
	}

	if cfg.PublicURL != "" {
		u, err := url.Parse(cfg.PublicURL)
		if err != nil || u.Scheme == "" || u.Host == "" {
			return Config{}, fmt.Errorf("invalid public-url %q: must include scheme and host (e.g. http://192.168.0.1:8080)", cfg.PublicURL)
		}
		if cfg.TLSCert != "" && u.Scheme != "https" {
			return Config{}, errors.New("public-url must use https scheme when TLS is enabled")
		}
	}

	if rawTrustedProxies != "" {
		for s := range strings.SplitSeq(rawTrustedProxies, ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			p, err := netip.ParsePrefix(s)
			if err != nil {
				return Config{}, fmt.Errorf("invalid trusted-proxies CIDR %q: %w", s, err)
			}
			cfg.TrustedProxies = append(cfg.TrustedProxies, p)
		}
	}

	return cfg, nil
}
