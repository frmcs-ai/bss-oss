// Package model holds the TMF921 intent domain: the intent, its
// expectations, the lifecycle state machine from the component README
// (state owned exclusively by intent-oss), and admission validation.
package model

import (
	"fmt"
	"time"
)

// State is the TMF921 intent lifecycle state.
type State string

// Lifecycle per impl/oss/intent-oss/README.md §Intent lifecycle.
const (
	StateReceived     State = "received"
	StateAcknowledged State = "acknowledged"
	StateInProgress   State = "inProgress"
	StateFulfilled    State = "fulfilled"
	StateDegraded     State = "degraded"
	StateRejected     State = "rejected"
	StateFailed       State = "failed"
	StateCancelled    State = "cancelled"
	StateRemoved      State = "removed"
)

// Terminal reports whether no further transitions may occur.
func (s State) Terminal() bool {
	switch s {
	case StateRejected, StateFailed, StateCancelled, StateRemoved:
		return true
	}
	return false
}

// validTransitions is the authoritative edge set.
var validTransitions = map[State][]State{
	StateReceived:     {StateAcknowledged, StateRejected},
	StateAcknowledged: {StateInProgress, StateFailed, StateCancelled},
	StateInProgress:   {StateFulfilled, StateDegraded, StateFailed, StateCancelled, StateRemoved},
	StateFulfilled:    {StateDegraded, StateRemoved},
	StateDegraded:     {StateFulfilled, StateInProgress, StateRemoved},
}

// CanTransition validates an edge.
func CanTransition(from, to State) bool {
	for _, t := range validTransitions[from] {
		if t == to {
			return true
		}
	}
	return false
}

// Expectation types.
const (
	ExpectationService    = "service"
	ExpectationNetworkKpi = "networkKpi"
)

// Scope pins a networkKpi expectation to a slice/DNN.
type Scope struct {
	Sst int    `json:"sst"`
	Sd  string `json:"sd,omitempty"`
	Dnn string `json:"dnn,omitempty"`
}

// Key is the conflict-detection scope key.
func (s Scope) Key() string {
	return fmt.Sprintf("%d-%s/%s", s.Sst, s.Sd, s.Dnn)
}

// Target is the KPI goal.
type Target struct {
	Operator string  `json:"operator"` // "lte" | "gte"
	Value    float64 `json:"value"`
	Unit     string  `json:"unit,omitempty"`
}

// Met evaluates a sample against the target.
func (t Target) Met(sample float64) bool {
	if t.Operator == "lte" {
		return sample <= t.Value
	}
	return sample >= t.Value
}

// Expectation is one intentExpectation. Exactly one of the two shapes
// is populated, discriminated by Type.
type Expectation struct {
	ID   string `json:"id"`
	Type string `json:"expectationType"`

	// service: delegated as a TMF641 order item.
	ServiceSpecID   string                 `json:"serviceSpecId,omitempty"`
	Characteristics map[string]interface{} `json:"characteristics,omitempty"`

	// networkKpi: delegated as a TS 28.312 IntentExpectation MOI and
	// evaluated by the ZSM 016 loop. Kpi names the TS 28.554 KPI for
	// humans; PromQL is the executable evaluation (must return one
	// sample) — explicit beats a hidden KPI→query translation table.
	Scope  *Scope  `json:"scope,omitempty"`
	Kpi    string  `json:"kpi,omitempty"`
	PromQL string  `json:"promql,omitempty"`
	Target *Target `json:"target,omitempty"`
}

// Intent is the stored entity.
type Intent struct {
	ID           string        `json:"id"`
	Href         string        `json:"href,omitempty"`
	Name         string        `json:"name,omitempty"`
	State        State         `json:"state"`
	Expectations []Expectation `json:"intentExpectation"`
	ServiceOrder string        `json:"serviceOrderRef,omitempty"` // TMF641 delegation
	Created      time.Time     `json:"creationDate"`
	Updated      time.Time     `json:"lastUpdate"`
}

// Report is one TMF921 intentReport.
type Report struct {
	ID             string              `json:"id"`
	IntentID       string              `json:"intentId"`
	Timestamp      time.Time           `json:"timestamp"`
	FulfilmentInfo string              `json:"fulfilmentInfo"` // inProgress | fulfilled | degraded
	Expectations   []ExpectationReport `json:"expectationReports,omitempty"`
}

// ExpectationReport carries per-expectation evaluation detail.
type ExpectationReport struct {
	ExpectationID string  `json:"expectationId"`
	Met           bool    `json:"met"`
	Sample        float64 `json:"sample,omitempty"`
	NoData        bool    `json:"noData,omitempty"`
	Escalated     bool    `json:"escalated,omitempty"`
}

// Validate rejects malformed intents at admission — a partially valid
// intent is never partially accepted (README §Decomposition rule 3).
func Validate(exps []Expectation) error {
	if len(exps) == 0 {
		return fmt.Errorf("model: intent carries no expectations")
	}
	seen := map[string]bool{}
	for i, e := range exps {
		if e.ID == "" {
			return fmt.Errorf("model: expectation %d: id required", i)
		}
		if seen[e.ID] {
			return fmt.Errorf("model: duplicate expectation id %q", e.ID)
		}
		seen[e.ID] = true
		switch e.Type {
		case ExpectationService:
			if e.ServiceSpecID == "" {
				return fmt.Errorf("model: expectation %s: serviceSpecId required", e.ID)
			}
		case ExpectationNetworkKpi:
			if e.Scope == nil {
				return fmt.Errorf("model: expectation %s: scope required", e.ID)
			}
			if e.PromQL == "" {
				return fmt.Errorf("model: expectation %s: promql required", e.ID)
			}
			if e.Target == nil {
				return fmt.Errorf("model: expectation %s: target required", e.ID)
			}
			if e.Target.Operator != "lte" && e.Target.Operator != "gte" {
				return fmt.Errorf("model: expectation %s: target.operator must be lte|gte", e.ID)
			}
		default:
			return fmt.Errorf("model: expectation %s: unknown expectationType %q (service|networkKpi)", e.ID, e.Type)
		}
	}
	return nil
}

// ConflictsWith returns the scope+kpi collisions between a candidate
// expectation set and an active intent (admission-time check).
func ConflictsWith(candidate []Expectation, active *Intent) []string {
	if active.State.Terminal() {
		return nil
	}
	activeKeys := map[string]bool{}
	for _, e := range active.Expectations {
		if e.Type == ExpectationNetworkKpi && e.Scope != nil {
			activeKeys[e.Scope.Key()+"|"+e.Kpi] = true
		}
	}
	var hits []string
	for _, e := range candidate {
		if e.Type == ExpectationNetworkKpi && e.Scope != nil && activeKeys[e.Scope.Key()+"|"+e.Kpi] {
			hits = append(hits, e.ID)
		}
	}
	return hits
}
