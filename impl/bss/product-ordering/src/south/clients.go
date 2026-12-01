// Package south holds product-ordering's outbound clients: the TMF620
// catalog reads and the TMF641 delegation.
package south

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/bss/product-ordering/src/north"
)

// Catalog reads TMF620.
type Catalog struct {
	base string
	cli  *http.Client
}

// NewCatalog builds the client.
func NewCatalog(base string, timeout time.Duration) *Catalog {
	return &Catalog{base: base, cli: &http.Client{Timeout: timeout}}
}

func (c *Catalog) getJSON(ctx context.Context, path string, out interface{}) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.cli.Do(req)
	if err != nil {
		return fmt.Errorf("south: catalog GET %s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		return fmt.Errorf("south: catalog GET %s: not found", path)
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("south: catalog GET %s: status %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// Offering fetches the offering view (incl. the orderable flag).
func (c *Catalog) Offering(ctx context.Context, id string) (*north.OfferingView, error) {
	var out north.OfferingView
	if err := c.getJSON(ctx, "/productOffering/"+id, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// Spec fetches the productSpecification view.
func (c *Catalog) Spec(ctx context.Context, id string) (*north.SpecView, error) {
	var out north.SpecView
	if err := c.getJSON(ctx, "/productSpecification/"+id, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// PriceExists checks a quoted productOfferingPrice resolves.
func (c *Catalog) PriceExists(ctx context.Context, id string) (bool, error) {
	var out map[string]interface{}
	if err := c.getJSON(ctx, "/productOfferingPrice/"+id, &out); err != nil {
		return false, nil
	}
	return true, nil
}

// Ordering delegates to TMF641.
type Ordering struct {
	base string
	cli  *http.Client
}

// NewOrdering builds the client.
func NewOrdering(base string, timeout time.Duration) *Ordering {
	return &Ordering{base: base, cli: &http.Client{Timeout: timeout}}
}

// Create posts one serviceOrder and returns (id, finalState).
func (o *Ordering) Create(ctx context.Context, productOrderID string, items []north.ServiceOrderItem) (string, string, error) {
	body := map[string]interface{}{
		"externalId":       productOrderID,
		"category":         "product-order-delegation",
		"serviceOrderItem": items,
	}
	raw, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.base+"/serviceOrder", bytes.NewReader(raw))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := o.cli.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("south: create serviceOrder: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated && resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("south: create serviceOrder: status %d", resp.StatusCode)
	}
	var out struct {
		ID    string `json:"id"`
		State string `json:"state"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.ID == "" {
		return "", "", fmt.Errorf("south: serviceOrder response missing id (%v)", err)
	}
	return out.ID, out.State, nil
}
