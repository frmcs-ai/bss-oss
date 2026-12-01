// The IMS HSS leg of the south side: mapping.IMS (+ the shared auth
// key set) → the mmt-ims-core HSS's admin provisioning API
// (POST {endpoint}/provision, nf/hss/app.go in that repo — an
// idempotent upsert keyed by IMPI, mirroring the Nudr PUT semantics
// this gateway already relies on).
//
// Why a bespoke API and not Nudr: the IMS HSS is the Cx-side owner
// of the IMS subscription (TS 29.228) and holds its own durable
// tier; modelling IMPU/iFC rows through the 5GC's TS 29.505 datasets
// would put the IMS profile in a store no IMS NF reads. The
// characteristic→field map lives in mapping/sid-to-nrm.md §3b.
package south

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
)

// HssConfig holds the IMS HSS client tunables.
type HssConfig struct {
	Endpoint       string        // e.g. "http://hss.ims.svc.cluster.local:8081" (probe/admin bind)
	RequestTimeout time.Duration // total request budget
	DialTimeout    time.Duration // TCP connect
	Logger         *slog.Logger
	// Wrap optionally decorates the transport (OTel CLIENT spans).
	Wrap func(http.RoundTripper) http.RoundTripper
}

// Validate the config.
func (c HssConfig) Validate() error {
	if c.Endpoint == "" {
		return errors.New("south/hss: Endpoint required")
	}
	if !strings.HasPrefix(c.Endpoint, "http://") && !strings.HasPrefix(c.Endpoint, "https://") {
		return fmt.Errorf("south/hss: Endpoint must start with http(s):// (got %q)", c.Endpoint)
	}
	if c.RequestTimeout <= 0 {
		return errors.New("south/hss: RequestTimeout must be > 0")
	}
	return nil
}

// Hss is the gateway's IMS HSS client.
type Hss struct {
	cfg    HssConfig
	logger *slog.Logger
	http   *http.Client
}

// NewHss builds the client (no startup probe: the HSS admin surface
// has no cheap read yet; a down HSS degrades IMS activations to
// clean 5xx, exactly like the Nudr posture).
func NewHss(cfg HssConfig) (*Hss, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	dial := cfg.DialTimeout
	if dial <= 0 {
		dial = cfg.RequestTimeout
	}
	httpCli := &http.Client{
		Timeout: cfg.RequestTimeout,
		Transport: &http.Transport{
			DialContext:       (&net.Dialer{Timeout: dial}).DialContext,
			ForceAttemptHTTP2: true,
		},
	}
	if cfg.Wrap != nil {
		httpCli.Transport = cfg.Wrap(httpCli.Transport)
	}
	return &Hss{cfg: cfg, logger: logger, http: httpCli}, nil
}

// hssSubscriber is the mmt-ims-core HSS provisioning body
// (nf/hss/store.go Subscriber JSON shape).
type hssSubscriber struct {
	Impi   string   `json:"impi"`
	K      string   `json:"k"`
	Opc    string   `json:"opc"`
	Amf    string   `json:"amf"`
	Sqn    uint64   `json:"sqn"`
	Impus  []string `json:"impus"`
	Barred []string `json:"barred,omitempty"`
	Ifc    []hssIfc `json:"ifc,omitempty"`
	Msisdn string   `json:"msisdn,omitempty"`
}

type hssIfc struct {
	Priority    int    `json:"priority"`
	Method      string `json:"method"`
	SessionCase int    `json:"sessionCase"`
	As          string `json:"as"`
}

// Provision upserts the IMS subscription. No-op when the profile has
// no IMS block. Validate() has already enforced Auth presence.
func (h *Hss) Provision(ctx context.Context, p mapping.SubscriberProfile, provRef string) error {
	if p.IMS == nil {
		return nil
	}
	if p.Auth == nil {
		return errors.New("south/hss: profile has ims but no auth (validation gap)")
	}
	amf := p.Auth.Amf
	if amf == "" {
		amf = "8000" // TS 33.102 §6.3.2 separation-bit default
	}
	var sqn uint64
	if p.Auth.Sqn != "" {
		v, err := strconv.ParseUint(p.Auth.Sqn, 16, 48)
		if err != nil {
			return fmt.Errorf("south/hss: sqn %q: %w", p.Auth.Sqn, err)
		}
		sqn = v
	}
	body := hssSubscriber{
		Impi:   p.IMS.IMPI,
		K:      p.Auth.K,
		Opc:    mapping.EffectiveOpc(*p.Auth),
		Amf:    amf,
		Sqn:    sqn,
		Impus:  p.IMS.IMPUs,
		Barred: p.IMS.Barred,
		Msisdn: p.IMS.MSISDN,
	}
	for _, f := range p.IMS.IFCs {
		body.Ifc = append(body.Ifc, hssIfc{
			Priority: f.Priority, Method: f.Method,
			SessionCase: f.SessionCase, As: f.AS,
		})
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		strings.TrimRight(h.cfg.Endpoint, "/")+"/provision", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if provRef != "" {
		req.Header.Set(provenanceHeader, provRef)
	}
	resp, err := h.http.Do(req)
	if err != nil {
		return fmt.Errorf("south/hss: provision %s: %w", p.IMS.IMPI, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("south/hss: provision %s: %s: %s", p.IMS.IMPI, resp.Status, string(msg))
	}
	h.logger.Info("ims subscription provisioned",
		"impi", p.IMS.IMPI, "impus", len(p.IMS.IMPUs), "provRef", provRef)
	return nil
}
