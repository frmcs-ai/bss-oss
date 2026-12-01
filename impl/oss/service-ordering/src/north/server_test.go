package north

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/service-ordering/src/model"
)

type fakeActivator struct {
	activated   []string // orderID/itemID
	deactivated []string // rfIDs
	failOn      string   // itemID that fails
	disabled    bool
	n           int
}

func (f *fakeActivator) Enabled() bool { return !f.disabled }
func (f *fakeActivator) Activate(_ context.Context, orderID string, item model.Item) (string, error) {
	if item.ID == f.failOn {
		return "", errors.New("gateway down")
	}
	f.n++
	f.activated = append(f.activated, orderID+"/"+item.ID)
	return "rf-" + item.ID, nil
}
func (f *fakeActivator) Deactivate(_ context.Context, rfID string) error {
	f.deactivated = append(f.deactivated, rfID)
	return nil
}

type fakeInventory struct {
	records  []string // orderID/itemID
	disabled bool
}

func (f *fakeInventory) Enabled() bool { return !f.disabled }
func (f *fakeInventory) Record(_ context.Context, o model.Order, it model.Item) error {
	f.records = append(f.records, o.ID+"/"+it.ID)
	return nil
}

func newTest(t *testing.T, act *fakeActivator, inv *fakeInventory) *httptest.Server {
	t.Helper()
	srv := NewServer(Config{}, act, inv, nil, events.New("", "service-ordering", time.Second, nil))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

const base = "/tmf-api/serviceOrdering/v4"

func orderBody(externalID string, optionalSecond bool) []byte {
	b, _ := json.Marshal(map[string]interface{}{
		"externalId": externalID,
		"serviceOrderItem": []map[string]interface{}{
			{"id": "1", "action": "add", "service": map[string]interface{}{
				"serviceSpecification": map[string]string{"id": "cfs-broadband"},
				"serviceCharacteristic": []map[string]interface{}{
					{"name": "supi", "value": "imsi-001010000000001"},
				},
			}},
			{"id": "2", "action": "add", "optional": optionalSecond, "service": map[string]interface{}{
				"serviceSpecification": map[string]string{"id": "cfs-voice"},
			}},
		},
	})
	return b
}

func post(t *testing.T, ts *httptest.Server, path string, body []byte) (int, map[string]interface{}) {
	t.Helper()
	resp, err := http.Post(ts.URL+base+path, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	return resp.StatusCode, out
}

func TestOrderCompletesAndRecordsInventory(t *testing.T) {
	act, inv := &fakeActivator{}, &fakeInventory{}
	ts := newTest(t, act, inv)

	code, out := post(t, ts, "/serviceOrder", orderBody("po-1", false))
	if code != http.StatusCreated || out["state"] != "completed" {
		t.Fatalf("create: %d %v", code, out["state"])
	}
	if len(act.activated) != 2 {
		t.Fatalf("activations: %v", act.activated)
	}
	if len(inv.records) != 2 {
		t.Fatalf("inventory records: %v", inv.records)
	}
	items := out["serviceOrderItem"].([]interface{})
	first := items[0].(map[string]interface{})
	if first["state"] != "completed" || first["resourceFunctionRef"] != "rf-1" {
		t.Fatalf("item state wrong: %v", first)
	}
}

func TestMandatoryFailureCompensates(t *testing.T) {
	act := &fakeActivator{failOn: "2"}
	ts := newTest(t, act, &fakeInventory{})

	code, out := post(t, ts, "/serviceOrder", orderBody("po-2", false))
	if code != http.StatusCreated || out["state"] != "failed" {
		t.Fatalf("expected failed order, got %d %v", code, out["state"])
	}
	// Item 1 was activated then compensated.
	if len(act.deactivated) != 1 || act.deactivated[0] != "rf-1" {
		t.Fatalf("compensation missing: %v", act.deactivated)
	}
	items := out["serviceOrderItem"].([]interface{})
	if items[0].(map[string]interface{})["state"] != "cancelled" {
		t.Fatalf("compensated item state: %v", items[0])
	}
	if items[1].(map[string]interface{})["state"] != "failed" {
		t.Fatalf("failed item state: %v", items[1])
	}
}

func TestOptionalFailureYieldsPartial(t *testing.T) {
	act := &fakeActivator{failOn: "2"}
	inv := &fakeInventory{}
	ts := newTest(t, act, inv)

	code, out := post(t, ts, "/serviceOrder", orderBody("po-3", true))
	if code != http.StatusCreated || out["state"] != "partial" {
		t.Fatalf("expected partial, got %d %v", code, out["state"])
	}
	// No compensation: mandatory item stands, its inventory record exists.
	if len(act.deactivated) != 0 {
		t.Fatalf("partial must not compensate: %v", act.deactivated)
	}
	if len(inv.records) != 1 {
		t.Fatalf("inventory records: %v", inv.records)
	}
}

func TestExternalIDIdempotency(t *testing.T) {
	act := &fakeActivator{}
	ts := newTest(t, act, &fakeInventory{})

	c1, o1 := post(t, ts, "/serviceOrder", orderBody("po-4", false))
	c2, o2 := post(t, ts, "/serviceOrder", orderBody("po-4", false))
	if c1 != http.StatusCreated || c2 != http.StatusOK {
		t.Fatalf("statuses %d/%d, want 201/200", c1, c2)
	}
	if o1["id"] != o2["id"] {
		t.Fatal("replay created a second order")
	}
	if len(act.activated) != 2 {
		t.Fatalf("replay must not re-activate: %v", act.activated)
	}
}

func TestCancelDeactivates(t *testing.T) {
	act := &fakeActivator{}
	ts := newTest(t, act, &fakeInventory{})
	_, out := post(t, ts, "/serviceOrder", orderBody("po-5", false))
	id := out["id"].(string)

	body, _ := json.Marshal(map[string]interface{}{"serviceOrder": map[string]string{"id": id}})
	code, cancelled := post(t, ts, "/cancelServiceOrder", body)
	if code != http.StatusOK || cancelled["state"] != "cancelled" {
		t.Fatalf("cancel: %d %v", code, cancelled["state"])
	}
	if len(act.deactivated) != 2 {
		t.Fatalf("cancel must deactivate both: %v", act.deactivated)
	}
	// Cancelling again is a 409 (terminal).
	code, _ = post(t, ts, "/cancelServiceOrder", body)
	if code != http.StatusConflict {
		t.Fatalf("double cancel: %d, want 409", code)
	}
}

func TestValidationRejects(t *testing.T) {
	act := &fakeActivator{}
	ts := newTest(t, act, &fakeInventory{})
	for name, body := range map[string]string{
		"no items":       `{"serviceOrderItem": []}`,
		"missing spec":   `{"serviceOrderItem": [{"id": "1", "service": {}}]}`,
		"bad action":     `{"serviceOrderItem": [{"id": "1", "action": "delete", "service": {"serviceSpecification": {"id": "x"}}}]}`,
		"duplicate item": `{"serviceOrderItem": [{"id": "1", "service": {"serviceSpecification": {"id": "x"}}}, {"id": "1", "service": {"serviceSpecification": {"id": "y"}}}]}`,
	} {
		code, _ := post(t, ts, "/serviceOrder", []byte(body))
		if code != http.StatusBadRequest {
			t.Errorf("%s: status %d, want 400", name, code)
		}
	}
	if len(act.activated) != 0 {
		t.Fatal("invalid orders must not activate")
	}
}
