// charging-mediation: Nchf converged charging mediator (online leg). Config file shape mirrors the Helm chart's
// configmap (deploy/helm/charts/charging-mediation/values.yaml .config).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"gopkg.in/yaml.v3"

	balance "github.com/makemytechnology/mmt-studio-bss-oss/impl/bss/charging-mediation/src/balance"
	north "github.com/makemytechnology/mmt-studio-bss-oss/impl/bss/charging-mediation/src/nchf"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

type config struct {
	Nchf struct {
		Bind     string `yaml:"bind"`
		BasePath string `yaml:"basePath"`
	} `yaml:"nchf"`
	Online struct {
		DefaultQuota int64 `yaml:"defaultQuotaBytes"`
		// DefaultQuotaSeconds is the per-grant time quota for
		// voice/IMS sessions (0 = the server's 300s default).
		DefaultQuotaSeconds uint32 `yaml:"defaultQuotaSeconds"`
	} `yaml:"online"`
	Events struct {
		Tmf688URL string `yaml:"tmf688Url"`
	} `yaml:"events"`
	Observability struct {
		LogLevel    string `yaml:"logLevel"`
		LogFormat   string `yaml:"logFormat"`
		MetricsBind string `yaml:"metricsBind"`
	} `yaml:"observability"`
}

func defaults() config {
	var c config
	c.Nchf.Bind = "0.0.0.0:8080"
	c.Nchf.BasePath = "/nchf-convergedcharging/v3"
	c.Observability.LogLevel = "info"
	c.Observability.LogFormat = "json"
	c.Observability.MetricsBind = "0.0.0.0:9100"
	return c
}

func load(path string) (config, error) {
	c := defaults()
	if path == "" {
		return c, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return c, fmt.Errorf("read config: %w", err)
	}
	if err := yaml.Unmarshal(raw, &c); err != nil {
		return c, fmt.Errorf("parse config: %w", err)
	}
	return c, nil
}

func newLogger(c config) *slog.Logger {
	var level slog.Level
	if err := level.UnmarshalText([]byte(c.Observability.LogLevel)); err != nil {
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: level}
	if c.Observability.LogFormat == "text" {
		return slog.New(slog.NewTextHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, opts))
}

func run() error {
	cfgPath := flag.String("config", "", "path to config.yaml (chart configmap shape)")
	flag.Parse()

	cfg, err := load(*cfgPath)
	if err != nil {
		return err
	}
	logger := newLogger(cfg)
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	emitter := events.New(cfg.Events.Tmf688URL, "charging-mediation", 2*time.Second, logger)
	server := north.NewServer(north.Config{
		BasePath:            cfg.Nchf.BasePath,
		DefaultQuota:        cfg.Online.DefaultQuota,
		DefaultQuotaSeconds: cfg.Online.DefaultQuotaSeconds,
		Logger:              logger,
	}, balance.NewStore(), emitter)

	metricsSrv := &http.Server{Addr: cfg.Observability.MetricsBind, Handler: promhttp.Handler()}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server failed", "err", err)
		}
	}()

	httpSrv := &http.Server{Addr: cfg.Nchf.Bind, Handler: server.Router()}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
		_ = metricsSrv.Shutdown(shCtx)
	}()

	logger.Info("charging-mediation up", "bind", cfg.Nchf.Bind, "basePath", cfg.Nchf.BasePath, "tmf688", cfg.Events.Tmf688URL)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}
