package mapping

import (
	"crypto/aes"
	"encoding/hex"
	"encoding/json"
	"fmt"

	common "github.com/makemytechnology/mmt-studio-core/codecs/gen/sbi/common"
	nudr "github.com/makemytechnology/mmt-studio-core/codecs/gen/sbi/nudr_datarepository"
)

// makeOPc derives the per-subscriber OPc from the operator-wide OP and
// the subscriber key K: OPc = AES_K(OP) ⊕ OP (TS 35.206 §4.1).
func makeOPc(k, op []byte) ([]byte, error) {
	if len(k) != 16 || len(op) != 16 {
		return nil, fmt.Errorf("mapping: k/op must be 16 bytes for OPc derivation")
	}
	c, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 16)
	c.Encrypt(out, op)
	for i := range out {
		out[i] ^= op[i]
	}
	return out, nil
}

// ToAmData derives the am-data document (sid-to-nrm.md §2).
//
// The Phase-1 codec profile carries nssai + subscribedUeAmbr only;
// gpsis / ratRestrictions / area restrictions activate when the codecs
// are regenerated with the full 29.503 profile — the rows stay in
// sid-to-nrm.md so nothing is silently dropped from the design.
func ToAmData(p SubscriberProfile) nudr.AccessAndMobilitySubscriptionData {
	def := make([]common.Snssai, 0, len(p.DefaultSlices))
	for _, s := range p.DefaultSlices {
		def = append(def, toSnssai(s))
	}
	out := nudr.AccessAndMobilitySubscriptionData{
		Nssai: &nudr.Nssai{DefaultSingleNssais: &def},
	}
	if len(p.ExtraSlices) > 0 {
		extra := make([]common.Snssai, 0, len(p.ExtraSlices))
		for _, s := range p.ExtraSlices {
			extra = append(extra, toSnssai(s))
		}
		out.Nssai.SingleNssais = &extra
	}
	if p.UeAmbrUp != "" {
		out.SubscribedUeAmbr = &common.Ambr{
			Uplink:   common.BitRate(p.UeAmbrUp),
			Downlink: common.BitRate(p.UeAmbrDown),
		}
	}
	return out
}

// smData / dnnConfiguration are the TS 29.503 SessionManagementSubscriptionData
// wire shape (sid-to-nrm.md §3). The generated Nudr client transports
// sm-data as raw JSON ([]map[string]interface{} — the Phase-1 UDR and
// UDM forward it verbatim), so the authoritative field names live here.
type smData struct {
	SingleNssai       snssaiJSON                  `json:"singleNssai"`
	DnnConfigurations map[string]dnnConfiguration `json:"dnnConfigurations,omitempty"`
	ChargingChars     string                      `json:"3gppChargingCharacteristics,omitempty"`
}

type snssaiJSON struct {
	Sst int    `json:"sst"`
	Sd  string `json:"sd,omitempty"`
}

type dnnConfiguration struct {
	PduSessionTypes pduSessionTypes  `json:"pduSessionTypes"`
	SscModes        sscModes         `json:"sscModes"`
	QosProfile      qosProfile       `json:"5gQosProfile"`
	SessionAmbr     *ambrJSON        `json:"sessionAmbr,omitempty"`
	ChargingChars   string           `json:"3gppChargingCharacteristics,omitempty"`
	MissionCritical *missionCritical `json:"missionCritical,omitempty"`
}

// missionCritical mirrors the core's opaque sm-data extension
// (mmt-studio-5g6g-ha nf/smf DnnConfig.missionCritical): the MPS
// indicator (TS 23.501 §5.16.6) and MC service identities (TS 23.280
// §8). Omitted for ordinary subscribers so the sm-data stays
// byte-identical to the non-MC path.
type missionCritical struct {
	Mps          bool     `json:"mps,omitempty"`
	McServiceIds []string `json:"mcServiceIds,omitempty"`
}

type pduSessionTypes struct {
	DefaultSessionType  string   `json:"defaultSessionType"`
	AllowedSessionTypes []string `json:"allowedSessionTypes,omitempty"`
}

type sscModes struct {
	DefaultSscMode  string   `json:"defaultSscMode"`
	AllowedSscModes []string `json:"allowedSscModes,omitempty"`
}

