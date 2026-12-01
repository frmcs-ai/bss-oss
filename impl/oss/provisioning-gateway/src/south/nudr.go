// Package south is the provisioning gateway's network-facing side: the
// Nudr subscription-data writes derived from a mapping.SubscriberProfile
// (sid-to-nrm.md), plus the raw reads the reconciler diffs against
// TMF638-expected state. Mirrors the SBI client idiom of the 5G core
// studio (nf/udm/internal/client) — thin typed wrapper over the
// generated Nudr client, lifecycle-shaped, bounded startup retry.
package south

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	gen "github.com/makemytechnology/mmt-studio-core/codecs/gen/sbi/nudr_datarepository"
	"github.com/makemytechnology/mmt-studio-core/platform/startup"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
)

// ErrNotFound is returned by reads when the UDR answers 404.
var ErrNotFound = errors.New("south/nudr: subscription data not found")

// ErrNotStarted is returned by methods before Start has run.
var ErrNotStarted = errors.New("south/nudr: not started")

// provenanceHeader carries the originating TMF664 order ref on every
// southbound write (sid-to-nrm.md conventions — audit both sides).
const provenanceHeader = "X-Provenance-Ref"

// Config holds the UDR client's HTTP tunables.
type Config struct {
	Endpoint        string        // e.g. "http://udr.5gc.svc.cluster.local:8080" (no path)
	RequestTimeout  time.Duration // total request budget
	DialTimeout     time.Duration // TCP connect
	IdleConnTimeout time.Duration // keep-alive
	Logger          *slog.Logger  // optional; defaults to slog.Default()
	// Wrap optionally decorates the HTTP transport (e.g. OpenTelemetry
	// tracing) so calls to the UDR appear as CLIENT spans. nil = no-op.
	Wrap func(http.RoundTripper) http.RoundTripper
}

// Validate the config.
func (c Config) Validate() error {
	if c.Endpoint == "" {
		return errors.New("south/nudr: Endpoint required")
	}
	if !strings.HasPrefix(c.Endpoint, "http://") && !strings.HasPrefix(c.Endpoint, "https://") {
		return fmt.Errorf("south/nudr: Endpoint must start with http(s):// (got %q)", c.Endpoint)
	}
	if c.RequestTimeout <= 0 {
		return errors.New("south/nudr: RequestTimeout must be > 0")
	}
	if c.DialTimeout <= 0 {
		return errors.New("south/nudr: DialTimeout must be > 0")
	}
	return nil
}

// Nudr is the gateway's UDR client. lifecycle.Component compatible.
type Nudr struct {
	cfg    Config
	logger *slog.Logger

	mu      sync.RWMutex
	httpCli *http.Client
	inner   *gen.ClientWithResponses
}

// New builds an unconnected client.
func New(cfg Config) (*Nudr, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Nudr{cfg: cfg, logger: logger}, nil
}

// Name implements lifecycle.Component.
func (n *Nudr) Name() string { return "pgw-nudr-client" }

// Start builds the HTTP client and probes the UDR with bounded backoff
// so a UDR pod still running migrations doesn't take the gateway down.
func (n *Nudr) Start(ctx context.Context) error {
	n.mu.Lock()
	if n.inner != nil {
		n.mu.Unlock()
		return errors.New("south/nudr: Start called twice")
	}
	httpCli := &http.Client{
		Timeout: n.cfg.RequestTimeout,
		Transport: &http.Transport{
			DialContext:       (&net.Dialer{Timeout: n.cfg.DialTimeout}).DialContext,
			IdleConnTimeout:   n.cfg.IdleConnTimeout,
			ForceAttemptHTTP2: true,
		},
	}
	if n.cfg.Wrap != nil {
		httpCli.Transport = n.cfg.Wrap(httpCli.Transport)
	}
	server := strings.TrimRight(n.cfg.Endpoint, "/")
	inner, err := gen.NewClientWithResponses(server, gen.WithHTTPClient(httpCli))
	if err != nil {
		n.mu.Unlock()
		return fmt.Errorf("south/nudr: build gen client: %w", err)
	}
	n.httpCli = httpCli
	n.inner = inner
	n.mu.Unlock()
	return startup.RetryStart(ctx, "pgw-nudr-client", n.Check,
		2*time.Second, 60*time.Second, n.logger)
}

// Stop closes idle conns.
func (n *Nudr) Stop(_ context.Context) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.httpCli == nil {
		return nil
	}
	if tr, ok := n.httpCli.Transport.(*http.Transport); ok {
		tr.CloseIdleConnections()
	}
	n.httpCli = nil
	n.inner = nil
	return nil
}

