// mns-northbound: TS 28.532-flavoured MnS producer — Provisioning MnS
// (MOI registry) + Fault MnS (alarms) with TMF688 fan-out. Config file
// shape mirrors the Helm chart's configmap
// (deploy/helm/charts/mns-northbound/values.yaml .config).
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
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/otel"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/mns-northbound/src/fault"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/mns-northbound/src/north"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/mns-northbound/src/nrm"
)

type config struct {
	Mns struct {
		Bind     string `yaml:"bind"`
		BasePath string `yaml:"basePath"`
		Services struct {
			Provisioning struct {
				Enabled bool `yaml:"enabled"`
			} `yaml:"provisioning"`
			Fault struct {
				Enabled bool `yaml:"enabled"`
			} `yaml:"fault"`
			Performance struct {
				Enabled bool `yaml:"enabled"`
			} `yaml:"performance"`
		} `yaml:"services"`
	} `yaml:"mns"`
	Fault struct {
		Cache struct {
			MaxEvents int `yaml:"maxEvents"`
		} `yaml:"cache"`
		Notification struct {
			MaxSubscribers int `yaml:"maxSubscribers"`
		} `yaml:"notification"`
		Tmf688URL string `yaml:"tmf688Url"`
	} `yaml:"fault"`
	Observability struct {
		LogLevel    string `yaml:"logLevel"`
		LogFormat   string `yaml:"logFormat"`
		MetricsBind string `yaml:"metricsBind"`
	} `yaml:"observability"`
}

func defaults() config {
	var c config
	c.Mns.Bind = "0.0.0.0:8080"
	c.Mns.BasePath = "/3GPPManagement"
	c.Mns.Services.Provisioning.Enabled = true
	c.Mns.Services.Fault.Enabled = true
	c.Mns.Services.Performance.Enabled = true // mounted as 501
	c.Fault.Cache.MaxEvents = 100000
	c.Fault.Notification.MaxSubscribers = 64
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

	// OpenTelemetry: server-side trace continuation + OTLP export to obs-ai.
	tracer := otel.FromEnv("mns-northbound", logger)
	defer tracer.Shutdown(context.Background())

	emitter := events.New(cfg.Fault.Tmf688URL, "mns-northbound", 2*time.Second, logger)
	moi := nrm.NewStore()
	alarms := fault.New(fault.Config{
		MaxAlarms:      cfg.Fault.Cache.MaxEvents,
		MaxSubscribers: cfg.Fault.Notification.MaxSubscribers,
		Logger:         logger,
	}, emitter)

	server := north.NewServer(north.Config{
		BasePath:     cfg.Mns.BasePath,
		Provisioning: cfg.Mns.Services.Provisioning.Enabled,
		Fault:        cfg.Mns.Services.Fault.Enabled,
		Performance:  cfg.Mns.Services.Performance.Enabled,
		Logger:       logger,
	}, moi, alarms, emitter)
	if cfg.Mns.Services.Performance.Enabled {
		logger.Warn("Performance MnS mounted as 501 — metrics flow through the exporters pipeline")
	}

	metricsSrv := &http.Server{Addr: cfg.Observability.MetricsBind, Handler: promhttp.Handler()}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server failed", "err", err)
		}
	}()

	httpSrv := &http.Server{Addr: cfg.Mns.Bind, Handler: tracer.Middleware(server.Router())}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
		_ = metricsSrv.Shutdown(shCtx)
	}()

	logger.Info("mns-northbound up", "bind", cfg.Mns.Bind, "basePath", cfg.Mns.BasePath,
		"provisioning", cfg.Mns.Services.Provisioning.Enabled,
		"fault", cfg.Mns.Services.Fault.Enabled, "tmf688", cfg.Fault.Tmf688URL)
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
