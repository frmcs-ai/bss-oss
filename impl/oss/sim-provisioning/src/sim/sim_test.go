package sim

import "testing"

func base() Profile {
	return Profile{
		ICCID: "8988211000000000001", IMSI: "001011234560001", MCC: "001", MNC: "01",
		K: "465b5ce8b199b49faa5f0a2ee238a6bc", OpType: "OPC", Opc: "e8ed289deba952e4283b54e88e6183ca",
		RoutingIndicator: "0017", ProtectionScheme: "A", HnPublicKeyId: 27,
		HnPublicKey: "5a8d38864820197c3394b92613b20b91633cbd897119273bf8e4a6f4eec0a650",
	}
}

func TestValidateAccepts(t *testing.T) {
	if err := base().Validate(); err != nil {
		t.Fatalf("valid profile rejected: %v", err)
	}
}

func TestValidateRejections(t *testing.T) {
	cases := map[string]func(*Profile){
		"bad iccid":       func(p *Profile) { p.ICCID = "123" },
		"bad k":           func(p *Profile) { p.K = "zz" },
		"bad ri":          func(p *Profile) { p.RoutingIndicator = "12345" },
		"bad scheme":      func(p *Profile) { p.ProtectionScheme = "C" },
		"scheme A no key": func(p *Profile) { p.HnPublicKey = "" },
		"hnpkid range":    func(p *Profile) { p.HnPublicKeyId = 999 },
	}
	for name, mut := range cases {
		p := base()
		mut(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: expected rejection", name)
		}
	}
}

// TestUSIMProfileHasSUCIFields checks the blob carries the routing
// indicator + SUCI calc info EFs and (for opType OP) the derived OPc.
func TestUSIMProfileHasSUCIFields(t *testing.T) {
	p := base()
	u := p.USIMProfile()
	if u["ef_routing_indicator"] != "0017" {
		t.Fatalf("ef_routing_indicator = %v", u["ef_routing_indicator"])
	}
	sci, ok := u["ef_suci_calc_info"].(map[string]any)
	if !ok || sci["protection_scheme_id"] != 1 || sci["home_network_public_key_id"] != 27 {
		t.Fatalf("ef_suci_calc_info wrong: %v", u["ef_suci_calc_info"])
	}
	// OpType OP → OPc derived (TS 35.208 Set 1: K, OP → OPc).
	p2 := base()
	p2.OpType = "OP"
	p2.Opc = "cdc202d5123e20f62b6d676ac72cb318"
	if got := p2.USIMProfile()["opc"]; got != "cd63cb71954a9f4e48a5994e37a02baf" {
		t.Fatalf("OP→OPc in blob = %v, want cd63cb71954a9f4e48a5994e37a02baf", got)
	}
}

func TestStoreUpsertAndState(t *testing.T) {
	s := NewStore()
	s.Put(base())
	if p, ok := s.Get(base().ICCID); !ok || p.State != "CREATED" {
		t.Fatalf("initial state = %v", p.State)
	}
	if _, err := s.SetState(base().ICCID, "INSTALLED"); err != nil {
		t.Fatalf("SetState: %v", err)
	}
	if p, _ := s.Get(base().ICCID); p.State != "INSTALLED" {
		t.Fatalf("state after transition = %v", p.State)
	}
	if r := base().Redacted(); r.K != "***REDACTED***" || r.Opc != "***REDACTED***" {
		t.Fatalf("redaction failed: %+v", r)
	}
}