type qosProfile struct {
	FiveQi int     `json:"5qi"`
	Arp    arpJSON `json:"arp"`
}

type arpJSON struct {
	PriorityLevel int    `json:"priorityLevel"`
	PreemptCap    string `json:"preemptCap"`
	PreemptVuln   string `json:"preemptVuln"`
}

type ambrJSON struct {
	Uplink   string `json:"uplink"`
	Downlink string `json:"downlink"`
}

// ToSmData derives one sm-data entry per slice that has sessions
// (sid-to-nrm.md §3), in the raw form the generated CreateSmData
// transports. The per-session chargingChars falls back to the
// profile-level value — the fallback rule from the field map.
func ToSmData(p SubscriberProfile) (nudr.CreateSmDataJSONRequestBody, error) {
	bySlice := map[string]*smData{}
	order := []string{}
	for _, sess := range p.Sessions {
		key := sess.Slice.Key()
		entry, ok := bySlice[key]
		if !ok {
			entry = &smData{
				SingleNssai:       snssaiJSON{Sst: sess.Slice.Sst, Sd: sess.Slice.Sd},
				DnnConfigurations: map[string]dnnConfiguration{},
				ChargingChars:     p.ChargingChars,
			}
			bySlice[key] = entry
			order = append(order, key)
		}
		cc := sess.ChargingChars
		if cc == "" {
			cc = p.ChargingChars
		}
		// ARP pre-emption: session-provided, defaulting to the
		// conservative pair (TS 29.571 Arp).
		pc, pv := sess.ArpPreemptCap, sess.ArpPreemptVuln
		if pc == "" {
			pc = "NOT_PREEMPT"
		}
		if pv == "" {
			pv = "NOT_PREEMPTABLE"
		}
		dc := dnnConfiguration{
			PduSessionTypes: pduSessionTypes{
				DefaultSessionType:  "IPV4V6",
				AllowedSessionTypes: []string{"IPV4", "IPV6", "IPV4V6"},
			},
			SscModes:      sscModes{DefaultSscMode: "SSC_MODE_1"},
			QosProfile:    qosProfile{FiveQi: sess.FiveQi, Arp: arpJSON{PriorityLevel: sess.ArpPriority, PreemptCap: pc, PreemptVuln: pv}},
			ChargingChars: cc,
		}
		if sess.SessionAmbrUp != "" {
			dc.SessionAmbr = &ambrJSON{Uplink: sess.SessionAmbrUp, Downlink: sess.SessionAmbrDown}
		}
		if sess.Mps || len(sess.McServiceIds) > 0 {
			dc.MissionCritical = &missionCritical{Mps: sess.Mps, McServiceIds: sess.McServiceIds}
		}
		entry.DnnConfigurations[sess.Dnn] = dc
	}

	out := make(nudr.CreateSmDataJSONRequestBody, 0, len(order))
	for _, key := range order {
		raw, err := json.Marshal(bySlice[key])
		if err != nil {
			return nil, fmt.Errorf("mapping: marshal sm-data %s: %w", key, err)
		}
		var m map[string]interface{}
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("mapping: reshape sm-data %s: %w", key, err)
		}
		out = append(out, m)
	}
	return out, nil
}

// ToSmfSelData synthesizes smf-selection from the sessions
// (sid-to-nrm.md §4). Never characterized independently: deriving it
// here from the same rows that produced sm-data is what guarantees the
// two datasets cannot diverge.
func ToSmfSelData(p SubscriberProfile) nudr.SmfSelectionSubscriptionData {
	infos := map[string]nudr.SnssaiInfo{}
	for _, sess := range p.Sessions {
		key := sess.Slice.Key()
		info := infos[key]
		dnns := []nudr.DnnInfo{}
		if info.DnnInfos != nil {
			dnns = *info.DnnInfos
		}
		dnns = append(dnns, nudr.DnnInfo{Dnn: sess.Dnn})
		info.DnnInfos = &dnns
		infos[key] = info
	}
	if len(infos) == 0 {
		return nudr.SmfSelectionSubscriptionData{}
	}
	return nudr.SmfSelectionSubscriptionData{SubscribedSnssaiInfos: &infos}
}

