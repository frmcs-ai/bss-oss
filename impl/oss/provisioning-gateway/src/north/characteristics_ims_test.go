package north

import (
	"encoding/json"
	"strings"
	"testing"
)

func char(name, value string) Characteristic {
	return Characteristic{Name: name, Value: json.RawMessage(value)}
}

// imsChars is a minimal valid ims+auth activation (the ims
// characteristic REQUIRES auth — shared Milenage key set).
func imsChars() []Characteristic {
	return []Characteristic{
		char("supi", `"imsi-001010000000001"`),
		char("plmn", `"00101"`),
		char("auth", `{"authenticationMethod":"5G_AKA",
			"k":"465B5CE8B199B49FAA5F0A2EE238A6BC",
			"opc":"CD63CB71954A9F4E48A5994E37A02BAF",
			"sqn":"000000000020","amf":"8000"}`),
		char("ims", `{"impi":"001010000000001@ims.mnc001.mcc001.3gppnetwork.org",
			"impus":["sip:alice@ims.mnc001.mcc001.3gppnetwork.org","tel:+19995550001"],
			"msisdn":"+19995550001",
			"ifc":[{"priority":0,"method":"INVITE","sessionCase":1,"as":"sip:tas.ims.local:5080"}]}`),
	}
}

func TestIMSCharacteristic(t *testing.T) {
	p, err := ProfileFromCharacteristics(imsChars())
	if err != nil {
		t.Fatal(err)
	}
	if p.IMS == nil {
		t.Fatal("IMS block missing")
	}
	if p.IMS.IMPI != "001010000000001@ims.mnc001.mcc001.3gppnetwork.org" {
		t.Fatalf("impi %q", p.IMS.IMPI)
	}
	if len(p.IMS.IMPUs) != 2 || p.IMS.IMPUs[1] != "tel:+19995550001" {
		t.Fatalf("impus %v", p.IMS.IMPUs)
	}
	if len(p.IMS.IFCs) != 1 || p.IMS.IFCs[0].SessionCase != 1 {
		t.Fatalf("ifcs %v", p.IMS.IFCs)
	}
}

// TestIMSRequiresAuth: the shared-key-set rule is enforced at
// characteristic validation, not discovered at the HSS.
func TestIMSRequiresAuth(t *testing.T) {
	chars := imsChars()
	// Drop the auth characteristic.
	var without []Characteristic
	for _, c := range chars {
		if c.Name != "auth" {
			without = append(without, c)
		}
	}
	_, err := ProfileFromCharacteristics(without)
	if err == nil || !strings.Contains(err.Error(), "auth") {
		t.Fatalf("want auth-required error, got %v", err)
	}
}

// TestIMSBadImpu: URI-shape enforcement.
func TestIMSBadImpu(t *testing.T) {
	chars := imsChars()
	for i, c := range chars {
		if c.Name == "ims" {
			chars[i] = char("ims", `{"impi":"a@b","impus":["not-a-uri"]}`)
		}
	}
	if _, err := ProfileFromCharacteristics(chars); err == nil {
		t.Fatal("want rejection for non sip:/tel: impu")
	}
}
