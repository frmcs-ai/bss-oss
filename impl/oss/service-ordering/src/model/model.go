// Package model holds the TMF641 service order domain: orders, items,
// and the state rollup rules from the component README.
package model

import (
	"encoding/json"
	"fmt"
	"time"
)

// State is a TMF641 service order / order item state.
type State string

// TMF641 states (the Phase-1 subset the orchestrator drives).
const (
	StateAcknowledged State = "acknowledged"
	StateInProgress   State = "inProgress"
	StateCompleted    State = "completed"
	StateFailed       State = "failed"
	StatePartial      State = "partial"
	StateCancelled    State = "cancelled"
)

// Characteristic is a TMF service characteristic (name/value).
type Characteristic struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"`
}

// Service is the order item's service payload.
type Service struct {
	ServiceSpecification struct {
		ID string `json:"id"`
	} `json:"serviceSpecification"`
	Characteristics []Characteristic `json:"serviceCharacteristic,omitempty"`
}

// Item is one serviceOrderItem.
type Item struct {
	ID      string  `json:"id"`
	Action  string  `json:"action"` // add | delete | modify (Phase-1: add)
	State   State   `json:"state,omitempty"`
	Service Service `json:"service"`
	// Optional marks the item non-mandatory: its failure yields a
	// partial order instead of failing the whole order.
	Optional bool `json:"optional,omitempty"`
	// RfRef is the TMF664 resourceFunction this item activated.
	RfRef string `json:"resourceFunctionRef,omitempty"`
	// Failure carries the reason when state=failed.
	Failure string `json:"failureReason,omitempty"`
}

// Order is the stored service order.
type Order struct {
	ID         string    `json:"id"`
	Href       string    `json:"href,omitempty"`
	ExternalID string    `json:"externalId,omitempty"`
	Category   string    `json:"category,omitempty"`
	State      State     `json:"state"`
	Items      []Item    `json:"serviceOrderItem"`
	Created    time.Time `json:"orderDate"`
	Updated    time.Time `json:"lastUpdate"`
}

// Validate rejects malformed orders at admission.
func Validate(items []Item) error {
	if len(items) == 0 {
		return fmt.Errorf("model: serviceOrder carries no orderItems")
	}
	seen := map[string]bool{}
	for i, it := range items {
		if it.ID == "" {
			return fmt.Errorf("model: orderItem %d: id required", i)
		}
		if seen[it.ID] {
			return fmt.Errorf("model: duplicate orderItem id %q", it.ID)
		}
		seen[it.ID] = true
		if it.Action != "" && it.Action != "add" {
			return fmt.Errorf("model: orderItem %s: action %q not supported in Phase-1 (add only)", it.ID, it.Action)
		}
		if it.Service.ServiceSpecification.ID == "" {
			return fmt.Errorf("model: orderItem %s: service.serviceSpecification.id required", it.ID)
		}
	}
	return nil
}

// Rollup derives the order state from its item states (TMF641 rules,
// with the README's optional-item refinement: mandatory failure fails
// the order; only-optional failures yield partial).
func Rollup(items []Item) State {
	all := len(items)
	completed, failed, mandatoryFailed, cancelled := 0, 0, 0, 0
	for _, it := range items {
		switch it.State {
		case StateCompleted:
			completed++
		case StateFailed:
			failed++
			if !it.Optional {
				mandatoryFailed++
			}
		case StateCancelled:
			cancelled++
		}
	}
	switch {
	case mandatoryFailed > 0:
		return StateFailed
	case cancelled == all:
		return StateCancelled
	case completed == all:
		return StateCompleted
	case completed+failed == all && failed > 0:
		return StatePartial
	default:
		return StateInProgress
	}
}
