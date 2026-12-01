// provisioning-gateway: TMF664 north, Nudr south, drift reconciler.
// Config file shape mirrors the Helm chart's configmap
// (deploy/helm/charts/provisioning-gateway/values.yaml .config).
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
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/north"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/reconciler"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/south"
)

type config struct {
	North struct {
		Bind   string `yaml:"bind"`
		Tmf664 struct {
			BasePath    string `yaml:"basePath"`
			Idempotency struct {
				Enabled bool   `yaml:"enabled"`
				Header  string `yaml:"header"`
			} `yaml:"idempotency"`
		} `yaml:"tmf664"`
	} `yaml:"north"`
	South struct {
		Nudr struct {
			URL     string        `yaml:"url"`
			Timeout time.Duration `yaml:"timeout"`
		} `yaml:"nudr"`
		// Hss is the IMS core's HSS provisioning endpoint (its
		// probe/admin bind). Empty = no IMS core in this deployment;
		// activations carrying an `ims` characteristic are refused.
		Hss struct {
			URL     string        `yaml:"url"`
			Timeout time.Duration `yaml:"timeout"`
		} `yaml:"hss"`
	} `yaml:"south"`
	Reconciler struct {
		Enabled  bool          `yaml:"enabled"`
		Interval time.Duration `yaml:"interval"`
	} `yaml:"reconciler"`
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
	c.North.Bind = "0.0.0.0:8080"
	c.North.Tmf664.BasePath = "/tmf-api/resourceFunctionActivation/v4"
	c.North.Tmf664.Idempotency.Enabled = true
	c.North.Tmf664.Idempotency.Header = "Idempotency-Key"
	c.South.Nudr.URL = "http://udr.5gc.svc.cluster.local:8080"
	c.South.Nudr.Timeout = 3 * time.Second
	c.South.Hss.URL = "" // no IMS core unless the chart says so
	c.South.Hss.Timeout = 3 * time.Second
	c.Reconciler.Enabled = true
	c.Reconciler.Interval = 5 * time.Minute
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

	// OpenTelemetry: W3C trace-context propagation + OTLP/HTTP export to obs-ai
	// (env OTEL_EXPORTER_OTLP_ENDPOINT / OTEL_SERVICE_NAME). A no-op when unset.
	tracer := otel.FromEnv("provisioning-gateway", logger)
	defer tracer.Shutdown(context.Background())

	nudr, err := south.New(south.Config{
		Endpoint:       cfg.South.Nudr.URL,
		RequestTimeout: cfg.South.Nudr.Timeout,
		DialTimeout:    cfg.South.Nudr.Timeout,
		Logger:         logger,
		Wrap:           tracer.RoundTripper, // UDR calls become CLIENT spans
	})
	if err != nil {
		return err
	}
	if err := nudr.Start(ctx); err != nil {
		// The core being down degrades activations; it must not kill the
		// gateway (TMF664 clients get clean 5xx instead of no listener).
		logger.Error("nudr client start failed — activations will fail until the UDR is reachable", "err", err)
	}
	defer func() { _ = nudr.Stop(context.Background()) }()

	// South side = the Nudr writer chained with the optional IMS HSS
	// writer (src/south/chain.go — ordering note there).
	chain := &south.Chain{Nudr: nudr}
	if cfg.South.Hss.URL != "" {
		hss, err := south.NewHss(south.HssConfig{
			Endpoint:       cfg.South.Hss.URL,
			RequestTimeout: cfg.South.Hss.Timeout,
			Logger:         logger,
			Wrap:           tracer.RoundTripper,
		})
		if err != nil {
			return err
		}
		chain.Hss = hss
	}

	emitter := events.New(cfg.Events.Tmf688URL, "provisioning-gateway", 2*time.Second, logger).WithTracer(tracer)
	store := north.NewStore()

	idemHeader := ""
	if cfg.North.Tmf664.Idempotency.Enabled {
		idemHeader = cfg.North.Tmf664.Idempotency.Header
	}
	server := north.NewServer(north.Config{
		BasePath:       cfg.North.Tmf664.BasePath,
		IdempotencyKey: idemHeader,
		Logger:         logger,
	}, store, chain, emitter)

	if cfg.Reconciler.Enabled {
		rec := reconciler.New(reconciler.Config{
			Interval: cfg.Reconciler.Interval,
			Logger:   logger,
		}, store, nudr, emitter)
		go rec.Run(ctx)
		logger.Info("reconciler running", "interval", cfg.Reconciler.Interval)
	}

	metricsSrv := &http.Server{Addr: cfg.Observability.MetricsBind, Handler: promhttp.Handler()}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server failed", "err", err)
		}
	}()

	httpSrv := &http.Server{Addr: cfg.North.Bind, Handler: tracer.Middleware(server.Router())}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
		_ = metricsSrv.Shutdown(shCtx)
	}()

	logger.Info("provisioning-gateway up",
		"bind", cfg.North.Bind, "basePath", cfg.North.Tmf664.BasePath,
		"nudr", cfg.South.Nudr.URL, "hss", cfg.South.Hss.URL, "tmf688", cfg.Events.Tmf688URL)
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
