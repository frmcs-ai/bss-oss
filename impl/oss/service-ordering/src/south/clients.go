// Package south holds service-ordering's delegation clients: TMF664
// activation on provisioning-gateway (the RFS path) and TMF638 service
// inventory (outcome records). Both degrade gracefully when
// unconfigured — the chart documents the isolated-dev behaviour.
package south

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/service-ordering/src/model"
)

// Activation is the TMF664 client against provisioning-gateway.
type Activation struct {
	base string // e.g. http://provisioning-gateway:8080/tmf-api/resourceFunctionActivation/v4
	cli  *http.Client
}

// NewActivation builds the client; empty base disables activation
// (orders then fail admission — an orchestrator without an activation
// target is misconfigured, not degraded).
func NewActivation(base string, timeout time.Duration) *Activation {
	return &Activation{base: base, cli: &http.Client{Timeout: timeout}}
}

// Enabled reports whether an activation endpoint is configured.
func (a *Activation) Enabled() bool { return a.base != "" }

// Activate posts one resourceFunction for an order item and returns
// the created resourceFunction id. The serviceCharacteristics pass
// through verbatim — the gateway owns the vocabulary.
func (a *Activation) Activate(ctx context.Context, orderID string, item model.Item) (string, error) {
	body := map[string]interface{}{
		"name":                   orderID + "/" + item.ID,
		"resourceCharacteristic": item.Service.Characteristics,
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+"/resourceFunction", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Provenance-Ref", orderID)
	resp, err := a.cli.Do(req)
	if err != nil {
		return "", fmt.Errorf("south: activate %s/%s: %w", orderID, item.ID, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("south: activate %s/%s: status %d", orderID, item.ID, resp.StatusCode)
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.ID == "" {
		return "", fmt.Errorf("south: activate %s/%s: response missing id (%v)", orderID, item.ID, err)
	}
	return out.ID, nil
}

// Deactivate deletes an activated resourceFunction (compensation and
// cancellation path). 404 counts as done — deactivation converges.
func (a *Activation) Deactivate(ctx context.Context, rfID string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, a.base+"/resourceFunction/"+rfID, nil)
	if err != nil {
		return err
	}
	resp, err := a.cli.Do(req)
	if err != nil {
		return fmt.Errorf("south: deactivate %s: %w", rfID, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("south: deactivate %s: status %d", rfID, resp.StatusCode)
	}
	return nil
}

// Inventory is the TMF638 outcome recorder.
type Inventory struct {
	base string
	cli  *http.Client
}

// NewInventory builds the client; empty base means log-only (the
// chart's isolated-dev default before service-inventory landed).
func NewInventory(base string, timeout time.Duration) *Inventory {
	return &Inventory{base: base, cli: &http.Client{Timeout: timeout}}
}

// Enabled reports whether an inventory endpoint is configured.
func (i *Inventory) Enabled() bool { return i.base != "" }

// Record posts one completed service instance with provenance refs.
func (i *Inventory) Record(ctx context.Context, order model.Order, item model.Item) error {
	body := map[string]interface{}{
		"state":                 "active",
		"serviceSpecification":  map[string]string{"id": item.Service.ServiceSpecification.ID},
		"serviceCharacteristic": item.Service.Characteristics,
		"relatedEntity": []map[string]string{
			{"role": "serviceOrder", "id": order.ID},
			{"role": "resourceFunction", "id": item.RfRef},
		},
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, i.base+"/service", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	// Single-writer rule: the inventory only accepts this identity.
	req.Header.Set("X-Writer-Id", "service-ordering")
	resp, err := i.cli.Do(req)
	if err != nil {
		return fmt.Errorf("south: inventory record %s/%s: %w", order.ID, item.ID, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("south: inventory record %s/%s: status %d", order.ID, item.ID, resp.StatusCode)
	}
	return nil
}

// Catalog validates order items against TMF633 (optional — empty base
// keeps the Phase-1 inline-decomposition behaviour).
type Catalog struct {
	base string
	cli  *http.Client
}

// NewCatalog builds the client.
func NewCatalog(base string, timeout time.Duration) *Catalog {
	return &Catalog{base: base, cli: &http.Client{Timeout: timeout}}
}

// Enabled reports whether spec validation is configured.
func (c *Catalog) Enabled() bool { return c.base != "" }

// Orderable checks the spec exists and is lifecycle-eligible.
func (c *Catalog) Orderable(ctx context.Context, specID string) (bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+"/serviceSpecification/"+specID, nil)
	if err != nil {
		return false, err
	}
	resp, err := c.cli.Do(req)
	if err != nil {
		return false, fmt.Errorf("south: catalog spec %s: %w", specID, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("south: catalog spec %s: status %d", specID, resp.StatusCode)
	}
	var out struct {
		Orderable bool `json:"orderable"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return false, err
	}
	return out.Orderable, nil
}