// Check probes the UDR base URL. Any HTTP response counts as healthy.
func (n *Nudr) Check(ctx context.Context) error {
	n.mu.RLock()
	httpCli := n.httpCli
	n.mu.RUnlock()
	if httpCli == nil {
		return ErrNotStarted
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, n.cfg.Endpoint, nil)
	if err != nil {
		return err
	}
	resp, err := httpCli.Do(req)
	if err != nil {
		return fmt.Errorf("south/nudr: probe: %w", err)
	}
	_ = resp.Body.Close()
	return nil
}

func (n *Nudr) getInner() (*gen.ClientWithResponses, error) {
	n.mu.RLock()
	defer n.mu.RUnlock()
	if n.inner == nil {
		return nil, ErrNotStarted
	}
	return n.inner, nil
}

func provenance(ref string) gen.RequestEditorFn {
	return func(_ context.Context, req *http.Request) error {
		if ref != "" {
			req.Header.Set(provenanceHeader, ref)
		}
		return nil
	}
}

// putOK is the status set accepted for the idempotent Nudr PUTs:
// 201 on first write, 200/204 on replace.
func putOK(code int) bool {
	return code == http.StatusOK || code == http.StatusCreated || code == http.StatusNoContent
}

// Provision persists everything sid-to-nrm.md derives from the profile,
// in dependency order: am-data, sm-data, then the synthesized
// smf-selection. All writes are UPSERTs — replaying a TMF664 activate
// converges instead of duplicating. provRef is the TMF664 order ref
// stamped on every request (X-Provenance-Ref).
func (n *Nudr) Provision(ctx context.Context, p mapping.SubscriberProfile, provRef string) error {
	if err := p.Validate(); err != nil {
		return err
	}
	// Auth first: a UE with connectivity data but no credentials can
	// never register, so land the AuthenticationSubscription before the
	// connectivity datasets (sid-to-nrm.md §6).
	if p.Auth != nil {
		if err := n.PutAuthData(ctx, p, provRef); err != nil {
			return err
		}
	}
	// am-data / sm-data / smf-selection are the connectivity datasets;
	// write them only when the profile carries sessions, so a policy- or
	// auth-only re-activation converges just those without clobbering the
	// subscriber's existing connectivity (an empty sm-data write would
	// wipe it). Full subscriber activations always carry sessions, so
	// their behaviour is unchanged.
	if len(p.Sessions) > 0 {
		if err := n.PutAmData(ctx, p, provRef); err != nil {
			return err
		}
		if err := n.PutSmData(ctx, p, provRef); err != nil {
			return err
		}
		if err := n.PutSmfSelData(ctx, p, provRef); err != nil {
			return err
		}
	}
	return n.PutSmPolicyData(ctx, p, provRef)
}

// PutSmPolicyData writes the per-subscriber SM Policy Data (§7) via the
// UDR's TS 29.519 policy-data PUT. The PCF reads this document to build
// the SmPolicyDecision the SMF compiles into the session's PDR/QER/URR
// set — the OSS provisions the policy intent (which services are
// allowed / QoS-metered / charged), never the runtime PFCP rules. Path
// is per-SUPI (policy data is not per-serving-PLMN, TS 29.519 §5.2).
func (n *Nudr) PutSmPolicyData(ctx context.Context, p mapping.SubscriberProfile, provRef string) error {
	if len(p.Policy) == 0 {
		return nil
	}
	inner, err := n.getInner()
	if err != nil {
		return err
	}
	resp, err := inner.CreateSmPolicyDataWithResponse(ctx, p.Supi,
		mapping.ToSmPolicyData(p), provenance(provRef))
	if err != nil {
		return fmt.Errorf("south/nudr: put sm-policy-data %s: %w", p.Supi, err)
	}
	if !putOK(resp.HTTPResponse.StatusCode) {
		return fmt.Errorf("south/nudr: put sm-policy-data %s: unexpected status %d", p.Supi, resp.HTTPResponse.StatusCode)
	}
	return nil
}

// PutAuthData writes the AuthenticationSubscription (§6) via the UDR's
// OAM provisioning PUT (3GPP leaves auth creation to the OAM domain —
// the gateway is that domain's writer). Path has no servingPlmnId:
// credentials are per-SUPI, not per-serving-PLMN (TS 29.505 §5.2.2.2).
func (n *Nudr) PutAuthData(ctx context.Context, p mapping.SubscriberProfile, provRef string) error {
	if p.Auth == nil {
		return nil
	}
	inner, err := n.getInner()
	if err != nil {
		return err
	}
	resp, err := inner.CreateAuthenticationSubscriptionWithResponse(ctx, p.Supi,
		mapping.ToAuthSubscription(*p.Auth), provenance(provRef))
	if err != nil {
		return fmt.Errorf("south/nudr: put auth-subscription %s: %w", p.Supi, err)
	}
	if !putOK(resp.HTTPResponse.StatusCode) {
		return fmt.Errorf("south/nudr: put auth-subscription %s: unexpected status %d", p.Supi, resp.HTTPResponse.StatusCode)
	}
	return nil
}