// EffectiveOpc returns the OPc every southbound consumer stores
// (the UDR per TS 29.505; the IMS HSS identically). When the
// operator keyed in the operator-wide OP instead, derive the
// per-subscriber OPc = AES_K(OP) ⊕ OP (TS 35.206 §4.1) so the write
// is always an OPc. Bad hex is impossible — Validate() has already
// checked K/OP are 32 hex.
func EffectiveOpc(a Auth) string {
	if a.OpType != "OP" {
		return a.Opc
	}
	k, kerr := hex.DecodeString(a.K)
	op, operr := hex.DecodeString(a.Opc)
	if kerr != nil || operr != nil {
		return a.Opc
	}
	opc, err := makeOPc(k, op)
	if err != nil {
		return a.Opc
	}
	return hex.EncodeToString(opc)
}

// ToAuthSubscription derives the AuthenticationSubscription document
// (sid-to-nrm.md §6) for the UDR's OAM provisioning PUT. Key material
// is copied verbatim into the enc* fields — encryption is upstream's
// concern (SIM vendor feed in production; plain dev keys in the lab).
func ToAuthSubscription(a Auth) nudr.AuthenticationSubscription {
	out := nudr.AuthenticationSubscription{
		AuthenticationMethod: nudr.AuthMethod(a.Method),
	}
	if a.K != "" {
		v := a.K
		out.EncPermanentKey = &v
	}
	if a.Opc != "" {
		v := EffectiveOpc(a)
		out.EncOpcKey = &v
	}
	if a.Amf != "" {
		v := a.Amf
		out.AuthenticationManagementField = &v
	}
	if a.AlgorithmId != "" {
		v := a.AlgorithmId
		out.AlgorithmId = &v
	}
	if a.Sqn != "" {
		scheme := nudr.SequenceNumberSqnScheme("GENERAL")
		sqn := a.Sqn
		out.SequenceNumber = &nudr.SequenceNumber{SqnScheme: &scheme, Sqn: &sqn}
	}
	return out
}

// ToSmPolicyData derives the per-subscriber SM Policy Data document
// (TS 29.519 §5: SmPolicyData → smPolicySnssaiData[snssai] →
// smPolicyDnnData[dnn]) the UDR stores for the PCF. Each PolicyRule
// becomes one DNN entry under its slice — allowedServices (which
// services are permitted), the authorized GBR, and the online/offline
// charging switches. The PCF reads this and folds it into the
// SmPolicyDecision the SMF compiles into the session's PDR/QER/URR set
// (sid-to-nrm.md §7): the OSS provisions the policy intent, never the
// runtime PFCP rules.
func ToSmPolicyData(p SubscriberProfile) nudr.SmPolicyData {
	bySlice := map[string]nudr.SmPolicySnssaiData{}
	for _, r := range p.Policy {
		key := r.Slice.Key()
		entry, ok := bySlice[key]
		if !ok {
			entry = nudr.SmPolicySnssaiData{
				Snssai:          toSnssai(r.Slice),
				SmPolicyDnnData: &map[string]nudr.SmPolicyDnnData{},
			}
			bySlice[key] = entry
		}
		dnnData := nudr.SmPolicyDnnData{Dnn: r.Dnn}
		if len(r.AllowedServices) > 0 {
			svc := append([]string(nil), r.AllowedServices...)
			dnnData.AllowedServices = &svc
		}
		if r.GbrUp != "" {
			up := common.BitRate(r.GbrUp)
			down := common.BitRate(r.GbrDown)
			dnnData.GbrUl = &up
			dnnData.GbrDl = &down
		}
		if r.Online {
			v := true
			dnnData.Online = &v
		}
		if r.Offline {
			v := true
			dnnData.Offline = &v
		}
		(*entry.SmPolicyDnnData)[r.Dnn] = dnnData
	}
	return nudr.SmPolicyData{SmPolicySnssaiData: bySlice}
}

func toSnssai(s Slice) common.Snssai {
	out := common.Snssai{Sst: s.Sst}
	if s.Sd != "" {
		sd := s.Sd
		out.Sd = &sd
	}
	return out
}
