package north

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/bss/product-catalog/src/catalog"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

const base = "/tmf-api/productCatalogManagement/v4"

func newTest(t *testing.T) *httptest.Server {
	t.Helper()
	srv := NewServer(Config{}, catalog.NewStore(), events.New("", "product-catalog", time.Second, nil))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts
}

func post(t *testing.T, ts *httptest.Server, path string, body interface{}) (int, map[string]interface{}) {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(ts.URL+base+path, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	return resp.StatusCode, out
}

func patch(t *testing.T, ts *httptest.Server, path string, body interface{}) int {
	t.Helper()
	raw, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPatch, ts.URL+base+path, bytes.NewReader(raw))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// publishOffering builds spec + price + offering and walks the
// offering to launched. Returns the offering id.
func publishOffering(t *testing.T, ts *httptest.Server) string {
	t.Helper()
	_, spec := post(t, ts, "/productSpecification", map[string]interface{}{
		"name": "gold-broadband", "serviceSpecificationRef": []string{"cfs-broadband"}})
	_, price := post(t, ts, "/productOfferingPrice", map[string]interface{}{
		"name": "gold-monthly", "priceType": "recurring", "value": 49.9, "unit": "EUR"})
	code, offer := post(t, ts, "/productOffering", map[string]interface{}{
		"name": "gold", "productSpecificationRef": spec["id"], "productOfferingPriceRef": []interface{}{price["id"]}})
	if code != http.StatusCreated {
		t.Fatalf("offering create: %d %v", code, offer)
	}
	id := offer["id"].(string)
	for _, st := range []string{"inTest", "active", "launched"} {
		if c := patch(t, ts, "/productOffering/"+id, map[string]string{"lifecycleStatus": st}); c != http.StatusOK {
			t.Fatalf("transition to %s: %d", st, c)
		}
	}
	return id
}

func TestPublishAndOrderable(t *testing.T) {
	ts := newTest(t)
	id := publishOffering(t, ts)

	resp, _ := http.Get(ts.URL + base + "/productOffering/" + id)
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if out["lifecycleStatus"] != "launched" || out["orderable"] != true {
		t.Fatalf("offering not orderable: %v", out)
	}
}

func TestDanglingRefsRejected(t *testing.T) {
	ts := newTest(t)
	code, out := post(t, ts, "/productOffering", map[string]interface{}{
		"name": "bad", "productSpecificationRef": "spec-missing"})
	if code != http.StatusBadRequest {
		t.Fatalf("dangling spec ref: %d %v", code, out)
	}
}

func TestLifecycleForwardOnly(t *testing.T) {
	ts := newTest(t)
	id := publishOffering(t, ts)
	if c := patch(t, ts, "/productOffering/"+id, map[string]string{"lifecycleStatus": "inDesign"}); c != http.StatusConflict {
		t.Fatalf("backward transition: %d, want 409", c)
	}
	if c := patch(t, ts, "/productOffering/"+id, map[string]string{"lifecycleStatus": "retired"}); c != http.StatusOK {
		t.Fatalf("retire: %d", c)
	}
}

func TestPublishedAttributesImmutable(t *testing.T) {
	ts := newTest(t)
	id := publishOffering(t, ts)
	if c := patch(t, ts, "/productOffering/"+id, map[string]string{"name": "renamed"}); c != http.StatusConflict {
		t.Fatalf("attribute patch: %d, want 409 (immutability)", c)
	}
}
