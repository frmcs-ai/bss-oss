package loop

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/model"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/store"
)

type fakeProm struct {
	values map[string]float64
	noData bool
	err    error
}

func (f *fakeProm) Query(_ context.Context, q string) (float64, bool, error) {
	if f.err != nil {
		return 0, false, f.err
	}
	if f.noData {
		return 0, true, nil
	}
	return f.values[q], false, nil
}

type fakeMns struct{ puts []string }

func (f *fakeMns) Put(_ context.Context, intentID string, e model.Expectation) error {
	f.puts = append(f.puts, intentID+"--"+e.ID)
	return nil
}

func kpiExp(id, promql string, op string, target float64) model.Expectation {
	return model.Expectation{
		ID: id, Type: model.ExpectationNetworkKpi,
		Scope:  &model.Scope{Sst: 1, Sd: "010203", Dnn: "internet"},
		Kpi:    "e2eLatency",
		PromQL: promql,
		Target: &model.Target{Operator: op, Value: target},
	}
}

func seed(t *testing.T, st *store.Store, exps ...model.Expectation) *model.Intent {
	t.Helper()
	in := st.CreateIntent("test", exps, model.StateReceived)
	if _, err := st.Transition(in.ID, model.StateAcknowledged); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Transition(in.ID, model.StateInProgress); err != nil {
		t.Fatal(err)
	}
	return in
}

func newLoop(st *store.Store, prom Prom, mns Mns) *Loop {
	return New(Config{Interval: time.Minute, ReportPeriodic: time.Hour, EscalateAfter: 2},
		st, prom, mns, events.New("", "intent-oss", time.Second, nil))
}

func TestFulfilledWhenTargetsMet(t *testing.T) {
	st := store.New()
	in := seed(t, st, kpiExp("e1", "q1", "lte", 20))
	l := newLoop(st, &fakeProm{values: map[string]float64{"q1": 12}}, &fakeMns{})

	states := l.EvaluateOnce(context.Background())
	if states[in.ID] != model.StateFulfilled {
		t.Fatalf("state %v, want fulfilled", states[in.ID])
	}
	reps := st.Reports(in.ID)
	if len(reps) != 1 || !reps[0].Expectations[0].Met {
		t.Fatalf("report wrong: %+v", reps)
	}
}

func TestDegradedTriggersActAndEscalation(t *testing.T) {
	st := store.New()
	in := seed(t, st, kpiExp("e1", "q1", "lte", 20))
	mns := &fakeMns{}
	l := newLoop(st, &fakeProm{values: map[string]float64{"q1": 45}}, mns)

	ctx := context.Background()
	if states := l.EvaluateOnce(ctx); states[in.ID] != model.StateDegraded {
		t.Fatalf("want degraded, got %v", states[in.ID])
	}
	// Act ran: MOI re-asserted.
	if len(mns.puts) != 1 {
		t.Fatalf("expected re-assert PUT, got %v", mns.puts)
	}
	// Second consecutive miss hits EscalateAfter=2.
	l.EvaluateOnce(ctx)
	reps := st.Reports(in.ID)
	last := reps[len(reps)-1]
	if !last.Expectations[0].Escalated {
		t.Fatalf("expected escalation on report: %+v", reps)
	}
}

func TestRecoveryReturnsToFulfilled(t *testing.T) {
	st := store.New()
	in := seed(t, st, kpiExp("e1", "q1", "lte", 20))
	prom := &fakeProm{values: map[string]float64{"q1": 45}}
	l := newLoop(st, prom, &fakeMns{})

	ctx := context.Background()
	l.EvaluateOnce(ctx) // degraded
	prom.values["q1"] = 10
	if states := l.EvaluateOnce(ctx); states[in.ID] != model.StateFulfilled {
		t.Fatalf("want fulfilled after recovery, got %v", states[in.ID])
	}
}

func TestNoDataCountsAsMiss(t *testing.T) {
	st := store.New()
	in := seed(t, st, kpiExp("e1", "q1", "lte", 20))
	l := newLoop(st, &fakeProm{noData: true}, &fakeMns{})

	if states := l.EvaluateOnce(context.Background()); states[in.ID] != model.StateDegraded {
		t.Fatalf("no data must degrade (unverifiable ≠ fulfilled), got %v", states[in.ID])
	}
	reps := st.Reports(in.ID)
	if !reps[0].Expectations[0].NoData {
		t.Fatalf("noData not surfaced: %+v", reps)
	}
}

func TestQueryErrorSkipsEvaluation(t *testing.T) {
	st := store.New()
	in := seed(t, st, kpiExp("e1", "q1", "lte", 20))
	l := newLoop(st, &fakeProm{err: errors.New("prom down")}, &fakeMns{})

	states := l.EvaluateOnce(context.Background())
	if _, evaluated := states[in.ID]; evaluated {
		t.Fatal("query error must skip evaluation, not transition")
	}
	if st.Get(in.ID).State != model.StateInProgress {
		t.Fatalf("state must be untouched, got %v", st.Get(in.ID).State)
	}
}

func TestServiceOnlyIntentUntouched(t *testing.T) {
	st := store.New()
	in := seed(t, st, model.Expectation{ID: "s1", Type: model.ExpectationService, ServiceSpecID: "cfs-x"})
	l := newLoop(st, &fakeProm{}, &fakeMns{})

	if states := l.EvaluateOnce(context.Background()); len(states) != 0 {
		t.Fatalf("service-only intents are not loop-assessable: %v", states)
	}
	if st.Get(in.ID).State != model.StateInProgress {
		t.Fatal("state must be untouched")
	}
}
