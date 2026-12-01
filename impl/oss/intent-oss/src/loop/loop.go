// Package loop is the ZSM 016 fulfilment assessment: monitor (PromQL
// over TS 28.554 KPIs) → analyze (targets) → decide (keep | act |
// escalate at the AN L3 bound) → act (re-PUT the converging MOI).
// Defined declaratively in impl/oss/intent-oss/closed-loop/loop-def.yaml.
package loop

import (
	"context"
	"log/slog"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/model"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/store"
)

// Prom is the evidence source (south.Prom; faked in tests).
type Prom interface {
	Query(ctx context.Context, promql string) (value float64, noData bool, err error)
}

// Mns is the act surface (south.Mns; faked in tests).
type Mns interface {
	Put(ctx context.Context, intentID string, e model.Expectation) error
}

// Config for the loop.
type Config struct {
	Interval       time.Duration // evaluation cadence
	ReportPeriodic time.Duration // periodic intentReport cadence
	EscalateAfter  int           // consecutive misses before escalation
	Logger         *slog.Logger
}

// Loop evaluates every assessable intent.
type Loop struct {
	cfg     Config
	store   *store.Store
	prom    Prom
	mns     Mns
	emitter *events.Emitter
	logger  *slog.Logger

	misses     map[string]int // intentID/expID → consecutive misses
	escalated  map[string]bool
	lastReport map[string]time.Time
}

// New wires the loop.
func New(cfg Config, st *store.Store, prom Prom, mns Mns, emitter *events.Emitter) *Loop {
	if cfg.Interval <= 0 {
		cfg.Interval = time.Minute
	}
	if cfg.ReportPeriodic <= 0 {
		cfg.ReportPeriodic = 5 * time.Minute
	}
	if cfg.EscalateAfter <= 0 {
		cfg.EscalateAfter = 3
	}
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	return &Loop{
		cfg: cfg, store: st, prom: prom, mns: mns, emitter: emitter, logger: logger,
		misses: map[string]int{}, escalated: map[string]bool{}, lastReport: map[string]time.Time{},
	}
}

// Run evaluates until ctx is cancelled.
func (l *Loop) Run(ctx context.Context) {
	ticker := time.NewTicker(l.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			l.EvaluateOnce(ctx)
		}
	}
}

// EvaluateOnce assesses every assessable intent and returns the states
// it left them in (for tests and operators).
func (l *Loop) EvaluateOnce(ctx context.Context) map[string]model.State {
	out := map[string]model.State{}
	for _, in := range l.store.List() {
		switch in.State {
		case model.StateInProgress, model.StateFulfilled, model.StateDegraded:
		default:
			continue
		}
		if st, ok := l.evaluateIntent(ctx, in); ok {
			out[in.ID] = st
		}
	}
	return out
}

func (l *Loop) evaluateIntent(ctx context.Context, in *model.Intent) (model.State, bool) {
	var reports []model.ExpectationReport
	assessable := false
	allMet := true
	escalatedNow := false

	for _, e := range in.Expectations {
		if e.Type != model.ExpectationNetworkKpi {
			continue
		}
		assessable = true
		key := in.ID + "/" + e.ID

		sample, noData, err := l.prom.Query(ctx, e.PromQL)
		if err != nil {
			// Evidence unavailable ≠ target missed: skip this cycle for
			// the whole intent rather than manufacture a degradation.
			l.logger.Warn("evaluation skipped: evidence unavailable", "intent", in.ID, "expectation", e.ID, "err", err)
			return "", false
		}
		met := !noData && e.Target.Met(sample)
		rep := model.ExpectationReport{ExpectationID: e.ID, Met: met, Sample: sample, NoData: noData}

		if met {
			l.misses[key] = 0
		} else {
			allMet = false
			l.misses[key]++
			// Act (ZSM 016): re-assert the converging MOI.
			if err := l.mns.Put(ctx, in.ID, e); err != nil {
				l.logger.Warn("re-assert MOI failed", "intent", in.ID, "expectation", e.ID, "err", err)
			}
			// Escalate at the L3 authority bound: beyond re-assertion the
			// loop hands off, it does not invent new action classes.
			if l.misses[key] >= l.cfg.EscalateAfter && !l.escalated[key] {
				l.escalated[key] = true
				rep.Escalated = true
				escalatedNow = true
				l.emitter.Emit(ctx, "IntentEscalationEvent", map[string]interface{}{
					"intentId": in.ID, "expectationId": e.ID,
					"consecutiveMisses": l.misses[key], "sample": sample, "target": e.Target,
				})
				l.logger.Warn("escalated to incident path", "intent", in.ID, "expectation", e.ID, "misses", l.misses[key])
			}
		}
		reports = append(reports, rep)
	}
	if !assessable {
		// Service-only intents are assessed via order outcomes (later
		// generation); the loop leaves them untouched.
		return "", false
	}

	target := model.StateFulfilled
	fulfilment := "fulfilled"
	if !allMet {
		target = model.StateDegraded
		fulfilment = "degraded"
	}

	changed := in.State != target
	if changed {
		if _, err := l.store.Transition(in.ID, target); err != nil {
			l.logger.Error("loop transition failed", "intent", in.ID, "to", target, "err", err)
			return "", false
		}
		l.emitter.Emit(ctx, "IntentStateChangeEvent", map[string]interface{}{"intentId": in.ID, "state": target})
	}
	// Report on change, on escalation, and periodically even without
	// either — an escalation must never be invisible in the report ring.
	if changed || escalatedNow || time.Since(l.lastReport[in.ID]) >= l.cfg.ReportPeriodic {
		l.store.AddReport(in.ID, model.Report{
			Timestamp:      time.Now().UTC(),
			FulfilmentInfo: fulfilment,
			Expectations:   reports,
		})
		l.lastReport[in.ID] = time.Now().UTC()
	}
	return target, true
}
