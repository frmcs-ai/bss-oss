package mapping

import "testing"

// TestToSmDataMissionCritical — a session provisioned with MPS + MC
// service identities emits the sm-data dnnConfigurations[dnn].
// missionCritical object exactly as the 5G core reads it
// (mmt-studio-5g6g-ha nf/smf DnnConfig.missionCritical): mps + the
// mcServiceIds list. Ordinary sessions omit it.
func TestToSmDataMissionCritical(t *testing.T) {
	p := SubscriberProfile{
		Supi:          "imsi-001010000007007",
		ServingPlmn:   "00101",
		DefaultSlices: []Slice{{Sst: 1, Sd: "0107a0"}},
		Sessions: []Session{
			{
				Slice: Slice{Sst: 1, Sd: "0107a0"}, Dnn: "frmcs",
				SessionAmbrUp: "200 Mbps", SessionAmbrDown: "200 Mbps",
				FiveQi: 9, ArpPriority: 8,
				Mps: true, McServiceIds: []string{"sip:cab.train7@rail.example"},
			},
			{Slice: Slice{Sst: 1, Sd: "0107a0"}, Dnn: "internet", FiveQi: 9, ArpPriority: 8}, // ordinary
		},
	}
	if err := p.Validate(); err != nil {
		t.Fatalf("profile invalid: %v", err)
	}
	body, err := ToSmData(p)
	if err != nil {
		t.Fatal(err)
	}
	dnns := body[0]["dnnConfigurations"].(map[string]interface{})

	frmcs := dnns["frmcs"].(map[string]interface{})
	mc, ok := frmcs["missionCritical"].(map[string]interface{})
	if !ok {
		t.Fatalf("frmcs DNN must carry missionCritical, got %v", frmcs)
	}
	if mc["mps"] != true {
		t.Fatalf("mps = %v, want true (TS 23.501 §5.16.6)", mc["mps"])
	}
	ids := mc["mcServiceIds"].([]interface{})
	if len(ids) != 1 || ids[0] != "sip:cab.train7@rail.example" {
		t.Fatalf("mcServiceIds = %v, want the cab MC identity (TS 23.280 §8)", ids)
	}

	// Ordinary session must NOT carry missionCritical (byte-identical
	// to the non-MC path).
	internet := dnns["internet"].(map[string]interface{})
	if _, ok := internet["missionCritical"]; ok {
		t.Fatalf("ordinary DNN must omit missionCritical, got %v", internet["missionCritical"])
	}
}
