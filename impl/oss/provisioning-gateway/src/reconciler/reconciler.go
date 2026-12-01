// Package reconciler is the drift sweep: gateway-expected subscriber
// state (the activation store) versus UDR-actual (Nudr reads). Drift is
// an event, never an inventory edit — the repo's state-ownership rule.
// Once service-inventory carries real records this compares against
// TMF638 instead of the local store; the diff mechanics stay the same.
package reconciler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	gen "github.com/makemytechnology/mmt-studio-core/codecs/gen/sbi/nudr_datarepository"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/north"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/south"
)

// Reader is the south-side read surface the sweep needs (satisfied by
// south.Nudr; faked in tests).
type Reader interface {
	GetAmData(ctx context.Context, supi, plmn string) (gen.AccessAndMobilitySubscriptionData, error)
	GetSmfSelData(ctx context.Context, supi, plmn string) (gen.SmfSelectionSubscriptionData, error)
}

// Drift describes one detected divergence, and is the TMF688 payload.
type Drift struct {
	RF      string `json:"resourceFunctionId"`
	Supi    string `json:"supi"`
	Dataset string `json:"dataset"` // am-data | smf-selection
	Kind    string `json:"kind"`    // missing | diverged
	ProvRef string `json:"provenanceRef,omitempty"`
}

// Config for the sweep.
type Config struct {
	Interval time.Duration
	Logger   *slog.Logger
}

// Reconciler runs the periodic sweep.
type Reconciler struct {
	cfg     Config
	store   *north.Store
	reader  Reader
	emitter *events.Emitter
	logger  *slog.Logger
}

// New wires a reconciler.
func New(cfg Config, store *north.Store, reader Reader, emitter *events.Emitter) *Reconciler {
	if cfg.Interval <= 0 {
		cfg.Interval = 5 * time.Minute
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Reconciler{cfg: cfg, store: store, reader: reader, emitter: emitter, logger: logger}
}

// Run sweeps until ctx is cancelled.
func (r *Reconciler) Run(ctx context.Context) {
	ticker := time.NewTicker(r.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.SweepOnce(ctx)
		}
	}
}

// SweepOnce diffs every active record and emits one DriftEvent per
// divergence. Returns the drifts for tests and operators.
func (r *Reconciler) SweepOnce(ctx context.Context) []Drift {
	var drifts []Drift
	for _, rec := range r.store.List() {
		drifts = append(drifts, r.diffRecord(ctx, rec)...)
	}
	for _, d := range drifts {
		r.logger.Warn("drift detected", "rf", d.RF, "supi", d.Supi, "dataset", d.Dataset, "kind", d.Kind)
		r.emitter.Emit(ctx, "ProvisioningDriftEvent", d)
	}
	return drifts
}

func (r *Reconciler) diffRecord(ctx context.Context, rec *north.Record) []Drift {
	var out []Drift
	p := rec.Profile

	actualAm, err := r.reader.GetAmData(ctx, p.Supi, p.ServingPlmn)
	switch {
	case errors.Is(err, south.ErrNotFound):
		out = append(out, Drift{RF: rec.ID, Supi: p.Supi, Dataset: "am-data", Kind: "missing", ProvRef: rec.ProvRef})
	case err != nil:
		r.logger.Warn("sweep read failed; skipping record", "rf", rec.ID, "dataset", "am-data", "err", err)
		return out
	default:
		if !jsonEqual(mapping.ToAmData(p), actualAm) {
			out = append(out, Drift{RF: rec.ID, Supi: p.Supi, Dataset: "am-data", Kind: "diverged", ProvRef: rec.ProvRef})
		}
	}

	actualSel, err := r.reader.GetSmfSelData(ctx, p.Supi, p.ServingPlmn)
	switch {
	case errors.Is(err, south.ErrNotFound):
		out = append(out, Drift{RF: rec.ID, Supi: p.Supi, Dataset: "smf-selection", Kind: "missing", ProvRef: rec.ProvRef})
	case err != nil:
		r.logger.Warn("sweep read failed; skipping record", "rf", rec.ID, "dataset", "smf-selection", "err", err)
	default:
		if !jsonEqual(mapping.ToSmfSelData(p), actualSel) {
			out = append(out, Drift{RF: rec.ID, Supi: p.Supi, Dataset: "smf-selection", Kind: "diverged", ProvRef: rec.ProvRef})
		}
	}
	return out
}

// jsonEqual compares two values by canonical JSON — the wire documents
// are small and this sidesteps pointer-vs-value field differences
// between expected (mapper output) and actual (decoded response).
func jsonEqual(a, b interface{}) bool {
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	if errA != nil || errB != nil {
		return false
	}
	var na, nb interface{}
	if json.Unmarshal(ja, &na) != nil || json.Unmarshal(jb, &nb) != nil {
		return false
	}
	ra, _ := json.Marshal(na)
	rb, _ := json.Marshal(nb)
	return string(ra) == string(rb)
}
