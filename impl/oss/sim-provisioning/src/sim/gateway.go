package sim

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// initialSqn is the starting 48-bit sequence number (TS 33.102 §C.1, 12
// hex) provisioned into the UDR auth-subscription; the UDM advances it per
// authentication.
const initialSqn = "000000000000"

// Gateway pushes a SIM profile's long-term credentials to the UDR as an
// AuthenticationSubscription, by POSTing an auth-only TMF664 resource
// function to the provisioning-gateway. The gateway is the single writer
// of UDR auth material (it derives OPc from OP and calls Nudr); this
// service just hands it the credentials the SIM was personalized with.
//
// Only the credential half of a SIM crosses to the UDR: K → encPermanentKey,
// OP/OPc → encOpcKey, plus the SUPI/PLMN it is filed under. The SUCI-related
// USIM fields (routing indicator, SUCI calc info) have no UDR target and
// stay SIM-side (they live on the card, de-concealed network-side by the
// SIDF, not stored per-subscriber in the UDR).
type Gateway struct {
	url string
	hc  *http.Client
}

// NewGateway builds a client against the gateway base URL (e.g.
// http://provisioning-gateway.bss-oss.svc.cluster.local:8080). An empty
// URL disables the push (ProvisionAuth returns a clear error).
func NewGateway(url string) *Gateway {
	return &Gateway{url: url, hc: &http.Client{Timeout: 10 * time.Second}}
}

// DefaultConnectivity is the default am-data slice + DNN session seeded
// for a test UE, mirroring the SA tester's canonical lab seed
// (mmt-studio-sa-tester/config/baseline.yaml — the source of truth for
// the seeded core the tester registers against). Slice eMBB (sst=1,
// sd=000001), DNN "internet" @ 5QI 9, session/UE-AMBR 100 Mbps DL /
// 50 Mbps UL. The PLMN comes from the SIM profile, not from here.
var DefaultConnectivity = struct {
	Sst          int
	Sd           string
	Dnn          string
	FiveQi       int
	ArpPriority  int
	UeAmbrUp     string
	UeAmbrDown   string
	SessAmbrUp   string
	SessAmbrDown string
}{
	Sst: 1, Sd: "000001", Dnn: "internet", FiveQi: 9, ArpPriority: 8,
	UeAmbrUp: "50 Mbps", UeAmbrDown: "100 Mbps",
	SessAmbrUp: "50 Mbps", SessAmbrDown: "100 Mbps",
}

// Enabled reports whether a gateway URL is configured.
func (g *Gateway) Enabled() bool { return g != nil && g.url != "" }

type tmfCharacteristic struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

type tmfResourceFunction struct {
	Name                   string              `json:"name"`
	Type                   string              `json:"@type"`
	ResourceCharacteristic []tmfCharacteristic `json:"resourceCharacteristic"`
}

// ProvisionAuth writes the profile's credentials to the UDR. By default it
// sends an auth-only resource function (supi + plmn + auth), so the gateway
// writes ONLY the authentication-subscription and leaves any connectivity
// datasets untouched. When the profile sets SeedDefaultConnectivity it also
// carries a default am-data slice + one DNN session (DefaultConnectivity),
// so the gateway additionally writes am-data/sm-data/smf-selection and the
// result is an end-to-end registerable test UE. OPc derivation from OP
// happens gateway-side.
func (g *Gateway) ProvisionAuth(ctx context.Context, p Profile) error {
	if !g.Enabled() {
		return fmt.Errorf("provisioning-gateway URL not configured (set GATEWAY_URL)")
	}
	amf := p.Amf
	if amf == "" {
		amf = "8000" // TS 33.102 §6.3.2 default (5G AKA, separation bit set)
	}
	chars := []tmfCharacteristic{
		{Name: "supi", Value: p.Supi()},
		{Name: "plmn", Value: p.Plmn()},
		{Name: "auth", Value: map[string]any{
			"authenticationMethod": "5G_AKA",
			"k":                    p.K,
			"opType":               p.OpType,
			"opc":                  p.Opc,
			// The UDM needs the AMF field + a starting SQN to build the
			// Milenage 5G AV — without them generate-auth-data returns 500
			// and the UE can never authenticate.
			"amf": amf,
			"sqn": initialSqn,
		}},
	}
	if p.SeedDefaultConnectivity {
		d := DefaultConnectivity
		chars = append(chars,
			tmfCharacteristic{Name: "allowedNssai", Value: []map[string]any{
				{"sst": d.Sst, "sd": d.Sd, "default": true},
			}},
			tmfCharacteristic{Name: "ueAmbrUplink", Value: d.UeAmbrUp},
			tmfCharacteristic{Name: "ueAmbrDownlink", Value: d.UeAmbrDown},
			tmfCharacteristic{Name: "sessions", Value: []map[string]any{
				{
					"sst": d.Sst, "sd": d.Sd, "dnn": d.Dnn,
					"fiveQi": d.FiveQi, "arpPriority": d.ArpPriority,
					"sessionAmbrUplink": d.SessAmbrUp, "sessionAmbrDownlink": d.SessAmbrDown,
				},
			}},
		)
	}
	name := "sim-auth " + p.ICCID
	if p.SeedDefaultConnectivity {
		name = "sim-subscriber " + p.ICCID
	}
	rf := tmfResourceFunction{
		Name:                   name,
		Type:                   "ResourceFunction",
		ResourceCharacteristic: chars,
	}
	body, err := json.Marshal(rf)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		g.url+"/tmf-api/resourceFunctionActivation/v4/resourceFunction", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")
	req.Header.Set("accept", "application/json")
	// Provenance so the UDR write is traceable back to the SIM record.
	req.Header.Set("X-Provenance-Ref", "sim-provisioning:"+p.ICCID)
	res, err := g.hc.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		snippet, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("gateway returned %d: %s", res.StatusCode, string(snippet))
	}
	return nil
}
