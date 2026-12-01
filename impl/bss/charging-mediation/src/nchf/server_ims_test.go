package nchf

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/bss/charging-mediation/src/balance"
	"github.com/makemytechnology/mmt-studio-bss-oss/impl/common/events"
)

// spineStub captures TMF688 emissions.
type spineStub struct{ got []map[string]any }

func newIMSServer(t *testing.T) (*Server, *httptest.Server, *spineStub) {
	t.Helper()
	spine := &spineStub{}
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var e map[string]any
		json.NewDecoder(r.Body).Decode(&e)
		spine.got = append(spine.got, e)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(sink.Close)
	emitter := events.New(sink.URL, "charging-mediation-test", time.Second, nil)
	srv := NewServer(Config{DefaultQuotaSeconds: 120}, balance.NewStore(), emitter)
	ts := httptest.NewServer(srv.Router())
	t.Cleanup(ts.Close)
	return srv, ts, spine
}

func postIMS(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	raw, _ := json.Marshal(body)
	resp, err := http.Post(url, "application/json", bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// TestIMSVoiceSession: create with IMS info + time request grants
// time (no balance bucket needed), release emits the attributed
// voice usage record.
func TestIMSVoiceSession(t *testing.T) {
	_, ts, spine := newIMSServer(t)

	create := map[string]any{
		"subscriberIdentifier": "sip:alice@ims.local",
		"multipleUnitUsage": []map[string]any{{
			"ratingGroup":   100,
			"requestedUnit": map[string]any{"time": 300},
		}},
		"iMSChargingInformation": map[string]any{
			"iMSNodeFunctionality":  "S_CSCF",
			"roleOfNode":            "ORIGINATING",
			"userSessionID":         "call-7",
			"callingPartyAddresses": []string{"<sip:alice@ims.local>"},
			"calledPartyAddress":    "sip:bob@ims.local",
			"imsChargingIdentifier": "icid-xyz",
		},
	}
	resp := postIMS(t, ts.URL+"/nchf-convergedcharging/v3/chargingdata", create)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %s", resp.Status)
	}
	var out struct {
		GrantedUnit struct {
			Time uint32 `json:"time"`
		} `json:"grantedUnit"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	resp.Body.Close()
	if out.GrantedUnit.Time != 120 {
		t.Fatalf("granted time %d, want configured 120", out.GrantedUnit.Time)
	}
	loc := resp.Header.Get("Location")
	ref := loc[strings.LastIndex(loc, "/")+1:]

	release := map[string]any{
		"subscriberIdentifier": "sip:alice@ims.local",
		"multipleUnitUsage": []map[string]any{{
			"ratingGroup":       100,
			"usedUnitContainer": []map[string]any{{"time": 42}},
		}},
	}
	resp = postIMS(t, ts.URL+"/nchf-convergedcharging/v3/chargingdata/"+ref+"/release", release)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("release: %s", resp.Status)
	}

	// One UsageEvent, fully attributed from the CREATE's IMS block.
	if len(spine.got) != 1 {
		t.Fatalf("spine events: %d, want 1", len(spine.got))
	}
	ev := spine.got[0]
	payload, _ := ev["event"].(map[string]any)
	if payload == nil {
		payload = ev // emitter may inline the payload
	}
	usage := findMap(payload, "usedSeconds")
	if usage == nil {
		t.Fatalf("no usage payload in %v", ev)
	}
	if usage["usedSeconds"].(float64) != 42 || usage["icid"] != "icid-xyz" ||
		usage["serviceType"] != "voice" || usage["roleOfNode"] != "ORIGINATING" {
		t.Fatalf("usage record: %v", usage)
	}
}

// TestVolumePathUnchanged: the legacy volume flow must be
// byte-identical — bucket required, volume granted.
func TestVolumePathUnchanged(t *testing.T) {
	srv, ts, _ := newIMSServer(t)
	srv.store.TopUp("imsi-1", 1<<20)

	resp := postIMS(t, ts.URL+"/nchf-convergedcharging/v3/chargingdata", map[string]any{
		"subscriberIdentifier": "imsi-1",
		"requestedUnit":        map[string]any{"totalVolume": 1024},
	})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: %s", resp.Status)
	}
	var out struct {
		GrantedUnit struct {
			TotalVolume int64  `json:"totalVolume"`
			Time        uint32 `json:"time"`
		} `json:"grantedUnit"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	if out.GrantedUnit.TotalVolume != 1024 || out.GrantedUnit.Time != 0 {
		t.Fatalf("granted %+v", out.GrantedUnit)
	}
}

// findMap walks one level of nesting looking for the map that has
// the given key (emitter envelope shape tolerance).
func findMap(m map[string]any, key string) map[string]any {
	if _, ok := m[key]; ok {
		return m
	}
	for _, v := range m {
		if inner, ok := v.(map[string]any); ok {
			if _, ok := inner[key]; ok {
				return inner
			}
		}
	}
	return nil
}
