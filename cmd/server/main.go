package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"resumetitan/internal/config"
	"resumetitan/internal/db"
	"resumetitan/internal/httpx"
	"resumetitan/web"
	"syscall"
	"time"
)

func main() {
	// Listen for SIGINT (CTRL+C) and SIGTERM
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := run(ctx, stop); err != nil {
		slog.Error("server exited with error", "err", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, stop func()) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config error: %v", err)
	}

	database, err := db.Open(ctx, cfg.DatabasePath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer func() {
		if err := database.Close(); err != nil {
			slog.Error("closing database", "err", err)
		}
	}()

	if err := database.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate database: %w", err)
	}

	// Snapshot the database once at startup. A failure is logged but never
	// blocks serving; snapshots are pulled off the machine separately (E14).
	if snapshot, err := database.Backup(ctx, cfg.BackupDir, cfg.BackupKeep); err != nil {
		slog.Error("database backup failed", "err", err)
	} else {
		slog.Info("database backup written", "path", snapshot)
	}

	mux := http.NewServeMux()

	// Add endpoints for web and api
	static, err := httpx.NewStaticHandler(web.Files)
	if err != nil {
		return fmt.Errorf("static assets: %w", err)
	}
	mux.Handle("/", static)
	mux.HandleFunc("GET /api/health", httpx.HealthHandler(database))
	mux.HandleFunc("GET /api/ping", httpx.HandlePing)
	mux.HandleFunc("/api/", httpx.NotFoundHandler)

	// ---Add middleware---
	// Panic shutdown recovery
	middlewareHandler := httpx.RecoveryMiddleware(mux)
	// Body Size (1 << 20 = 1 MB)
	middlewareHandler = httpx.MaxBodySizeMiddleware(1 << 20)(middlewareHandler)
	// Logging
	middlewareHandler = httpx.LoggingMiddleware(middlewareHandler)
	// Request ID
	middlewareHandler = httpx.RequestIdMiddleware(middlewareHandler)
	// Security Headers
	middlewareHandler = httpx.SecurityHeadersMiddleware(middlewareHandler)
	// Cross origin protection
	middlewareHandler = http.NewCrossOriginProtection().Handler(middlewareHandler)

	srv := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, cfg.Port),
		Handler:           middlewareHandler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       5 * time.Second,
		WriteTimeout:      20 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	// Start server in background go-routine, not blocking signal listening
	errCh := make(chan error, 1)
	go func() {
		slog.Info("server listening", "addr", srv.Addr)
		err := srv.ListenAndServe()
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		errCh <- err
	}()

	var serveErr error
	select {
	case <-ctx.Done():
		slog.Info("shutting down gracefully")
	case serveErr = <-errCh:
		if serveErr != nil {
			slog.Error("server failed", "err", err)
		}
	}

	// Restore default signal behavior so second CTRL+C forces immediate exit
	stop()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("forced shutdown due to timeout", "err", err)
		_ = srv.Close()
		return fmt.Errorf("graceful shutdown: %w", serveErr)
	}

	slog.Info("server stopped cleanly")
	return serveErr
}
