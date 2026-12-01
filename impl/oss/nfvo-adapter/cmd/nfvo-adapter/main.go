// nfvo-adapter: K8s-native NFVO adapter — exposes NF (network function)
// lifecycle over the Kubernetes apps/v1 API + the Argo CD Application
// API under /nfvo/v1, for the portal deploy GUI to consume. Config file
// shape mirrors the Helm chart's configmap
// (deploy/helm/charts/nfvo-adapter/values.yaml .config).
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
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/nfvo-adapter/src/argo"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/nfvo-adapter/src/k8s"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/nfvo-adapter/src/north"
)

type config struct {
	Nfvo struct {
		Bind              string   `yaml:"bind"`
		BasePath          string   `yaml:"basePath"`
		Namespaces        []string `yaml:"namespaces"`
		NFLabelSelector   string   `yaml:"nfLabelSelector"`
		NFTypeLabel       string   `yaml:"nfTypeLabel"`
		ArgoInstanceLabel string   `yaml:"argoInstanceLabel"`
	} `yaml:"nfvo"`
	Kubernetes struct {
		APIServer          string `yaml:"apiServer"`
		TokenFile          string `yaml:"tokenFile"`
		CAFile             string `yaml:"caFile"`
		InsecureSkipVerify bool   `yaml:"insecureSkipVerify"`
	} `yaml:"kubernetes"`
	Argocd struct {
		Enabled            bool   `yaml:"enabled"`
		APIServer          string `yaml:"apiServer"`
		TokenFile          string `yaml:"tokenFile"`
		InsecureSkipVerify bool   `yaml:"insecureSkipVerify"`
	} `yaml:"argocd"`
	Observability struct {
		LogLevel    string `yaml:"logLevel"`
		LogFormat   string `yaml:"logFormat"`
		MetricsBind string `yaml:"metricsBind"`
	} `yaml:"observability"`
	Events struct {
		Tmf688URL string `yaml:"tmf688Url"`
	} `yaml:"events"`
}

func defaults() config {
	var c config
	c.Nfvo.Bind = "0.0.0.0:8080"
	c.Nfvo.BasePath = "/nfvo/v1"
	c.Nfvo.Namespaces = []string{"5gc"}
	c.Nfvo.NFLabelSelector = "mmt.studio/nf"
	c.Nfvo.NFTypeLabel = "app"
	c.Nfvo.ArgoInstanceLabel = "argocd.argoproj.io/instance"
	c.Kubernetes.APIServer = "https://kubernetes.default.svc"
	c.Kubernetes.TokenFile = "/var/run/secrets/kubernetes.io/serviceaccount/token"
	c.Kubernetes.CAFile = "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
	c.Argocd.Enabled = true
	c.Argocd.APIServer = "https://argocd-server.argocd.svc.cluster.local"
	c.Argocd.TokenFile = "/var/run/secrets/argocd/token"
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

	emitter := events.New(cfg.Events.Tmf688URL, "nfvo-adapter", 2*time.Second, logger)

	// Build the K8s client — degrade (log) rather than crash if in-cluster
	// config is unreadable; the API calls will surface errors per-request.
	kube, err := k8s.New(k8s.Config{
		APIServer:          cfg.Kubernetes.APIServer,
		TokenFile:          cfg.Kubernetes.TokenFile,
		CAFile:             cfg.Kubernetes.CAFile,
		InsecureSkipVerify: cfg.Kubernetes.InsecureSkipVerify,
		Logger:             logger,
	})
	if err != nil {
		logger.Error("k8s client init failed", "err", err)
		return err
	}

	argoCli := argo.New(argo.Config{
		Enabled:            cfg.Argocd.Enabled,
		APIServer:          cfg.Argocd.APIServer,
		TokenFile:          cfg.Argocd.TokenFile,
		InsecureSkipVerify: cfg.Argocd.InsecureSkipVerify,
		Logger:             logger,
	})

	server := north.NewServer(north.Config{
		BasePath:          cfg.Nfvo.BasePath,
		Namespaces:        cfg.Nfvo.Namespaces,
		NFLabelSelector:   cfg.Nfvo.NFLabelSelector,
		NFTypeLabel:       cfg.Nfvo.NFTypeLabel,
		ArgoInstanceLabel: cfg.Nfvo.ArgoInstanceLabel,
		Logger:            logger,
	}, kube, argoCli, emitter)

	metricsSrv := &http.Server{Addr: cfg.Observability.MetricsBind, Handler: promhttp.Handler()}
	go func() {
		if err := metricsSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("metrics server failed", "err", err)
		}
	}()

	httpSrv := &http.Server{Addr: cfg.Nfvo.Bind, Handler: server.Router()}
	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
		_ = metricsSrv.Shutdown(shCtx)
	}()

	logger.Info("nfvo-adapter up", "bind", cfg.Nfvo.Bind, "basePath", cfg.Nfvo.BasePath,
		"namespaces", cfg.Nfvo.Namespaces, "argocd", cfg.Argocd.Enabled, "tmf688", cfg.Events.Tmf688URL)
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
