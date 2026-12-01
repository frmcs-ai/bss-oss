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
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/model"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/intent-oss/src/store"
)

type fakeOrders struct {
	created   [][]model.Expectation
	cancelled []string
	fail      error
	disabled  bool
}

func (f *fakeOrders) Enabled() bool { return !f.disabled }
func (f *fakeOrders) Create(_ context.Context, _ string, exps []model.Expectation) (string, error) {
	if f.fail != nil {
		return "", f.fail
	}
	f.created = append(f.created, exps)
	return "SO-100", nil
}
func (f *fakeOrders) Cancel(_ context.Context, id string) error {
	f.cancelled = append(f.cancelled, id)
	return nil
}

type fakeMns struct {
	puts     []string // intentID--expID
	deletes  []string
	fail     error
	disabled bool
}

func (f *fakeMns) Enabled() bool { return !f.disabled }
func (f *fakeMns) Put(_ context.Context, intentID string, e model.Expectation) error {
	if f.fail != nil {
		return f.fail
	}
	f.puts = append(f.puts, intentID+"--"+e.ID)
	return nil
}
func (f *fakeMns) Delete(_ context.Context, intentID, expID string) error {
	f.deletes = append(f.deletes, intentID+"--"+expID)
	return nil
}

func newTest(t *testing.T, orders *fakeOrders, mns *fakeMns) (*httptest.Server, *store.Store) {
	t.Helper()
	st := store.New()
	srv := NewServer(Config{ConflictDetect: true, ConflictPolicy: "reject"}, st, orders, mns,
		events.New("", "intent-oss", time.Second, nil))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts, st
}

const base = "/tmf-api/intent/v4"

func intentBody() []byte {
	return []byte(`{
	  "name": "gold-slice-latency",
	  "intentExpectation": [
	    {"id": "e1", "expectationType": "service", "serviceSpecId": "cfs-broadband",
	     "characteristics": {"tier": "gold"}},
	    {"id": "e2", "expectationType": "networkKpi",
	     "scope": {"sst": 1, "sd": "010203", "dnn": "internet"},
	     "kpi": "e2eLatency",
	     "promql": "slice_e2e_latency_ms{snssai=\"1-010203\"}",
	     "target": {"operator": "lte", "value": 20, "unit": "ms"}}
	  ]
	}`)
}

func postIntent(t *testing.T, ts *httptest.Server, body []byte) (*http.Response, map[string]interface{}) {
	t.Helper()
	resp, err := http.Post(ts.URL+base+"/intent", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	return resp, out
}

func TestCreateIntentHappyPath(t *testing.T) {
	orders, mns := &fakeOrders{}, &fakeMns{}
	ts, st := newTest(t, orders, mns)

	resp, out := postIntent(t, ts, intentBody())
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status %d, want 201 (%v)", resp.StatusCode, out)
	}
	if out["state"] != "inProgress" {
		t.Fatalf("state %v, want inProgress", out["state"])
	}
	if len(orders.created) != 1 || orders.created[0][0].ServiceSpecID != "cfs-broadband" {
		t.Fatalf("service delegation wrong: %+v", orders.created)
	}
	if len(mns.puts) != 1 {
		t.Fatalf("MOI writes wrong: %v", mns.puts)
	}
	in := st.Get(out["id"].(string))
	if in.ServiceOrder != "SO-100" {
		t.Fatalf("order ref not recorded: %+v", in)
	}
	// An initial report exists.
	if reps := st.Reports(in.ID); len(reps) != 1 || reps[0].FulfilmentInfo != "inProgress" {
		t.Fatalf("initial report wrong: %+v", reps)
	}
}

func TestConflictRejected(t *testing.T) {
	ts, _ := newTest(t, &fakeOrders{}, &fakeMns{})
	if resp, _ := postIntent(t, ts, intentBody()); resp.StatusCode != http.StatusCreated {
		t.Fatal("setup intent failed")
	}
	resp, out := postIntent(t, ts, intentBody()) // same scope+kpi
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status %d, want 409 (%v)", resp.StatusCode, out)
	}
	refs, _ := out["conflictingExpectationIds"].([]interface{})
	if len(refs) != 1 || refs[0] != "e2" {
		t.Fatalf("conflicting refs wrong: %v", out)
	}
}

