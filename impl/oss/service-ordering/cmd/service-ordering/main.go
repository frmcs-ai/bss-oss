// service-ordering: TMF641 orchestrator — inline decomposition,
// TMF664 activation via provisioning-gateway, compensation, TMF638
// inventory records. Config file shape mirrors the Helm chart's
// configmap (deploy/helm/charts/service-ordering/values.yaml .config).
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
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/service-ordering/src/north"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/service-ordering/src/south"
)

type config struct {
	Tmf641 struct {
		Bind     string `yaml:"bind"`
		BasePath string `yaml:"basePath"`
	} `yaml:"tmf641"`
	South struct {
		ProvisioningGatewayURL string `yaml:"provisioningGatewayUrl"`
	} `yaml:"south"`
	Decomposition struct {
		CatalogURL string `yaml:"catalogUrl"`
	} `yaml:"decomposition"`
	Inventory struct {
		ServiceInventoryURL string `yaml:"serviceInventoryUrl"`
	} `yaml:"inventory"`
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
	c.Tmf641.Bind = "0.0.0.0:8080"
	c.Tmf641.BasePath = "/tmf-api/serviceOrdering/v4"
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

	emitter := events.New(cfg.Events.Tmf688URL, "service-ordering", 2*time.Second, logger)
	activator := south.NewActivation(cfg.South.ProvisioningGatewayURL, 10*time.Second)
	inventory := south.NewInventory(cfg.Inventory.ServiceInventoryURL, 5*time.Second)
	if !inventory.Enabled() {
		logger.Warn("no serviceInventoryUrl configured — outcomes are log-only")
	}

	catalog := south.NewCatalog(cfg.Decomposition.CatalogURL, 5*time.Second)
	if !catalog.Enabled() {
		logger.Warn("no catalogUrl configured — inline decomposition, no spec validation")
	}
	server := north.NewServer(north.Config{
		BasePath: cfg.Tmf641.BasePath,
		Logger:   logger,
	}, activator, inventory, catalog, emitter)

	metricsSrv := &http.Server{Addr: cfg.Observability.MetricsBind, Handler: promhttp.Handler()}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server failed", "err", err)
		}
	}()

	httpSrv := &http.Server{Addr: cfg.Tmf641.Bind, Handler: server.Router()}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
		_ = metricsSrv.Shutdown(shCtx)
	}()

	logger.Info("service-ordering up", "bind", cfg.Tmf641.Bind,
		"basePath", cfg.Tmf641.BasePath, "pgw", cfg.South.ProvisioningGatewayURL,
		"inventory", cfg.Inventory.ServiceInventoryURL, "tmf688", cfg.Events.Tmf688URL)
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
