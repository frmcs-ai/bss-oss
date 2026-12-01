// event-management: the studio's single event spine — TMF688 publish/
// hub/replay plus the VES 7.x collector. Config file shape mirrors the
// Helm chart's configmap
// (deploy/helm/charts/event-management/values.yaml .config).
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

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/otel"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/event-management/src/north"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/event-management/src/spine"
)

type config struct {
	Tmf688 struct {
		Bind     string `yaml:"bind"`
		BasePath string `yaml:"basePath"`
	} `yaml:"tmf688"`
	Ves struct {
		Enabled      bool   `yaml:"enabled"`
		ListenerPath string `yaml:"listenerPath"`
	} `yaml:"ves"`
	Buffer struct {
		Retention time.Duration `yaml:"retention"`
		MaxEvents int           `yaml:"maxEvents"`
	} `yaml:"buffer"`
	Fanout struct {
		MaxSubscribers int `yaml:"maxSubscribers"`
		Delivery       struct {
			Timeout time.Duration `yaml:"timeout"`
			Retries int           `yaml:"retries"`
		} `yaml:"delivery"`
		ParkAfterFailures int `yaml:"parkAfterFailures"`
	} `yaml:"fanout"`
	Observability struct {
		LogLevel    string `yaml:"logLevel"`
		LogFormat   string `yaml:"logFormat"`
		MetricsBind string `yaml:"metricsBind"`
	} `yaml:"observability"`
}

func defaults() config {
	var c config
	c.Tmf688.Bind = "0.0.0.0:8080"
	c.Tmf688.BasePath = "/tmf-api/event/v4"
	c.Ves.Enabled = true
	c.Ves.ListenerPath = "/eventListener/v7"
	c.Buffer.Retention = 72 * time.Hour
	c.Buffer.MaxEvents = 1000000
	c.Fanout.MaxSubscribers = 128
	c.Fanout.Delivery.Timeout = 5 * time.Second
	c.Fanout.Delivery.Retries = 5
	c.Fanout.ParkAfterFailures = 50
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

	// OpenTelemetry: continue incoming W3C traces (so an emitted event shows as
	// a server span under the producing service) + OTLP export to obs-ai.
	tracer := otel.FromEnv("event-management", logger)
	defer tracer.Shutdown(context.Background())

	sp := spine.New(spine.Config{
		MaxEvents:         cfg.Buffer.MaxEvents,
		Retention:         cfg.Buffer.Retention,
		MaxSubscribers:    cfg.Fanout.MaxSubscribers,
		DeliveryTimeout:   cfg.Fanout.Delivery.Timeout,
		DeliveryRetries:   cfg.Fanout.Delivery.Retries,
		ParkAfterFailures: cfg.Fanout.ParkAfterFailures,
		Logger:            logger,
	})
	server, err := north.NewServer(north.Config{
		BasePath:        cfg.Tmf688.BasePath,
		VesEnabled:      cfg.Ves.Enabled,
		VesListenerPath: cfg.Ves.ListenerPath,
		Logger:          logger,
	}, sp)
	if err != nil {
		return err
	}

	metricsSrv := &http.Server{Addr: cfg.Observability.MetricsBind, Handler: promhttp.Handler()}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server failed", "err", err)
		}
	}()

	httpSrv := &http.Server{Addr: cfg.Tmf688.Bind, Handler: tracer.Middleware(server.Router())}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
		_ = metricsSrv.Shutdown(shCtx)
	}()

	logger.Info("event-management up", "bind", cfg.Tmf688.Bind,
		"basePath", cfg.Tmf688.BasePath, "ves", cfg.Ves.Enabled,
		"retention", cfg.Buffer.Retention, "maxEvents", cfg.Buffer.MaxEvents)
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
