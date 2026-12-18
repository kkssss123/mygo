package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/mdp/qrterminal/v4"

	"github.com/kkssss123/mygo/internal/auth"
	"github.com/kkssss123/mygo/internal/config"
	"github.com/kkssss123/mygo/internal/server"
	"github.com/kkssss123/mygo/internal/storage"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		log.Fatalf("server exited with error: %v", err)
	}
}

func run(args []string) error {
	if len(args) > 0 && args[0] == "reset-password" {
		cfg, err := config.Load(args[1:])
		if err != nil {
			return err
		}
		if err := auth.Reset(cfg.AuthPath); err != nil {
			return err
		}
		fmt.Printf("Password reset complete (%s).\nRestart the server and open the web UI to set a new password.\n", cfg.AuthPath)
		return nil
	}

	cfg, err := config.Load(args)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return fmt.Errorf("load configuration: %w", err)
	}
	if cfg.PrintVersion {
		fmt.Println("MyGo", config.Version)
		return nil
	}

	logger, closeLog, err := setupLogger(cfg.LogPath)
	if err != nil {
		return err
	}
	defer closeLog()

	srv, authMgr, closeRoot, err := setupServer(cfg, logger)
	if err != nil {
		return err
	}
	defer closeRoot()

	return serveAndWait(cfg, logger, srv, authMgr)
}

func setupLogger(logPath string) (*slog.Logger, func() error, error) {
	if err := os.MkdirAll(filepath.Dir(logPath), 0755); err != nil {
		return nil, nil, fmt.Errorf("create log directory: %w", err)
	}

	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to open log file: %w", err)
	}

	return server.NewLogger(os.Stdout, logFile), logFile.Close, nil
}

func setupServer(cfg config.Config, logger *slog.Logger) (*http.Server, *auth.Manager, func() error, error) {
	authMgr, err := auth.Load(cfg.AuthPath, cfg.SessionTTL)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("load auth: %w", err)
	}

	root, err := os.OpenRoot(cfg.RootDir)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("open %q: %w", cfg.RootDir, err)
	}

	st := storage.New(root.FS())
	app := server.New(st, authMgr, logger, cfg.Dev, cfg.TrustedProxies)
	if cfg.Dev {
		logger.Warn("Running in DEV mode: serving static files from internal/server/static")
	}

	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
		Handler:           app.Handler(),
		ReadTimeout:       15 * time.Second,
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      0,
		IdleTimeout:       60 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	return srv, authMgr, root.Close, nil
}

type deadlineListener struct {
	net.Listener
	writeTimeout time.Duration
}

func (l *deadlineListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return &deadlineConn{
		Conn:         c,
		writeTimeout: l.writeTimeout,
	}, nil
}

type deadlineConn struct {
	net.Conn
	writeTimeout time.Duration
}

func (c *deadlineConn) Write(b []byte) (int, error) {
	if c.writeTimeout > 0 {
		_ = c.SetWriteDeadline(time.Now().Add(c.writeTimeout))
	}
	return c.Conn.Write(b)
}

func serveAndWait(cfg config.Config, logger *slog.Logger, srv *http.Server, authMgr *auth.Manager) error {
	lc := net.ListenConfig{
		KeepAlive: 30 * time.Second,
	}
	rawLn, err := lc.Listen(context.Background(), "tcp", srv.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", srv.Addr, err)
	}

	ln := &deadlineListener{
		Listener:     rawLn,
		writeTimeout: 2 * time.Minute,
	}

	logger.Info("Server started",
		"version", config.Version,
		"addr", srv.Addr,
		"log_file", cfg.LogPath,
	)
	printURL(cfg, srv.Addr, authMgr)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serverErr := make(chan error, 1)
	go func() {
		var err error
		if cfg.TLSCert != "" {
			err = srv.ServeTLS(ln, cfg.TLSCert, cfg.TLSKey)
		} else {
			err = srv.Serve(ln)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return fmt.Errorf("server error: %w", err)
	case <-ctx.Done():
		stop()
		logger.Info("Shutting down... (press Ctrl+C again to force quit)")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("server shutdown: %w", err)
	}

	logger.Info("Server stopped successfully")
	return nil
}

func printURL(cfg config.Config, addr string, authMgr *auth.Manager) {
	urls := resolveAccessURLs(cfg)

	authStatus := "disabled"
	if authMgr != nil {
		if authMgr.IsInitialized() {
			authStatus = fmt.Sprintf("enabled (initialized, session TTL: %s)", cfg.SessionTTL)
		} else {
			authStatus = "enabled (setup required — open browser to set password)"
		}
	}

	fmt.Printf("\n  MyGo %s\n", config.Version)
	fmt.Printf("  Listen:  %s\n", addr)
	fmt.Printf("  Log:     %s\n", cfg.LogPath)
	fmt.Printf("  Auth:    %s\n", authStatus)
	fmt.Printf("\n  Local:   %s\n", urls[0])
	for _, u := range urls[1:] {
		fmt.Printf("  Network: %s\n", u)
	}
	fmt.Println()

	qrCfg := qrterminal.Config{
		Level:      qrterminal.L,
		HalfBlocks: true,
		Writer:     os.Stdout,
		QuietZone:  1,
	}
	qrterminal.GenerateWithConfig(urls[0], qrCfg)
	if len(urls) > 1 {
		fmt.Println("  If the QR code doesn't connect, try the Network URL(s) listed above.")
	} else {
		fmt.Println("  If it doesn't connect, check your network, firewall, or -host / -public-url flags (env vars).")
	}
	fmt.Println()
}

func resolveAccessURLs(cfg config.Config) []string {
	if cfg.PublicURL != "" {
		return []string{cfg.PublicURL}
	}

	port := strconv.Itoa(cfg.Port)
	scheme := "http"
	if cfg.TLSCert != "" {
		scheme = "https"
	}

	if cfg.Host != "" && cfg.Host != "0.0.0.0" && cfg.Host != "::" {
		return []string{fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(cfg.Host, port))}
	}

	ips := findLocalIPv4()
	if len(ips) == 0 {
		return []string{fmt.Sprintf("%s://%s", scheme, net.JoinHostPort("localhost", port))}
	}

	urls := make([]string, 0, len(ips))
	for _, ip := range ips {
		urls = append(urls, fmt.Sprintf("%s://%s", scheme, net.JoinHostPort(ip, port)))
	}
	return urls
}

func findLocalIPv4() []string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}

	var primary, secondary []string
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagRunning == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}

		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}

			ipv4 := ipNet.IP.To4()
			if ipv4 == nil || !ipv4.IsPrivate() {
				continue
			}

			if ipv4[0] == 192 || ipv4[0] == 10 {
				primary = append(primary, ipv4.String())
			} else {
				secondary = append(secondary, ipv4.String())
			}
		}
	}

	return append(primary, secondary...)
}
