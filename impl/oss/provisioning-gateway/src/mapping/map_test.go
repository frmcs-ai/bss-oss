package mapping

import (
	"encoding/json"
	"testing"
)

func validProfile() SubscriberProfile {
	return SubscriberProfile{
		Supi:          "imsi-001010000000001",
		ServingPlmn:   "00101",
		DefaultSlices: []Slice{{Sst: 1, Sd: "010203"}},
		ExtraSlices:   []Slice{{Sst: 2}},
		UeAmbrUp:      "1 Gbps",
		UeAmbrDown:    "2 Gbps",
		ChargingChars: "0400",
		Sessions: []Session{
			{Slice: Slice{Sst: 1, Sd: "010203"}, Dnn: "internet", SessionAmbrUp: "200 Mbps", SessionAmbrDown: "400 Mbps", FiveQi: 9, ArpPriority: 8},
			{Slice: Slice{Sst: 1, Sd: "010203"}, Dnn: "ims", FiveQi: 5, ArpPriority: 1, ChargingChars: "0800"},
			{Slice: Slice{Sst: 2}, Dnn: "iot", FiveQi: 8, ArpPriority: 10},
		},
	}
}

// TestToSmPolicyData locks the TS 29.519 wire shape: smPolicySnssaiData
// keyed by S-NSSAI → smPolicyDnnData keyed by DNN, carrying
// allowedServices, authorized GBR, and the online/offline switches.
// TestAuthOpTypeDerivesOPc checks the OP→OPc derivation against 3GPP
// TS 35.208 Test Set 1 (K, OP → OPc), and that OpType OPC passes through.
func TestAuthOpTypeDerivesOPc(t *testing.T) {
	a := Auth{Method: "5G_AKA", K: "465b5ce8b199b49faa5f0a2ee238a6bc", OpType: "OP", Opc: "cdc202d5123e20f62b6d676ac72cb318"}
	out := ToAuthSubscription(a)
	if out.EncOpcKey == nil || *out.EncOpcKey != "cd63cb71954a9f4e48a5994e37a02baf" {
		t.Fatalf("OP→OPc = %v, want cd63cb71954a9f4e48a5994e37a02baf", out.EncOpcKey)
	}
	b := Auth{Method: "5G_AKA", K: "465b5ce8b199b49faa5f0a2ee238a6bc", OpType: "OPC", Opc: "e8ed289deba952e4283b54e88e6183ca"}
	if o := ToAuthSubscription(b); o.EncOpcKey == nil || *o.EncOpcKey != "e8ed289deba952e4283b54e88e6183ca" {
		t.Fatalf("OPC passthrough = %v, want e8ed289deba952e4283b54e88e6183ca", o.EncOpcKey)
	}
}

