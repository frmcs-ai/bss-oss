// product-ordering: TMF622 order capture. Config file shape mirrors the
// Helm chart's configmap (deploy/helm/charts/product-ordering/values.yaml).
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

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/bss/product-ordering/src/north"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/bss/product-ordering/src/south"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

type config struct {
	Tmf622 struct {
		Bind     string `yaml:"bind"`
		BasePath string `yaml:"basePath"`
	} `yaml:"tmf622"`
	Validation struct {
		ProductCatalogURL string `yaml:"productCatalogUrl"`
	} `yaml:"validation"`
	South struct {
		ServiceOrderingURL string `yaml:"serviceOrderingUrl"`
	} `yaml:"south"`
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
	c.Tmf622.Bind = "0.0.0.0:8080"
	c.Tmf622.BasePath = "/tmf-api/productOrderingManagement/v4"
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

	if cfg.Validation.ProductCatalogURL == "" || cfg.South.ServiceOrderingURL == "" {
		return errors.New("productCatalogUrl and serviceOrderingUrl are required — an order-capture without a catalog or an orchestrator is misconfigured")
	}

	emitter := events.New(cfg.Events.Tmf688URL, "product-ordering", 2*time.Second, logger)
	server := north.NewServer(north.Config{
		BasePath: cfg.Tmf622.BasePath,
		Logger:   logger,
	},
		south.NewCatalog(cfg.Validation.ProductCatalogURL, 5*time.Second),
		south.NewOrdering(cfg.South.ServiceOrderingURL, 15*time.Second),
		emitter)

	metricsSrv := &http.Server{Addr: cfg.Observability.MetricsBind, Handler: promhttp.Handler()}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server failed", "err", err)
		}
	}()

	httpSrv := &http.Server{Addr: cfg.Tmf622.Bind, Handler: server.Router()}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
		_ = metricsSrv.Shutdown(shCtx)
	}()

	logger.Info("product-ordering up", "bind", cfg.Tmf622.Bind,
		"basePath", cfg.Tmf622.BasePath, "catalog", cfg.Validation.ProductCatalogURL,
		"serviceOrdering", cfg.South.ServiceOrderingURL, "tmf688", cfg.Events.Tmf688URL)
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