// PutAmData writes the Access and Mobility subscription (§2).
func (n *Nudr) PutAmData(ctx context.Context, p mapping.SubscriberProfile, provRef string) error {
	inner, err := n.getInner()
	if err != nil {
		return err
	}
	resp, err := inner.CreateAmDataWithResponse(ctx, p.Supi, p.ServingPlmn,
		mapping.ToAmData(p), provenance(provRef))
	if err != nil {
		return fmt.Errorf("south/nudr: put am-data %s: %w", p.Supi, err)
	}
	if !putOK(resp.HTTPResponse.StatusCode) {
		return fmt.Errorf("south/nudr: put am-data %s: unexpected status %d", p.Supi, resp.HTTPResponse.StatusCode)
	}
	return nil
}

// PutSmData writes the per-slice Session Management subscriptions (§3).
func (n *Nudr) PutSmData(ctx context.Context, p mapping.SubscriberProfile, provRef string) error {
	inner, err := n.getInner()
	if err != nil {
		return err
	}
	body, err := mapping.ToSmData(p)
	if err != nil {
		return err
	}
	resp, err := inner.CreateSmDataWithResponse(ctx, p.Supi, p.ServingPlmn, body, provenance(provRef))
	if err != nil {
		return fmt.Errorf("south/nudr: put sm-data %s: %w", p.Supi, err)
	}
	if !putOK(resp.HTTPResponse.StatusCode) {
		return fmt.Errorf("south/nudr: put sm-data %s: unexpected status %d", p.Supi, resp.HTTPResponse.StatusCode)
	}
	return nil
}

// PutSmfSelData writes the smf-selection dataset synthesized from the
// same session rows as sm-data (§4 — the two cannot diverge).
func (n *Nudr) PutSmfSelData(ctx context.Context, p mapping.SubscriberProfile, provRef string) error {
	inner, err := n.getInner()
	if err != nil {
		return err
	}
	resp, err := inner.CreateSmfSelDataWithResponse(ctx, p.Supi, p.ServingPlmn,
		mapping.ToSmfSelData(p), provenance(provRef))
	if err != nil {
		return fmt.Errorf("south/nudr: put smf-sel %s: %w", p.Supi, err)
	}
	if !putOK(resp.HTTPResponse.StatusCode) {
		return fmt.Errorf("south/nudr: put smf-sel %s: unexpected status %d", p.Supi, resp.HTTPResponse.StatusCode)
	}
	return nil
}

// GetAmData reads am-data for the reconciler's expected-vs-actual diff.
func (n *Nudr) GetAmData(ctx context.Context, supi, plmn string) (gen.AccessAndMobilitySubscriptionData, error) {
	var zero gen.AccessAndMobilitySubscriptionData
	inner, err := n.getInner()
	if err != nil {
		return zero, err
	}
	resp, err := inner.QueryAmDataWithResponse(ctx, supi, plmn)
	if err != nil {
		return zero, fmt.Errorf("south/nudr: query am-data %s: %w", supi, err)
	}
	switch resp.HTTPResponse.StatusCode {
	case http.StatusOK:
		if resp.JSON200 == nil {
			return zero, fmt.Errorf("south/nudr: query am-data %s: empty 200 body", supi)
		}
		return *resp.JSON200, nil
	case http.StatusNotFound:
		return zero, ErrNotFound
	default:
		return zero, fmt.Errorf("south/nudr: query am-data %s: unexpected status %d", supi, resp.HTTPResponse.StatusCode)
	}
}

// GetSmfSelData reads smf-selection for the reconciler.
func (n *Nudr) GetSmfSelData(ctx context.Context, supi, plmn string) (gen.SmfSelectionSubscriptionData, error) {
	var zero gen.SmfSelectionSubscriptionData
	inner, err := n.getInner()
	if err != nil {
		return zero, err
	}
	resp, err := inner.QuerySmfSelDataWithResponse(ctx, supi, plmn)
	if err != nil {
		return zero, fmt.Errorf("south/nudr: query smf-sel %s: %w", supi, err)
	}
	switch resp.HTTPResponse.StatusCode {
	case http.StatusOK:
		if resp.JSON200 == nil {
			return zero, fmt.Errorf("south/nudr: query smf-sel %s: empty 200 body", supi)
		}
		return *resp.JSON200, nil
	case http.StatusNotFound:
		return zero, ErrNotFound
	default:
		return zero, fmt.Errorf("south/nudr: query smf-sel %s: unexpected status %d", supi, resp.HTTPResponse.StatusCode)
	}
}
