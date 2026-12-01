// Package south holds intent-oss's delegation clients: TMF641 service
// orders (service expectations), TS 28.312 Intent MOIs through the
// mns-northbound Provisioning MnS (network expectations), and the
// Prometheus query API (fulfilment evidence, TS 28.554 KPIs).
package south

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/model"
)

// httpDo posts/puts JSON and enforces an accepted status set.
func httpDo(ctx context.Context, cli *http.Client, method, u string, body interface{}, ok func(int) bool) (*http.Response, error) {
	var rd *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		rd = bytes.NewReader(raw)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := cli.Do(req)
	if err != nil {
		return nil, err
	}
	if !ok(resp.StatusCode) {
		_ = resp.Body.Close()
		return nil, fmt.Errorf("%s %s: unexpected status %d", method, u, resp.StatusCode)
	}
	return resp, nil
}

func created(code int) bool { return code == http.StatusOK || code == http.StatusCreated }
func upserted(code int) bool {
	return code == http.StatusOK || code == http.StatusCreated || code == http.StatusNoContent
}

// ServiceOrders is the TMF641 delegation client.
type ServiceOrders struct {
	base string // e.g. http://service-ordering:8080/tmf-api/serviceOrdering/v4
	cli  *http.Client
}

// NewServiceOrders builds the client; empty base disables delegation
// (isolated dev — service expectations then fail admission).
func NewServiceOrders(base string, timeout time.Duration) *ServiceOrders {
	return &ServiceOrders{base: base, cli: &http.Client{Timeout: timeout}}
}

// Enabled reports whether a service-ordering endpoint is configured.
func (s *ServiceOrders) Enabled() bool { return s.base != "" }

// Create posts one serviceOrder for the intent's service expectations
// and returns the order id. The intent ref rides in externalId for the
// end-to-end provenance chain.
func (s *ServiceOrders) Create(ctx context.Context, intentID string, exps []model.Expectation) (string, error) {
	items := make([]map[string]interface{}, 0, len(exps))
	for i, e := range exps {
		items = append(items, map[string]interface{}{
			"id":     strconv.Itoa(i + 1),
			"action": "add",
			"service": map[string]interface{}{
				"serviceSpecification": map[string]interface{}{"id": e.ServiceSpecID},
				"serviceCharacteristic": func() []map[string]interface{} {
					var cs []map[string]interface{}
					for k, v := range e.Characteristics {
						cs = append(cs, map[string]interface{}{"name": k, "value": v})
					}
					return cs
				}(),
			},
		})
	}
	body := map[string]interface{}{
		"externalId":       intentID,
		"category":         "intent-delegation",
		"serviceOrderItem": items,
	}
	resp, err := httpDo(ctx, s.cli, http.MethodPost, s.base+"/serviceOrder", body, created)
	if err != nil {
		return "", fmt.Errorf("south: create serviceOrder: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || out.ID == "" {
		return "", fmt.Errorf("south: serviceOrder response missing id (%v)", err)
	}
	return out.ID, nil
}

// Cancel requests cancellation of a delegated order (TMF641 task).
func (s *ServiceOrders) Cancel(ctx context.Context, orderID string) error {
	body := map[string]interface{}{"serviceOrder": map[string]string{"id": orderID}}
	resp, err := httpDo(ctx, s.cli, http.MethodPost, s.base+"/cancelServiceOrder", body, upserted)
	if err != nil {
		return fmt.Errorf("south: cancel serviceOrder %s: %w", orderID, err)
	}
	_ = resp.Body.Close()
	return nil
}

// Mns writes TS 28.312 IntentExpectation MOIs through the Provisioning
// MnS. Phase-1 binding (documented in the component README): one MOI
// per networkKpi expectation at
// PUT {base}/ProvMnS/IntentExpectation/{intentID}--{expectationID}.
type Mns struct {
	base string
	cli  *http.Client
}

// NewMns builds the client; empty base disables MOI writes (isolated dev).
func NewMns(base string, timeout time.Duration) *Mns {
	return &Mns{base: base, cli: &http.Client{Timeout: timeout}}
}

// Enabled reports whether an MnS endpoint is configured.
func (m *Mns) Enabled() bool { return m.base != "" }

func (m *Mns) moiURL(intentID string, expID string) string {
	return m.base + "/ProvMnS/IntentExpectation/" + url.PathEscape(intentID+"--"+expID)
}

// Put upserts the MOI for one networkKpi expectation.
func (m *Mns) Put(ctx context.Context, intentID string, e model.Expectation) error {
	body := map[string]interface{}{
		"intentRef":     intentID,
		"expectationId": e.ID,
		"scope":         e.Scope,
		"kpi":           e.Kpi,
		"target":        e.Target,
	}
	resp, err := httpDo(ctx, m.cli, http.MethodPut, m.moiURL(intentID, e.ID), body, upserted)
	if err != nil {
		return fmt.Errorf("south: put IntentExpectation MOI %s: %w", e.ID, err)
	}
	_ = resp.Body.Close()
	return nil
}

// Delete removes the MOI.
func (m *Mns) Delete(ctx context.Context, intentID, expID string) error {
	resp, err := httpDo(ctx, m.cli, http.MethodDelete, m.moiURL(intentID, expID), nil,
		func(c int) bool { return upserted(c) || c == http.StatusNotFound })
	if err != nil {
		return fmt.Errorf("south: delete IntentExpectation MOI %s: %w", expID, err)
	}
	_ = resp.Body.Close()
	return nil
}

// Prom queries the Prometheus HTTP API for fulfilment evidence.
type Prom struct {
	base string
	cli  *http.Client
}

// NewProm builds the client.
func NewProm(base string, timeout time.Duration) *Prom {
	return &Prom{base: base, cli: &http.Client{Timeout: timeout}}
}

// Query runs an instant query and returns the first sample value.
// noData is true when the query succeeds but matches nothing — the
// loop treats that as not-met (unverifiable ≠ fulfilled), distinct
// from a query error (which skips evaluation).
func (p *Prom) Query(ctx context.Context, promql string) (value float64, noData bool, err error) {
	u := p.base + "/api/v1/query?query=" + url.QueryEscape(promql)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, false, err
	}
	resp, err := p.cli.Do(req)
	if err != nil {
		return 0, false, fmt.Errorf("south: prom query: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return 0, false, fmt.Errorf("south: prom query: status %d", resp.StatusCode)
	}
	var out struct {
		Status string `json:"status"`
		Data   struct {
			Result []struct {
				Value [2]interface{} `json:"value"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return 0, false, fmt.Errorf("south: prom decode: %w", err)
	}
	if out.Status != "success" {
		return 0, false, fmt.Errorf("south: prom status %q", out.Status)
	}
	if len(out.Data.Result) == 0 {
		return 0, true, nil
	}
	raw, ok := out.Data.Result[0].Value[1].(string)
	if !ok {
		return 0, false, fmt.Errorf("south: prom sample not a string")
	}
	v, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return 0, false, fmt.Errorf("south: prom sample %q: %w", raw, err)
	}
	return v, false, nil
}
