// closed-loop-runtime: the assurance triage loop — subscribes to the
// TMF688 spine and raises TMF724 incidents per its rules (ZSM 009-2
// pattern, L2 authority; see closed-loop/loop-def.yaml).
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

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/closed-loop-runtime/src/loop"
)

type config struct {
	Loop struct {
		Bind        string      `yaml:"bind"`
		SpineURL    string      `yaml:"spineUrl"`
		IncidentURL string      `yaml:"incidentUrl"`
		CallbackURL string      `yaml:"callbackUrl"`
		Rules       []loop.Rule `yaml:"rules"`
	} `yaml:"loop"`
	Observability struct {
		LogLevel    string `yaml:"logLevel"`
		LogFormat   string `yaml:"logFormat"`
		MetricsBind string `yaml:"metricsBind"`
	} `yaml:"observability"`
}

func defaults() config {
	var c config
	c.Loop.Bind = "0.0.0.0:8080"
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

	if cfg.Loop.SpineURL == "" || cfg.Loop.IncidentURL == "" || cfg.Loop.CallbackURL == "" {
		return errors.New("loop.spineUrl, loop.incidentUrl and loop.callbackUrl are required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	rt := loop.New(loop.Config{
		SpineURL:    cfg.Loop.SpineURL,
		IncidentURL: cfg.Loop.IncidentURL,
		CallbackURL: cfg.Loop.CallbackURL,
		Rules:       cfg.Loop.Rules,
		Logger:      logger,
	})

	metricsSrv := &http.Server{Addr: cfg.Observability.MetricsBind, Handler: promhttp.Handler()}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server failed", "err", err)
		}
	}()

	httpSrv := &http.Server{Addr: cfg.Loop.Bind, Handler: rt.Handler()}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
		_ = metricsSrv.Shutdown(shCtx)
	}()
	go func() {
		if err := rt.Subscribe(ctx); err != nil {
			logger.Error("spine subscription failed — loop is deaf", "err", err)
		}
	}()

	logger.Info("closed-loop-runtime up", "bind", cfg.Loop.Bind,
		"spine", cfg.Loop.SpineURL, "incidents", cfg.Loop.IncidentURL)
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
