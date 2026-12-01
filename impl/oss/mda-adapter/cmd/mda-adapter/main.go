// mda-adapter: TS 28.104-flavoured MDA reports from Prometheus onto the spine.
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
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/mda-adapter/src/anomaly"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/mda-adapter/src/core"
)

type config struct {
	Core struct {
		Bind          string            `yaml:"bind"`
		PrometheusURL string            `yaml:"prometheusUrl"`
		Interval      time.Duration     `yaml:"interval"`
		Capabilities  []core.Capability `yaml:"capabilities"`
	} `yaml:"core"`
	// Anomaly is the WS2 Tier A detector (seasonal baseline + robust
	// z-score → FaultMnS alarms).
	Anomaly struct {
		MnSURL         string                 `yaml:"mnsUrl"`
		SampleInterval time.Duration          `yaml:"sampleInterval"`
		Detector       anomaly.DetectorConfig `yaml:"detector"`
		Queries        []anomaly.Query        `yaml:"queries"`
	} `yaml:"anomaly"`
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
	if path != "" {
		raw, err := os.ReadFile(path)
		if err != nil {
			return c, fmt.Errorf("read config: %w", err)
		}
		if err := yaml.Unmarshal(raw, &c); err != nil {
			return c, fmt.Errorf("parse config: %w", err)
		}
	}
	// Env-based defaults, sibling convention (obs-ai style): the
	// config file wins, env fills the gaps.
	if c.Core.PrometheusURL == "" {
		c.Core.PrometheusURL = os.Getenv("PROM_URL")
	}
	if c.Anomaly.MnSURL == "" {
		c.Anomaly.MnSURL = os.Getenv("MNS_URL")
	}
	if c.Anomaly.SampleInterval <= 0 {
		if raw := os.Getenv("MDA_SAMPLE_INTERVAL"); raw != "" {
			if d, err := time.ParseDuration(raw); err == nil {
				c.Anomaly.SampleInterval = d
			}
		}
	}
	if c.Events.Tmf688URL == "" {
		c.Events.Tmf688URL = os.Getenv("TMF688_URL")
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

	emitter := events.New(cfg.Events.Tmf688URL, "mda-adapter", 2*time.Second, logger)
	if cfg.Core.PrometheusURL == "" {
		return errors.New("core.prometheusUrl is required")
	}
	a := core.New(core.Config{PrometheusURL: cfg.Core.PrometheusURL, Interval: cfg.Core.Interval,
		Capabilities: cfg.Core.Capabilities, Logger: logger}, emitter)
	go a.Run(ctx)

	// WS2 Tier A anomaly detection: same Prometheus, MnS alarms out.
	poller := anomaly.NewPoller(anomaly.PollerConfig{
		PromURL:  cfg.Core.PrometheusURL,
		MnSURL:   cfg.Anomaly.MnSURL,
		Interval: cfg.Anomaly.SampleInterval,
		Queries:  cfg.Anomaly.Queries,
		Detector: cfg.Anomaly.Detector,
		Logger:   logger,
	})
	go poller.Run(ctx)

	mux := http.NewServeMux()
	mux.Handle("/", a.Handler())
	poller.Register(mux)
	handler := http.Handler(mux)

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
	logger.Info("mda-adapter up", "bind", cfg.Core.Bind)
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
