// sim-provisioning: the eSIM-lite SIM personalization surface for the
// BSS/OSS estate. It owns the SIM-side data the UDR never holds — the
// routing indicator and SUCI calc info (TS 23.003 / 31.102 / 33.501) —
// and renders the USIM profile a card/eUICC is loaded with. Zero external
// dependencies: stdlib + crypto/aes for the OP→OPc derivation.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/sim-provisioning/src/sim"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func run() error {
	bind := env("SIM_BIND", "0.0.0.0:8080")
	// GATEWAY_URL is the provisioning-gateway base URL the SIM credentials
	// are pushed to for UDR AuthenticationSubscription writes. In-cluster
	// default resolves via k8s DNS; empty disables the push.
	gatewayURL := env("GATEWAY_URL", "http://provisioning-gateway.bss-oss.svc.cluster.local:8080")
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	gw := sim.NewGateway(gatewayURL)
	logger.Info("udr integration", "gateway", gatewayURL, "enabled", gw.Enabled())
	srv := sim.NewServer(sim.NewStore(), gw, logger)
	httpSrv := &http.Server{Addr: bind, Handler: srv.Router(), ReadHeaderTimeout: 5 * time.Second}

	go func() {
		<-ctx.Done()
		shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shCtx)
	}()

	logger.Info("sim-provisioning up", "bind", bind)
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
