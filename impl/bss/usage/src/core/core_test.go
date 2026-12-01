package core

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestUsageIngestAndRollup(t *testing.T) {
	s := New(Config{})
	ts := httptest.NewServer(s.Router())
	defer ts.Close()

	post := func(supi string, vol int64) {
		b, _ := json.Marshal(map[string]interface{}{
			"eventType": "UsageEvent",
			"event":     map[string]interface{}{"supi": supi, "usedVolume": vol, "chargingDataRef": "cd-1"}})
		resp, err := http.Post(ts.URL+"/callback", "application/json", bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
	}
	post("imsi-1", 100)
	post("imsi-1", 250)
	post("imsi-2", 50)
	// Non-usage events are ignored.
	b, _ := json.Marshal(map[string]interface{}{"eventType": "AlarmEvent", "event": map[string]string{"supi": "imsi-1"}})
	r, _ := http.Post(ts.URL+"/callback", "application/json", bytes.NewReader(b))
	r.Body.Close()

	resp, _ := http.Get(ts.URL + "/tmf-api/usageManagement/v4/usage?supi=imsi-1")
	var list []map[string]interface{}
	_ = json.NewDecoder(resp.Body).Decode(&list)
	resp.Body.Close()
	if len(list) != 2 {
		t.Fatalf("filtered list: %d, want 2", len(list))
	}
	rr, _ := http.Get(ts.URL + "/tmf-api/usageManagement/v4/usageRollup/imsi-1")
	var roll map[string]interface{}
	_ = json.NewDecoder(rr.Body).Decode(&roll)
	rr.Body.Close()
	if roll["totalVolume"].(float64) != 350 || roll["records"].(float64) != 2 {
		t.Fatalf("rollup wrong: %v", roll)
	}
}