func TestToSmPolicyData(t *testing.T) {
	p := validProfile()
	p.Policy = []PolicyRule{
		{Slice: Slice{Sst: 1, Sd: "010203"}, Dnn: "internet", AllowedServices: []string{"internet"}, Online: true, Offline: true},
		{Slice: Slice{Sst: 1, Sd: "010203"}, Dnn: "mcx", AllowedServices: []string{"mcptt", "mcdata"}, GbrUp: "5 Mbps", GbrDown: "5 Mbps", Online: true},
	}
	raw, err := json.Marshal(ToSmPolicyData(p))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var doc struct {
		SmPolicySnssaiData map[string]struct {
			Snssai          map[string]any `json:"snssai"`
			SmPolicyDnnData map[string]struct {
				Dnn             string   `json:"dnn"`
				AllowedServices []string `json:"allowedServices"`
				GbrUl           string   `json:"gbrUl"`
				GbrDl           string   `json:"gbrDl"`
				Online          *bool    `json:"online"`
				Offline         *bool    `json:"offline"`
			} `json:"smPolicyDnnData"`
		} `json:"smPolicySnssaiData"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	slice, ok := doc.SmPolicySnssaiData["1-010203"]
	if !ok {
		t.Fatalf("missing slice key 1-010203 in %s", raw)
	}
	mcx := slice.SmPolicyDnnData["mcx"]
	if mcx.Dnn != "mcx" || mcx.GbrUl != "5 Mbps" || mcx.Online == nil || !*mcx.Online || mcx.Offline != nil {
		t.Fatalf("mcx dnn rule wrong: %+v", mcx)
	}
	if len(mcx.AllowedServices) != 2 {
		t.Fatalf("mcx allowedServices = %v, want 2", mcx.AllowedServices)
	}
	inet := slice.SmPolicyDnnData["internet"]
	if inet.Offline == nil || !*inet.Offline || inet.GbrUl != "" {
		t.Fatalf("internet dnn rule wrong: %+v", inet)
	}
}

// TestValidatePolicyOnly accepts a policy-only profile (no sessions, no
// am-data nssai) — the "attach policy to an existing subscriber" path.
func TestValidatePolicyOnly(t *testing.T) {
	p := SubscriberProfile{
		Supi:        "imsi-001010000000001",
		ServingPlmn: "00101",
		Policy:      []PolicyRule{{Slice: Slice{Sst: 1}, Dnn: "internet", Online: true}},
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("policy-only profile rejected: %v", err)
	}
}

func TestValidatePolicyRejections(t *testing.T) {
	cases := map[string]func(*SubscriberProfile){
		"policy no dnn": func(p *SubscriberProfile) { p.Policy = []PolicyRule{{Slice: Slice{Sst: 1, Sd: "010203"}}} },
		"policy lone gbr": func(p *SubscriberProfile) {
			p.Policy = []PolicyRule{{Slice: Slice{Sst: 1, Sd: "010203"}, Dnn: "x", GbrUp: "5 Mbps"}}
		},
		"policy dup rule": func(p *SubscriberProfile) {
			r := PolicyRule{Slice: Slice{Sst: 1, Sd: "010203"}, Dnn: "internet"}
			p.Policy = []PolicyRule{r, r}
		},
		"policy bad slice": func(p *SubscriberProfile) { p.Policy = []PolicyRule{{Slice: Slice{Sst: 9}, Dnn: "internet"}} },
	}
	for name, mut := range cases {
		p := validProfile()
		mut(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: expected rejection, got nil", name)
		}
	}
}

func TestValidateAcceptsReference(t *testing.T) {
	if err := validProfile().Validate(); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}
}

func TestValidateRejections(t *testing.T) {
	cases := map[string]func(*SubscriberProfile){
		"bad supi":           func(p *SubscriberProfile) { p.Supi = "001010000000001" },
		"bad plmn":           func(p *SubscriberProfile) { p.ServingPlmn = "xx" },
		"no default slice":   func(p *SubscriberProfile) { p.DefaultSlices = nil },
		"lone ue ambr":       func(p *SubscriberProfile) { p.UeAmbrDown = "" },
		"bad sd":             func(p *SubscriberProfile) { p.DefaultSlices[0].Sd = "12345" },
		"bad charging chars": func(p *SubscriberProfile) { p.ChargingChars = "zzzz" },
		"unknown slice":      func(p *SubscriberProfile) { p.Sessions[0].Slice = Slice{Sst: 9} },
		"duplicate session":  func(p *SubscriberProfile) { p.Sessions[1] = p.Sessions[0] },
		"5qi out of range":   func(p *SubscriberProfile) { p.Sessions[0].FiveQi = 0 },
		"arp out of range":   func(p *SubscriberProfile) { p.Sessions[0].ArpPriority = 16 },
		"lone session ambr":  func(p *SubscriberProfile) { p.Sessions[0].SessionAmbrDown = "" },
		"missing dnn":        func(p *SubscriberProfile) { p.Sessions[0].Dnn = "" },
	}
	for name, mutate := range cases {
		p := validProfile()
		mutate(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: expected rejection, got nil", name)
		}
	}
}

func TestToAmData(t *testing.T) {
	am := ToAmData(validProfile())
	if am.Nssai == nil || am.Nssai.DefaultSingleNssais == nil {
		t.Fatal("default nssai missing")
	}
	def := *am.Nssai.DefaultSingleNssais
	if len(def) != 1 || def[0].Sst != 1 || def[0].Sd == nil || *def[0].Sd != "010203" {
		t.Fatalf("default nssai wrong: %+v", def)
	}
	if am.Nssai.SingleNssais == nil || len(*am.Nssai.SingleNssais) != 1 || (*am.Nssai.SingleNssais)[0].Sst != 2 {
		t.Fatalf("extra nssai wrong: %+v", am.Nssai.SingleNssais)
	}
	if am.SubscribedUeAmbr == nil || string(am.SubscribedUeAmbr.Uplink) != "1 Gbps" || string(am.SubscribedUeAmbr.Downlink) != "2 Gbps" {
		t.Fatalf("ue ambr wrong: %+v", am.SubscribedUeAmbr)
	}

	p := validProfile()
	p.UeAmbrUp, p.UeAmbrDown = "", ""
	if ToAmData(p).SubscribedUeAmbr != nil {
		t.Fatal("ambr should be omitted when unset")
	}
}

func TestToSmDataWireShape(t *testing.T) {
	body, err := ToSmData(validProfile())
	if err != nil {
		t.Fatal(err)
	}
	if len(body) != 2 {
		t.Fatalf("expected 2 sm-data entries (one per slice), got %d", len(body))
	}

	// Slice 1-010203 carries internet + ims.
	first := body[0]
	nssai := first["singleNssai"].(map[string]interface{})
	if nssai["sst"].(float64) != 1 || nssai["sd"].(string) != "010203" {
		t.Fatalf("singleNssai wrong: %v", nssai)
	}
	dnns := first["dnnConfigurations"].(map[string]interface{})
	if len(dnns) != 2 {
		t.Fatalf("expected internet+ims, got %v", dnns)
	}

	internet := dnns["internet"].(map[string]interface{})
	qos := internet["5gQosProfile"].(map[string]interface{})
	if qos["5qi"].(float64) != 9 {
		t.Fatalf("5qi wrong: %v", qos)
	}
	if qos["arp"].(map[string]interface{})["priorityLevel"].(float64) != 8 {
		t.Fatalf("arp wrong: %v", qos)
	}
	ambr := internet["sessionAmbr"].(map[string]interface{})
	if ambr["uplink"] != "200 Mbps" || ambr["downlink"] != "400 Mbps" {
		t.Fatalf("sessionAmbr wrong: %v", ambr)
	}
	// Fallback rule: internet has no own chargingChars → profile default.
	if internet["3gppChargingCharacteristics"] != "0400" {
		t.Fatalf("charging fallback wrong: %v", internet["3gppChargingCharacteristics"])
	}
	// ims sets its own.
	ims := dnns["ims"].(map[string]interface{})
	if ims["3gppChargingCharacteristics"] != "0800" {
		t.Fatalf("per-session charging wrong: %v", ims["3gppChargingCharacteristics"])
	}
	if _, ok := ims["sessionAmbr"]; ok {
		t.Fatal("sessionAmbr should be omitted when unset")
	}
}

// TestSmfSelSynthesisConsistency is the §4 invariant: smf-selection is
// derived from the same session rows as sm-data, so slice keys and DNN
// sets must match exactly.
func TestSmfSelSynthesisConsistency(t *testing.T) {
	p := validProfile()
	smfSel := ToSmfSelData(p)
	if smfSel.SubscribedSnssaiInfos == nil {
		t.Fatal("no snssai infos")
	}
	infos := *smfSel.SubscribedSnssaiInfos

	smData, err := ToSmData(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(infos) != len(smData) {
		t.Fatalf("slice count mismatch: smf-sel %d vs sm-data %d", len(infos), len(smData))
	}
	for _, entry := range smData {
		nssai := entry["singleNssai"].(map[string]interface{})
		key := Slice{Sst: int(nssai["sst"].(float64))}
		if sd, ok := nssai["sd"].(string); ok {
			key.Sd = sd
		}
		info, ok := infos[key.Key()]
		if !ok {
			t.Fatalf("smf-sel missing slice %s", key.Key())
		}
		wantDnns := entry["dnnConfigurations"].(map[string]interface{})
		if info.DnnInfos == nil || len(*info.DnnInfos) != len(wantDnns) {
			t.Fatalf("slice %s: dnn count mismatch", key.Key())
		}
		for _, di := range *info.DnnInfos {
			if _, ok := wantDnns[di.Dnn]; !ok {
				t.Fatalf("slice %s: smf-sel dnn %q not in sm-data", key.Key(), di.Dnn)
			}
		}
	}
}

// The wire shape must round-trip as stable JSON — the reconciler diffs
// serialized documents.
func TestSmDataDeterministic(t *testing.T) {
	a, _ := ToSmData(validProfile())
	b, _ := ToSmData(validProfile())
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if string(ja) != string(jb) {
		t.Fatal("ToSmData not deterministic")
	}
}
