// nwdaf-client: Nnwdaf → TMF688 spine bridge (TS 29.520 consumer).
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

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/nwdaf-client/src/core"
)

type config struct {
	Core struct {
		Bind        string   `yaml:"bind"`
		NwdafURL    string   `yaml:"nwdafUrl"`
		EventIDs    []string `yaml:"eventIds"`
		CallbackURL string   `yaml:"callbackUrl"`
	} `yaml:"core"`
	Events struct {
		Tmf688URL string `yaml:"tmf688Url"`
	} `yaml:"events"`
	Observability struct {
		LogLevel    string `yaml:"logLevel"`
		LogFormat   string `yaml:"logFormat"`
		MetricsBind string `yaml:"metricsBind"`
	} `yaml:"observability"`
}

func load(path string) (config, error) {
	var c config
	c.Core.Bind = "0.0.0.0:8080"
	c.Observability.LogLevel = "info"
	c.Observability.LogFormat = "json"
	c.Observability.MetricsBind = "0.0.0.0:9100"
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

func run() error {
	cfgPath := flag.String("config", "", "path to config.yaml")
	flag.Parse()
	cfg, err := load(*cfgPath)
	if err != nil {
		return err
	}
	var level slog.Level
	_ = level.UnmarshalText([]byte(cfg.Observability.LogLevel))
	var logger *slog.Logger
	if cfg.Observability.LogFormat == "text" {
		logger = slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	} else {
		logger = slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level}))
	}
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	emitter := events.New(cfg.Events.Tmf688URL, "nwdaf-client", 2*time.Second, logger)
	if cfg.Core.NwdafURL == "" || cfg.Core.CallbackURL == "" {
		return errors.New("core.nwdafUrl and core.callbackUrl are required")
	}
	c := core.New(core.Config{NwdafURL: cfg.Core.NwdafURL, EventIDs: cfg.Core.EventIDs,
		CallbackURL: cfg.Core.CallbackURL, Logger: logger}, emitter)
	go func() {
		if err := c.Subscribe(ctx); err != nil {
			logger.Error("NWDAF subscription failed — bridge is deaf", "err", err)
		}
	}()
	handler := c.Handler()

	metricsSrv := &http.Server{Addr: cfg.Observability.MetricsBind, Handler: promhttp.Handler()}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server failed", "err", err)
		}
	}()
	httpSrv := &http.Server{Addr: cfg.Core.Bind, Handler: handler}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
		_ = metricsSrv.Shutdown(shCtx)
	}()
	logger.Info("nwdaf-client up", "bind", cfg.Core.Bind)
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
