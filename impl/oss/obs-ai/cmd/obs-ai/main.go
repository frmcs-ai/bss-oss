// obs-ai — the lean observability backend for the BSS/OSS estate. It receives
// OTLP/HTTP (JSON) traces from the impl/common/otel instrumentation, keeps a
// bounded in-memory trace store, and serves the query + deterministic-RCA API
// the portal Observability page and the AI RCA copilot consume. Zero external
// dependencies (stdlib only). OTLP-compatible, so a real OTel Collector / Tempo
// can replace it without touching the instrumented services.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	obs "github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/obs-ai/src/obs"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: logLevel()}))
	slog.SetDefault(logger)

	maxTraces := 500
	if v := os.Getenv("OBS_MAX_TRACES"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			maxTraces = n
		}
	}
	store := obs.NewStore(maxTraces)
	srv := obs.NewServer(store, logger)

	addr := ":" + env("PORT", "8080")
	httpSrv := &http.Server{Addr: addr, Handler: srv.Routes(), ReadHeaderTimeout: 10 * time.Second}

	go func() {
		logger.Info("obs-ai listening", "addr", addr, "maxTraces", maxTraces)
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server", "err", err)
			os.Exit(1)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func logLevel() slog.Level {
	switch strings.ToLower(os.Getenv("LOG_LEVEL")) {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}
