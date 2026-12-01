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
)

type fakeCatalog struct {
	offerings map[string]*OfferingView
	specs     map[string]*SpecView
	prices    map[string]bool
}

func (f *fakeCatalog) Offering(_ context.Context, id string) (*OfferingView, error) {
	if o, ok := f.offerings[id]; ok {
		return o, nil
	}
	return nil, errors.New("not found")
}
func (f *fakeCatalog) Spec(_ context.Context, id string) (*SpecView, error) {
	if s, ok := f.specs[id]; ok {
		return s, nil
	}
	return nil, errors.New("not found")
}
func (f *fakeCatalog) PriceExists(_ context.Context, id string) (bool, error) {
	return f.prices[id], nil
}

type fakeOrdering struct {
	created [][]ServiceOrderItem
	state   string
	fail    error
}

func (f *fakeOrdering) Create(_ context.Context, poID string, items []ServiceOrderItem) (string, string, error) {
	if f.fail != nil {
		return "", "", f.fail
	}
	f.created = append(f.created, items)
	return "so-1", f.state, nil
}

func catalogFixture() *fakeCatalog {
	return &fakeCatalog{
		offerings: map[string]*OfferingView{
			"offer-gold": {ID: "offer-gold", Orderable: true, SpecRef: "spec-gold",
				PriceRefs: []string{"pop-monthly"}, State: "launched"},
			"offer-retired": {ID: "offer-retired", Orderable: false, SpecRef: "spec-gold", State: "retired"},
		},
		specs:  map[string]*SpecView{"spec-gold": {ID: "spec-gold", ServiceSpecRefs: []string{"cfs-broadband", "cfs-voice"}}},
		prices: map[string]bool{"pop-monthly": true},
	}
}

func newTest(t *testing.T, cat Catalog, ord Ordering) *httptest.Server {
	t.Helper()
	srv := NewServer(Config{}, cat, ord, events.New("", "product-ordering", time.Second, nil))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

const base = "/tmf-api/productOrderingManagement/v4"

func post(t *testing.T, ts *httptest.Server, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(ts.URL+base+"/productOrder", "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	return resp.StatusCode, out
}

func goldOrder(external string) map[string]interface{} {
	return map[string]interface{}{
		"externalId":              external,
		"productOfferingRef":      "offer-gold",
		"productOfferingPriceRef": "pop-monthly",
		"productCharacteristic": []map[string]interface{}{
			{"name": "supi", "value": "imsi-001010000000001"},
		},
	}
}

func TestOrderCompletesThroughDelegation(t *testing.T) {
	ord := &fakeOrdering{state: "completed"}
	ts := newTest(t, catalogFixture(), ord)

	code, out := post(t, ts, goldOrder("ch-1"))
	if code != http.StatusCreated || out["state"] != "completed" || out["serviceOrderRef"] != "so-1" {
		t.Fatalf("order: %d %v", code, out)
	}
	// Decomposition: one item per CFS ref, characteristics pass through.
	if len(ord.created) != 1 || len(ord.created[0]) != 2 {
		t.Fatalf("decomposition wrong: %+v", ord.created)
	}
	if ord.created[0][0].Service.ServiceSpecification.ID != "cfs-broadband" ||
		len(ord.created[0][0].Service.Characteristics) != 1 {
		t.Fatalf("item payload wrong: %+v", ord.created[0][0])
	}
}

func TestRetiredOfferingRejected(t *testing.T) {
	ord := &fakeOrdering{state: "completed"}
	ts := newTest(t, catalogFixture(), ord)
	body := goldOrder("ch-2")
	body["productOfferingRef"] = "offer-retired"
	delete(body, "productOfferingPriceRef")
	code, out := post(t, ts, body)
	if code != http.StatusConflict {
		t.Fatalf("retired offering: %d %v", code, out)
	}
	if len(ord.created) != 0 {
		t.Fatal("unorderable offering must not delegate")
	}
}

func TestUnknownOfferingRejected(t *testing.T) {
	ts := newTest(t, catalogFixture(), &fakeOrdering{state: "completed"})
	body := goldOrder("ch-3")
	body["productOfferingRef"] = "offer-missing"
	if code, _ := post(t, ts, body); code != http.StatusBadRequest {
		t.Fatalf("unknown offering: %d", code)
	}
}

func TestForeignPriceRejected(t *testing.T) {
	cat := catalogFixture()
	cat.prices["pop-other"] = true // exists, but not on the offering
	ts := newTest(t, cat, &fakeOrdering{state: "completed"})
	body := goldOrder("ch-4")
	body["productOfferingPriceRef"] = "pop-other"
	if code, _ := post(t, ts, body); code != http.StatusConflict {
		t.Fatalf("foreign price: %d, want 409", code)
	}
}

func TestDelegationFailureFailsOrder(t *testing.T) {
	ts := newTest(t, catalogFixture(), &fakeOrdering{fail: errors.New("ordering down")})
	code, _ := post(t, ts, goldOrder("ch-5"))
	if code != http.StatusBadGateway {
		t.Fatalf("delegation failure: %d, want 502", code)
	}
}

func TestPartialRollsUp(t *testing.T) {
	ts := newTest(t, catalogFixture(), &fakeOrdering{state: "partial"})
	_, out := post(t, ts, goldOrder("ch-6"))
	if out["state"] != "partial" {
		t.Fatalf("rollup: %v", out["state"])
	}
}

func TestExternalIDIdempotency(t *testing.T) {
	ord := &fakeOrdering{state: "completed"}
	ts := newTest(t, catalogFixture(), ord)
	c1, o1 := post(t, ts, goldOrder("ch-7"))
	c2, o2 := post(t, ts, goldOrder("ch-7"))
	if c1 != http.StatusCreated || c2 != http.StatusOK || o1["id"] != o2["id"] {
		t.Fatalf("idempotency: %d/%d %v/%v", c1, c2, o1["id"], o2["id"])
	}
	if len(ord.created) != 1 {
		t.Fatal("replay must not re-delegate")
	}
}
