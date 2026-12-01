// intent-oss: TMF921 north, TMF641 + TS 28.312 south, ZSM 016 loop.
// Config file shape mirrors the Helm chart's configmap
// (deploy/helm/charts/intent-oss/values.yaml .config).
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
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/loop"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/north"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/south"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/store"
)

type config struct {
	Tmf921 struct {
		Bind     string `yaml:"bind"`
		BasePath string `yaml:"basePath"`
	} `yaml:"tmf921"`
	Decomposition struct {
		ServiceOrderingURL string `yaml:"serviceOrderingUrl"`
		MnsURL             string `yaml:"mnsUrl"`
	} `yaml:"decomposition"`
	Assessment struct {
		PrometheusURL      string        `yaml:"prometheusUrl"`
		EvaluationInterval time.Duration `yaml:"evaluationInterval"`
		EscalateAfter      int           `yaml:"escalateAfterMisses"`
		Reporting          struct {
			Periodic time.Duration `yaml:"periodic"`
		} `yaml:"reporting"`
	} `yaml:"assessment"`
	Conflicts struct {
		Detection bool   `yaml:"detection"`
		Policy    string `yaml:"policy"`
	} `yaml:"conflicts"`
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
	c.Tmf921.Bind = "0.0.0.0:8080"
	c.Tmf921.BasePath = "/tmf-api/intent/v4"
	c.Assessment.EvaluationInterval = time.Minute
	c.Assessment.EscalateAfter = 3
	c.Assessment.Reporting.Periodic = 5 * time.Minute
	c.Conflicts.Detection = true
	c.Conflicts.Policy = "reject"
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

	st := store.New()
	emitter := events.New(cfg.Events.Tmf688URL, "intent-oss", 2*time.Second, logger)
	orders := south.NewServiceOrders(cfg.Decomposition.ServiceOrderingURL, 5*time.Second)
	mns := south.NewMns(cfg.Decomposition.MnsURL, 5*time.Second)

	server := north.NewServer(north.Config{
		BasePath:       cfg.Tmf921.BasePath,
		ConflictPolicy: cfg.Conflicts.Policy,
		ConflictDetect: cfg.Conflicts.Detection,
		Logger:         logger,
	}, st, orders, mns, emitter)

	if cfg.Assessment.PrometheusURL != "" {
		prom := south.NewProm(cfg.Assessment.PrometheusURL, 5*time.Second)
		l := loop.New(loop.Config{
			Interval:       cfg.Assessment.EvaluationInterval,
			ReportPeriodic: cfg.Assessment.Reporting.Periodic,
			EscalateAfter:  cfg.Assessment.EscalateAfter,
			Logger:         logger,
		}, st, prom, mns, emitter)
		go l.Run(ctx)
		logger.Info("fulfilment loop running", "interval", cfg.Assessment.EvaluationInterval)
	} else {
		logger.Warn("no prometheusUrl configured — fulfilment loop disabled")
	}

	metricsSrv := &http.Server{Addr: cfg.Observability.MetricsBind, Handler: promhttp.Handler()}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server failed", "err", err)
		}
	}()

	httpSrv := &http.Server{Addr: cfg.Tmf921.Bind, Handler: server.Router()}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
		_ = metricsSrv.Shutdown(shCtx)
	}()

	logger.Info("intent-oss up",
		"bind", cfg.Tmf921.Bind, "basePath", cfg.Tmf921.BasePath,
		"serviceOrdering", cfg.Decomposition.ServiceOrderingURL,
		"mns", cfg.Decomposition.MnsURL, "tmf688", cfg.Events.Tmf688URL)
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
