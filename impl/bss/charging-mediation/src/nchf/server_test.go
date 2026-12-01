package nchf

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/bss/charging-mediation/src/balance"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

const nchfBase = "/nchf-convergedcharging/v3"

func newTest(t *testing.T) (*httptest.Server, *balance.Store) {
	t.Helper()
	st := balance.NewStore()
	srv := NewServer(Config{DefaultQuota: 100}, st, events.New("", "charging-mediation", time.Second, nil))
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return ts, st
}

func post(t *testing.T, ts *httptest.Server, path string, body interface{}) (int, map[string]interface{}, string) {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(ts.URL+path, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	loc := resp.Header.Get("Location")
	resp.Body.Close()
	return resp.StatusCode, out, loc
}

func TestOnlineChargingLifecycle(t *testing.T) {
	ts, st := newTest(t)
	st.TopUp("imsi-1", 250)

	// Session create: 100 granted (default quota).
	code, out, loc := post(t, ts, nchfBase+"/chargingdata", map[string]interface{}{"subscriberIdentifier": "imsi-1"})
	if code != 201 || out["grantedUnit"].(map[string]interface{})["totalVolume"].(float64) != 100 {
		t.Fatalf("create: %d %v", code, out)
	}
	ref := loc[len(nchfBase+"/chargingdata/"):]

	// Update: used 80 of 100, next grant 100.
	code, out, _ = post(t, ts, nchfBase+"/chargingdata/"+ref+"/update", map[string]interface{}{
		"subscriberIdentifier": "imsi-1",
		"usedUnit":             map[string]int64{"totalVolume": 80}})
	if code != 200 || out["grantedUnit"].(map[string]interface{})["totalVolume"].(float64) != 100 {
		t.Fatalf("update: %d %v", code, out)
	}
	// Bucket: 80 used, 100 reserved, 250 total → remaining 70 → next
	// grant is a FINAL 70.
	code, out, _ = post(t, ts, nchfBase+"/chargingdata/"+ref+"/update", map[string]interface{}{
		"subscriberIdentifier": "imsi-1",
		"usedUnit":             map[string]int64{"totalVolume": 100}})
	if out["grantedUnit"].(map[string]interface{})["totalVolume"].(float64) != 70 || out["finalUnitIndication"] != true {
		t.Fatalf("final grant: %v", out)
	}
	// Exhaust it → zero grant.
	_, out, _ = post(t, ts, nchfBase+"/chargingdata/"+ref+"/update", map[string]interface{}{
		"subscriberIdentifier": "imsi-1",
		"usedUnit":             map[string]int64{"totalVolume": 70}})
	if out["grantedUnit"].(map[string]interface{})["totalVolume"].(float64) != 0 {
		t.Fatalf("exhausted grant: %v", out)
	}

	// Release settles; bucket shows 250 used, 0 reserved.
	req, _ := http.NewRequest(http.MethodPost, ts.URL+nchfBase+"/chargingdata/"+ref+"/release", bytes.NewReader([]byte(`{}`)))
	resp, _ := http.DefaultClient.Do(req)
	resp.Body.Close()
	b := st.Get("imsi-1")
	if b.Used != 250 || b.Reserved != 0 || b.Remaining() != 0 {
		t.Fatalf("settlement wrong: %+v", b)
	}
}

func TestNoBucketRefused(t *testing.T) {
	ts, _ := newTest(t)
	code, _, _ := post(t, ts, nchfBase+"/chargingdata", map[string]interface{}{"subscriberIdentifier": "imsi-none"})
	if code != http.StatusNotFound {
		t.Fatalf("no bucket: %d, want 404", code)
	}
}

func TestExhaustedBucketForbidden(t *testing.T) {
	ts, st := newTest(t)
	st.TopUp("imsi-2", 50)
	_, _, loc := post(t, ts, nchfBase+"/chargingdata", map[string]interface{}{"subscriberIdentifier": "imsi-2"})
	_ = loc
	// Whole bucket reserved (final grant of 50); a second session gets 403.
	code, _, _ := post(t, ts, nchfBase+"/chargingdata", map[string]interface{}{"subscriberIdentifier": "imsi-2"})
	if code != http.StatusForbidden {
		t.Fatalf("second session on exhausted bucket: %d, want 403", code)
	}
}

func TestOverconsumptionClampedToGrant(t *testing.T) {
	ts, st := newTest(t)
	st.TopUp("imsi-3", 100)
	_, _, loc := post(t, ts, nchfBase+"/chargingdata", map[string]interface{}{"subscriberIdentifier": "imsi-3"})
	ref := loc[len(nchfBase+"/chargingdata/"):]
	// Report 500 used against a 100 grant — never bill beyond the grant.
	post(t, ts, nchfBase+"/chargingdata/"+ref+"/update", map[string]interface{}{
		"subscriberIdentifier": "imsi-3",
		"usedUnit":             map[string]int64{"totalVolume": 500}})
	if b := st.Get("imsi-3"); b.Used != 100 {
		t.Fatalf("overconsumption not clamped: %+v", b)
	}
}

func TestTopUpSideDoor(t *testing.T) {
	ts, _ := newTest(t)
	code, out, _ := post(t, ts, "/tmf-api/prepayBalanceManagement/v4/topup", map[string]interface{}{"supi": "imsi-4", "volume": 1000})
	if code != 201 || out["totalVolume"].(float64) != 1000 {
		t.Fatalf("topup: %d %v", code, out)
	}
}
