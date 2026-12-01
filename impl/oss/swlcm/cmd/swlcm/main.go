// swlcm is the BSS/OSS release authority. Runtime configuration is explicit:
// no namespace, executor, rollout, or security value is synthesized in code.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	swlcm "github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/swlcm/src/swlcm"
)

type executorDocument struct {
	SchemaVersion string             `json:"schemaVersion"`
	Executors     []executorSettings `json:"executors"`
}

type executorSettings struct {
	ID                string `json:"id"`
	TargetKind        string `json:"targetKind"`
	BaseURL           string `json:"baseURL"`
	BearerTokenFile   string `json:"bearerTokenFile"`
	Timeout           string `json:"timeout"`
	ResponseMaxBytes  int64  `json:"responseMaxBytes"`
	AllowLoopbackHTTP bool   `json:"allowLoopbackHTTP"`
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: requiredLogLevel()}))
	slog.SetDefault(logger)

	stateFile := requiredEnv("SWLCM_STATE_FILE")
	apiToken, err := loadSecret(requiredEnv("SWLCM_API_TOKEN_FILE"))
	fatalIf(logger, err, "load API token")
	bodyLimit, err := strconv.ParseInt(requiredEnv("SWLCM_MAX_BODY_BYTES"), 10, 64)
	fatalIf(logger, err, "parse SWLCM_MAX_BODY_BYTES")
	shutdownTimeout, err := time.ParseDuration(requiredEnv("SWLCM_SHUTDOWN_TIMEOUT"))
	fatalIf(logger, err, "parse SWLCM_SHUTDOWN_TIMEOUT")

	repo, err := swlcm.NewFileRepository(stateFile)
	fatalIf(logger, err, "open repository")
	executors, err := loadExecutors(requiredEnv("SWLCM_EXECUTORS_FILE"))
	fatalIf(logger, err, "load executors")
	registry, err := swlcm.NewExecutorRegistry(executors...)
	fatalIf(logger, err, "configure executor registry")
	orchestrator, err := swlcm.NewOrchestrator(repo, registry)
	fatalIf(logger, err, "configure orchestrator")
	server, err := swlcm.NewServer(swlcm.Config{APIToken: apiToken, MaxBodyBytes: bodyLimit, Logger: logger}, repo, orchestrator, registry)
	fatalIf(logger, err, "configure server")

	httpServer := &http.Server{Addr: requiredEnv("SWLCM_LISTEN_ADDRESS"), Handler: server.Routes(),
		ReadHeaderTimeout: requiredDuration("SWLCM_READ_HEADER_TIMEOUT"),
		ReadTimeout:       requiredDuration("SWLCM_READ_TIMEOUT"), WriteTimeout: requiredDuration("SWLCM_WRITE_TIMEOUT"),
		IdleTimeout: requiredDuration("SWLCM_IDLE_TIMEOUT")}
	go func() {
		logger.Info("swlcm listening", "address", httpServer.Addr, "executors", registry.IDs(), "state", stateFile)
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("http server failed", "error", err)
			os.Exit(1)
		}
	}()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
	}
}

func loadExecutors(filePath string) ([]swlcm.Executor, error) {
	body, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	var document executorDocument
	if err := decoder.Decode(&document); err != nil {
		return nil, err
	}
	if document.SchemaVersion != "mmt.swlcm-executors/v1" || len(document.Executors) == 0 {
		return nil, errors.New("executor document is incomplete or unsupported")
	}
	result := make([]swlcm.Executor, 0, len(document.Executors))
	for _, item := range document.Executors {
		timeout, err := time.ParseDuration(item.Timeout)
		if err != nil {
			return nil, fmt.Errorf("executor %s timeout: %w", item.ID, err)
		}
		executor, err := swlcm.NewRemoteExecutor(swlcm.RemoteExecutorConfig{ExecutorID: item.ID, TargetKind: item.TargetKind,
			BaseURL: item.BaseURL, BearerTokenFile: item.BearerTokenFile, Timeout: timeout,
			ResponseMaxBytes: item.ResponseMaxBytes, AllowLoopbackHTTP: item.AllowLoopbackHTTP})
		if err != nil {
			return nil, fmt.Errorf("executor %s: %w", item.ID, err)
		}
		result = append(result, executor)
	}
	return result, nil
}

func requiredEnv(name string) string {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		panic("required environment variable is absent: " + name)
	}
	return value
}
func requiredDuration(name string) time.Duration {
	value, err := time.ParseDuration(requiredEnv(name))
	if err != nil || value <= 0 {
		panic("invalid positive duration in " + name)
	}
	return value
}
func requiredLogLevel() slog.Level {
	switch strings.ToLower(requiredEnv("LOG_LEVEL")) {
	case "debug":
		return slog.LevelDebug
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		panic("LOG_LEVEL must be debug, info, warn or error")
	}
}
func loadSecret(filePath string) (string, error) {
	info, err := os.Lstat(filePath)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("secret must be a regular non-symbolic-link file")
	}
	body, err := os.ReadFile(filePath)
	if err != nil {
		return "", err
	}
	value := strings.TrimSpace(string(body))
	if len(value) < 32 || strings.ContainsAny(value, " \t\r\n") {
		return "", errors.New("secret must contain at least 32 non-whitespace characters")
	}
	return value, nil
}
func fatalIf(logger *slog.Logger, err error, message string) {
	if err != nil {
		logger.Error(message, "error", err)
		os.Exit(1)
	}
}
