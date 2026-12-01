package south

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
)

func imsProfile() mapping.SubscriberProfile {
	return mapping.SubscriberProfile{
		Supi:        "imsi-001010000000001",
		ServingPlmn: "00101",
		Auth: &mapping.Auth{
			Method: "5G_AKA",
			K:      "465B5CE8B199B49FAA5F0A2EE238A6BC",
			Opc:    "CD63CB71954A9F4E48A5994E37A02BAF",
			Sqn:    "000000000020",
			Amf:    "8000",
		},
		IMS: &mapping.IMS{
			IMPI:   "001010000000001@ims.mnc001.mcc001.3gppnetwork.org",
			IMPUs:  []string{"sip:alice@ims.mnc001.mcc001.3gppnetwork.org", "tel:+19995550001"},
			MSISDN: "+19995550001",
			IFCs: []mapping.IMSIfc{
				{Priority: 0, Method: "INVITE", SessionCase: 0, AS: "sip:tas.ims.local:5080"},
			},
		},
	}
}

// TestHssProvision: the POST body must match the mmt-ims-core HSS
// subscriber shape, with the SQN converted from 48-bit hex and the
// provenance header propagated.
func TestHssProvision(t *testing.T) {
	var got map[string]any
	var provRef string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/provision" || r.Method != http.MethodPost {
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		}
		provRef = r.Header.Get("X-Provenance-Ref")
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer ts.Close()

	h, err := NewHss(HssConfig{Endpoint: ts.URL, RequestTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	p := imsProfile()
	if err := p.Validate(); err != nil {
		t.Fatalf("fixture must validate: %v", err)
	}
	if err := h.Provision(context.Background(), p, "order-42"); err != nil {
		t.Fatal(err)
	}
	if provRef != "order-42" {
		t.Fatalf("provenance header %q", provRef)
	}
	if got["impi"] != "001010000000001@ims.mnc001.mcc001.3gppnetwork.org" {
		t.Fatalf("impi %v", got["impi"])
	}
	if got["sqn"].(float64) != 0x20 {
		t.Fatalf("sqn %v (want 0x20 from hex 000000000020)", got["sqn"])
	}
	if got["opc"] != "CD63CB71954A9F4E48A5994E37A02BAF" {
		t.Fatalf("opc %v", got["opc"])
	}
	ifc := got["ifc"].([]any)[0].(map[string]any)
	if ifc["as"] != "sip:tas.ims.local:5080" || ifc["sessionCase"].(float64) != 0 {
		t.Fatalf("ifc %v", ifc)
	}
	if len(got["impus"].([]any)) != 2 {
		t.Fatalf("impus %v", got["impus"])
	}
}

// TestHssProvisionNoIMS: a profile without an IMS block is a no-op
// (no HTTP call).
func TestHssProvisionNoIMS(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		t.Error("no request expected")
	}))
	defer ts.Close()
	h, _ := NewHss(HssConfig{Endpoint: ts.URL, RequestTimeout: time.Second})
	p := imsProfile()
	p.IMS = nil
	if err := h.Provision(context.Background(), p, ""); err != nil {
		t.Fatal(err)
	}
}

// TestChainRefusesIMSWithoutHss: the half-activation guard.
func TestChainRefusesIMSWithoutHss(t *testing.T) {
	c := &Chain{Nudr: nil, Hss: nil}
	err := c.Provision(context.Background(), imsProfile(), "")
	if err == nil {
		t.Fatal("want refusal when ims present and no hss configured")
	}
}