func TestUnknownExpectationTypeRejected(t *testing.T) {
	orders := &fakeOrders{}
	ts, _ := newTest(t, orders, &fakeMns{})
	body := []byte(`{"intentExpectation": [{"id": "x", "expectationType": "teleport"}]}`)
	resp, _ := postIntent(t, ts, body)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d, want 400", resp.StatusCode)
	}
	if len(orders.created) != 0 {
		t.Fatal("invalid intent must not be delegated")
	}
}

func TestDecompositionFailureMarksFailed(t *testing.T) {
	ts, st := newTest(t, &fakeOrders{fail: errors.New("ordering down")}, &fakeMns{})
	resp, _ := postIntent(t, ts, intentBody())
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status %d, want 500", resp.StatusCode)
	}
	all := st.List()
	if len(all) != 1 || all[0].State != model.StateFailed {
		t.Fatalf("intent should be failed: %+v", all)
	}
}

func TestServiceExpectationWithoutOrderingEndpoint(t *testing.T) {
	ts, _ := newTest(t, &fakeOrders{disabled: true}, &fakeMns{})
	resp, out := postIntent(t, ts, intentBody())
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status %d, want 400 (%v)", resp.StatusCode, out)
	}
}

func TestDeleteCancelsDownstream(t *testing.T) {
	orders, mns := &fakeOrders{}, &fakeMns{}
	ts, st := newTest(t, orders, mns)
	_, out := postIntent(t, ts, intentBody())
	id := out["id"].(string)

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+base+"/intent/"+id, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete status %d", resp.StatusCode)
	}
	if len(orders.cancelled) != 1 || orders.cancelled[0] != "SO-100" {
		t.Fatalf("order not cancelled: %v", orders.cancelled)
	}
	if len(mns.deletes) != 1 {
		t.Fatalf("MOI not deleted: %v", mns.deletes)
	}
	if st.Get(id) != nil {
		t.Fatal("intent still present after delete")
	}
	gr, _ := http.Get(ts.URL + base + "/intent/" + id)
	gr.Body.Close()
	if gr.StatusCode != http.StatusNotFound {
		t.Fatalf("get after delete: %d", gr.StatusCode)
	}
}

func TestPatchCleansStaleMois(t *testing.T) {
	orders, mns := &fakeOrders{}, &fakeMns{}
	ts, _ := newTest(t, orders, mns)
	_, out := postIntent(t, ts, intentBody())
	id := out["id"].(string)

	// Patch drops e2 (networkKpi) and keeps only the service expectation.
	patch := []byte(`{"intentExpectation": [
	  {"id": "e1", "expectationType": "service", "serviceSpecId": "cfs-broadband"}]}`)
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+base+"/intent/"+id, bytes.NewReader(patch))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("patch status %d", resp.StatusCode)
	}
	if len(mns.deletes) != 1 || mns.deletes[0] != id+"--e2" {
		t.Fatalf("stale MOI not cleaned: %v", mns.deletes)
	}
}

func TestHubSubscribeNotify(t *testing.T) {
	got := make(chan []byte, 4)
	cb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(r.Body)
		got <- buf.Bytes()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer cb.Close()

	ts, _ := newTest(t, &fakeOrders{}, &fakeMns{})
	sub, err := http.Post(ts.URL+base+"/hub", "application/json",
		bytes.NewReader([]byte(`{"callback": "`+cb.URL+`"}`)))
	if err != nil {
		t.Fatal(err)
	}
	sub.Body.Close()
	if sub.StatusCode != http.StatusCreated {
		t.Fatalf("hub status %d", sub.StatusCode)
	}

	postIntent(t, ts, intentBody())
	select {
	case body := <-got:
		if !bytes.Contains(body, []byte("IntentStateChangeEvent")) {
			t.Fatalf("unexpected notification: %s", body)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no hub notification received")
	}
}
