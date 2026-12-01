package sim

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSupiAndPlmn(t *testing.T) {
	p := base()
	if p.Supi() != "imsi-001011234560001" {
		t.Fatalf("supi = %q", p.Supi())
	}
	// Already-prefixed IMSI must not double-prefix.
	p.IMSI = "imsi-001011234560001"
	if p.Supi() != "imsi-001011234560001" {
		t.Fatalf("supi (prefixed) = %q", p.Supi())
	}
	if p.Plmn() != "00101" {
		t.Fatalf("plmn = %q", p.Plmn())
	}
}

func TestSetUdr(t *testing.T) {
	s := NewStore()
	s.Put(base())
	if p, ok := s.SetUdr(base().ICCID, true, ""); !ok || !p.UdrProvisioned || p.UdrProvisionedAt == "" {
		t.Fatalf("SetUdr(ok) = %+v ok=%v", p, ok)
	}
	// A later failure records the error and clears the provisioned flag.
	if p, _ := s.SetUdr(base().ICCID, false, "boom"); p.UdrProvisioned || p.UdrError != "boom" {
		t.Fatalf("SetUdr(fail) = %+v", p)
	}
	if _, ok := s.SetUdr("missing", true, ""); ok {
		t.Fatalf("SetUdr on missing profile should report not found")
	}
}

// TestProvisionAuthPostsAuthOnlyRF checks the gateway client posts an
// auth-only TMF664 resource function (supi/plmn/auth, no sessions/policy)
// carrying the SIM's credentials.
func TestProvisionAuthPostsAuthOnlyRF(t *testing.T) {
	var gotPath string
	var gotBody map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.WriteHeader(http.StatusCreated)
	}))
	defer ts.Close()

	gw := NewGateway(ts.URL)
	if err := gw.ProvisionAuth(context.Background(), base()); err != nil {
		t.Fatalf("ProvisionAuth: %v", err)
	}
	if gotPath != "/tmf-api/resourceFunctionActivation/v4/resourceFunction" {
		t.Fatalf("path = %q", gotPath)
	}
	chars, _ := gotBody["resourceCharacteristic"].([]any)
	names := map[string]any{}
	for _, c := range chars {
		m := c.(map[string]any)
		names[m["name"].(string)] = m["value"]
	}
	if names["supi"] != "imsi-001011234560001" || names["plmn"] != "00101" {
		t.Fatalf("supi/plmn wrong: %v / %v", names["supi"], names["plmn"])
	}
	if _, hasSessions := names["sessions"]; hasSessions {
		t.Fatalf("auth-only RF must not carry sessions")
	}
	auth, ok := names["auth"].(map[string]any)
	if !ok || auth["authenticationMethod"] != "5G_AKA" || auth["k"] != base().K {
		t.Fatalf("auth char wrong: %v", names["auth"])
	}
	// The AMF field + starting SQN must be present, else the UDM cannot
	// build the Milenage AV (generate-auth-data 500).
	if auth["amf"] != "8000" || auth["sqn"] != "000000000000" {
		t.Fatalf("auth missing amf/sqn: amf=%v sqn=%v", auth["amf"], auth["sqn"])
	}
}

// TestProvisionSeedsDefaultConnectivity checks that with
// SeedDefaultConnectivity the RF also carries the default am-data slice,
// UE-AMBR and one DNN session (the tester baseline defaults).
func TestProvisionSeedsDefaultConnectivity(t *testing.T) {
	var gotBody map[string]any
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &gotBody)
		w.WriteHeader(http.StatusCreated)
	}))
	defer ts.Close()

	p := base()
	p.SeedDefaultConnectivity = true
	if err := NewGateway(ts.URL).ProvisionAuth(context.Background(), p); err != nil {
		t.Fatalf("ProvisionAuth: %v", err)
	}
	chars, _ := gotBody["resourceCharacteristic"].([]any)
	names := map[string]any{}
	for _, c := range chars {
		m := c.(map[string]any)
		names[m["name"].(string)] = m["value"]
	}
	for _, want := range []string{"allowedNssai", "ueAmbrUplink", "ueAmbrDownlink", "sessions"} {
		if _, ok := names[want]; !ok {
			t.Fatalf("seeded RF missing %q characteristic", want)
		}
	}
	nssai, _ := names["allowedNssai"].([]any)
	if len(nssai) != 1 {
		t.Fatalf("allowedNssai = %v", names["allowedNssai"])
	}
	slice := nssai[0].(map[string]any)
	if slice["sd"] != "000001" || slice["default"] != true {
		t.Fatalf("default slice wrong: %v", slice)
	}
	sess := names["sessions"].([]any)[0].(map[string]any)
	if sess["dnn"] != "internet" || sess["fiveQi"].(float64) != 9 {
		t.Fatalf("default session wrong: %v", sess)
	}
}

func TestProvisionAuthPropagatesGatewayError(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte("bad plmn"))
	}))
	defer ts.Close()
	if err := NewGateway(ts.URL).ProvisionAuth(context.Background(), base()); err == nil {
		t.Fatalf("expected error on 400")
	}
	if err := NewGateway("").ProvisionAuth(context.Background(), base()); err == nil {
		t.Fatalf("expected error when gateway URL unset")
	}
}

// TestCreateAutoPushesToUDR checks POST /profiles fires the UDR push and
// records the outcome on the returned profile.
func TestCreateAutoPushesToUDR(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer ts.Close()

	srv := NewServer(NewStore(), NewGateway(ts.URL), nil)
	body, _ := json.Marshal(base())
	req := httptest.NewRequest(http.MethodPost, "/api/esim/profiles", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	srv.Router().ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create code = %d (%s)", rec.Code, rec.Body.String())
	}
	var got Profile
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !got.UdrProvisioned {
		t.Fatalf("create did not auto-provision to UDR: %+v", got)
	}
	if got.K != "***REDACTED***" {
		t.Fatalf("create response leaked K: %q", got.K)
	}
}
