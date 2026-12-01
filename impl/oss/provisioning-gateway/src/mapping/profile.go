// Package mapping implements the field map authored in
// mapping/sid-to-nrm.md: SID ABE → TMF664 characteristic →
// TS 29.505/29.503 dataset → Nudr write. The SubscriberProfile here is
// the gateway's internal, already-validated form of a TMF664 activate —
// the north side fills it from resourceFunction characteristics, the
// south side persists what the mappers derive from it.
package mapping

import (
	"errors"
	"fmt"
	"regexp"
)

// Slice identifies an S-NSSAI (sid-to-nrm.md §2/§3).
type Slice struct {
	Sst int    // 0..255
	Sd  string // 6 hex chars, optional ("" = no SD)
}

// Key renders the S-NSSAI in the map-key form used by
// SmfSelectionSubscriptionData.subscribedSnssaiInfos ("<sst>-<sd>" or
// "<sst>").
func (s Slice) Key() string {
	if s.Sd == "" {
		return fmt.Sprintf("%d", s.Sst)
	}
	return fmt.Sprintf("%d-%s", s.Sst, s.Sd)
}

// Session is one DNN on one slice (sid-to-nrm.md §3): the unit the
// sm-data dnnConfigurations map is keyed by.
type Session struct {
	Slice           Slice
	Dnn             string
	SessionAmbrUp   string // e.g. "200 Mbps" (TS 29.571 BitRate)
	SessionAmbrDown string
	FiveQi          int // 5QI, 1..255
	ArpPriority     int // 1..15
	// ARP pre-emption (TS 29.571 Arp): capability MAY_PREEMPT|NOT_PREEMPT,
	// vulnerability PREEMPTABLE|NOT_PREEMPTABLE. Empty = the conservative
	// defaults (NOT_PREEMPT / NOT_PREEMPTABLE).
	ArpPreemptCap  string
	ArpPreemptVuln string
	ChargingChars  string // 3gppChargingCharacteristics, 4 hex chars; "" = profile default
	// Mission-critical / priority provisioning for FRMCS railway
	// subscribers (sid-to-nrm.md §3a). Mps writes the Multimedia
	// Priority Service indicator (TS 23.501 §5.16.6 — the SMF elevates
	// the default-flow ARP); McServiceIds carries the subscriber's MC
	// service identities (TS 23.280 §8). Both land in the sm-data
	// dnnConfigurations[dnn].missionCritical object the core reads.
	Mps          bool
	McServiceIds []string
}

// PolicyRule is one per-DNN SM policy-control entry (TS 29.519
// SmPolicyDnnData): the operator's declaration of which services are
// allowed on a DNN, the guaranteed bit-rate authorized for it, and
// whether its traffic is online/offline charged. The PCF reads this
// per-SUPI policy data (Nudr_DataRepository policy-data, TS 29.519 §5)
// and folds it into the SmPolicyDecision the SMF compiles into the
// session's PDR/QER/URR set — so this is where "which service is
// QoS-metered / charged" is provisioned, without ever touching a
// runtime PFCP rule directly (sid-to-nrm.md §7).
type PolicyRule struct {
	Slice           Slice
	Dnn             string
	AllowedServices []string // service/app identifiers permitted on the DNN
	GbrUp           string   // authorized GBR uplink (TS 29.571 BitRate); "" = non-GBR
	GbrDown         string   // authorized GBR downlink; set together with GbrUp
	Online          bool     // online (quota, Nchf converged charging) metering
	Offline         bool     // offline (CDR) metering
}

// Auth is the AuthenticationSubscription material for the SUPI
// (TS 29.505 §6.1.6.2.7 — the long-term key set backing 5G-AKA,
// TS 33.501 §6.1). Provisioned via the UDR's OAM PUT (3GPP leaves
// auth creation to the OAM domain; the gateway is that domain's
// writer). K/OPc are carried verbatim into encPermanentKey/encOpcKey —
// in production they arrive pre-encrypted from the SIM vendor feed
// (sid-to-nrm.md §6); the gateway never derives or decrypts them.
type Auth struct {
	Method string // 5G_AKA | EAP_AKA_PRIME | EAP_TLS (TS 29.505 §6.1.6.3.5)
	K      string // encPermanentKey — 128-bit Milenage K, 32 hex (TS 35.205 §5)
	// OpType selects how Opc is interpreted (TS 35.206 §4.1):
	//   OPC (default) — Opc is the per-subscriber OPc, stored verbatim.
	//   OP            — Opc holds the operator-wide OP; the gateway derives
	//                   OPc = AES_K(OP) ⊕ OP and stores that (the UDR/UDM
	//                   only ever hold OPc, TS 29.505).
	OpType      string // OPC | OP; "" = OPC
	Opc         string // OPc or OP per OpType — 32 hex (TS 35.205 §8.3)
	Sqn         string // 48-bit SQN as 12 hex (TS 33.102 §C.1); "" = start at zero
	Amf         string // authenticationManagementField — 16 bits, 4 hex (TS 33.102 §6.3.2)
	AlgorithmId string // Milenage cipher selector (TS 35.205/35.206); "" = default
}

// IMSIfc is one Initial Filter Criteria row for the IMS service
// profile (TS 29.228 Annex B, reduced to the Method+SessionCase SPT
// model the mmt-ims-core S-CSCF evaluates): ascending Priority; a
// matching initial request is routed to AS over ISC.
type IMSIfc struct {
	Priority    int    // evaluation order, ascending
	Method      string // trigger SIP method ("INVITE", "MESSAGE", …)
	SessionCase int    // 0 = originating, 1 = terminating
	AS          string // Application Server SIP URI
}

// IMS is the IMS (HSS/Cx) side of a subscription — TS 23.003 §13
// identity model: one IMPI (NAI) owning an implicit registration set
// of IMPUs (SIP/tel URIs). Provisioned to the IMS HSS alongside the
// 5GC datasets; the Milenage key set is SHARED with the 5G side
// (profile.Auth) — IMS-AKA (TS 33.203) and 5G-AKA run off the same
// K/OPc in this deployment, so an `ims` characteristic REQUIRES the
// `auth` characteristic in the same activation.
type IMS struct {
	IMPI   string   // "001010000000001@ims.mnc001.mcc001.3gppnetwork.org"
	IMPUs  []string // IMPUs[0] is the default public identity
	MSISDN string   // E.164 for ENUM correlation, optional
	Barred []string // barred IMPUs (TS 29.228 §6.1.1 barring check)
	IFCs   []IMSIfc
}

// SubscriberProfile is everything the gateway provisions for one SUPI.
type SubscriberProfile struct {
	Supi          string  // "imsi-..."
	ServingPlmn   string  // servingPlmnId path segment, e.g. "00101"
	DefaultSlices []Slice // nssai.defaultSingleNssais
	ExtraSlices   []Slice // nssai.singleNssais beyond the defaults
	UeAmbrUp      string  // subscribedUeAmbr.uplink
	UeAmbrDown    string  // subscribedUeAmbr.downlink
	Sessions      []Session
	// ChargingChars is the profile-level fallback for sessions that do
	// not set their own (sid-to-nrm.md §3 fallback rule).
	ChargingChars string
	// Auth, when present, provisions the AuthenticationSubscription
	// (sid-to-nrm.md §6). Optional: connectivity-only re-activations
	// leave the existing credentials untouched.
	Auth *Auth
	// Policy, when present, provisions the per-subscriber SM Policy Data
	// (TS 29.519 §5) the PCF consumes — the per-service QoS/charging
	// control layer (sid-to-nrm.md §7). Independent of Sessions: an
	// operator can attach or revise policy on an already-provisioned
	// subscriber without rewriting its connectivity datasets.
	Policy []PolicyRule
	// IMS, when present, provisions the IMS subscription into the
	// IMS core's HSS (sid-to-nrm.md §3b). Requires Auth — the HSS
	// stores the same Milenage key set for IMS-AKA.
	IMS *IMS
}

var (
	supiRe = regexp.MustCompile(`^(imsi|nai|gci|gli)-.+$`)
	plmnRe = regexp.MustCompile(`^[0-9]{5,6}$`)
	sdRe   = regexp.MustCompile(`^[0-9A-Fa-f]{6}$`)
	ccRe   = regexp.MustCompile(`^[0-9A-Fa-f]{4}$`)
	keyRe  = regexp.MustCompile(`^[0-9A-Fa-f]{32}$`) // 128-bit K/OPc as hex
	sqnRe  = regexp.MustCompile(`^[0-9A-Fa-f]{12}$`) // 48-bit SQN as hex
	amfRe  = regexp.MustCompile(`^[0-9A-Fa-f]{4}$`)  // 16-bit AMF as hex
	impiRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+$`) // NAI (TS 23.003 §13.3)
	impuRe = regexp.MustCompile(`^(sip:|tel:)\S+$`)  // IMPU (TS 23.003 §13.4)
)

// Validate rejects profiles the mappers cannot faithfully persist.
// Every rule corresponds to a row constraint in sid-to-nrm.md.
func (p SubscriberProfile) Validate() error {
	if !supiRe.MatchString(p.Supi) {
		return fmt.Errorf("mapping: supi %q not in TS 29.571 form", p.Supi)
	}
	if !plmnRe.MatchString(p.ServingPlmn) {
		return fmt.Errorf("mapping: servingPlmn %q must be 5-6 digits", p.ServingPlmn)
	}
	// A profile must provision something. Connectivity (sessions) requires
	// its am-data nssai; a policy- or auth-only re-activation does not
	// (it converges just the SM Policy Data / credentials without
	// touching am-data, so it needs no default slice of its own).
	if len(p.Sessions) == 0 && len(p.Policy) == 0 && p.Auth == nil && p.IMS == nil {
		return errors.New("mapping: profile provisions nothing (need sessions, policy, auth, or ims)")
	}
	if len(p.Sessions) > 0 && len(p.DefaultSlices) == 0 {
		return errors.New("mapping: sessions require at least one default slice (am-data nssai)")
	}
	if (p.UeAmbrUp == "") != (p.UeAmbrDown == "") {
		return errors.New("mapping: ueAmbr uplink/downlink must be set together")
	}
	for _, s := range append(append([]Slice{}, p.DefaultSlices...), p.ExtraSlices...) {
		if s.Sst < 0 || s.Sst > 255 {
			return fmt.Errorf("mapping: sst %d out of range", s.Sst)
		}
		if s.Sd != "" && !sdRe.MatchString(s.Sd) {
			return fmt.Errorf("mapping: sd %q must be 6 hex chars", s.Sd)
		}
	}
	if p.ChargingChars != "" && !ccRe.MatchString(p.ChargingChars) {
		return fmt.Errorf("mapping: chargingChars %q must be 4 hex chars", p.ChargingChars)
	}
	seen := map[string]bool{}
	for i, sess := range p.Sessions {
		if sess.Dnn == "" {
			return fmt.Errorf("mapping: session %d: dnn required", i)
		}
		key := sess.Slice.Key() + "/" + sess.Dnn
		if seen[key] {
			return fmt.Errorf("mapping: duplicate session %s", key)
		}
		seen[key] = true
		if !p.sliceKnown(sess.Slice) {
			return fmt.Errorf("mapping: session %s uses slice not in am-data nssai", key)
		}
		if sess.FiveQi < 1 || sess.FiveQi > 255 {
			return fmt.Errorf("mapping: session %s: 5qi %d out of range", key, sess.FiveQi)
		}
		if sess.ArpPriority < 1 || sess.ArpPriority > 15 {
			return fmt.Errorf("mapping: session %s: arp priority %d out of range", key, sess.ArpPriority)
		}
		if (sess.SessionAmbrUp == "") != (sess.SessionAmbrDown == "") {
			return fmt.Errorf("mapping: session %s: sessionAmbr up/down must be set together", key)
		}
		if sess.ChargingChars != "" && !ccRe.MatchString(sess.ChargingChars) {
			return fmt.Errorf("mapping: session %s: chargingChars must be 4 hex chars", key)
		}
		if err := validArp(sess.ArpPreemptCap, sess.ArpPreemptVuln); err != nil {
			return fmt.Errorf("mapping: session %s: %w", key, err)
		}
	}
	seenPolicy := map[string]bool{}
	for i, r := range p.Policy {
		if r.Dnn == "" {
			return fmt.Errorf("mapping: policy %d: dnn required", i)
		}
		if r.Slice.Sst < 0 || r.Slice.Sst > 255 {
			return fmt.Errorf("mapping: policy %d: sst %d out of range", i, r.Slice.Sst)
		}
		if r.Slice.Sd != "" && !sdRe.MatchString(r.Slice.Sd) {
			return fmt.Errorf("mapping: policy %d: sd %q must be 6 hex chars", i, r.Slice.Sd)
		}
		key := r.Slice.Key() + "/" + r.Dnn
		if seenPolicy[key] {
			return fmt.Errorf("mapping: duplicate policy rule %s", key)
		}
		seenPolicy[key] = true
		// When the same request also declares the allowed nssai, keep the
		// policy consistent with it; a policy-only request carries no
		// am-data nssai, so there is nothing to cross-check against.
		if len(p.DefaultSlices) > 0 && !p.sliceKnown(r.Slice) {
			return fmt.Errorf("mapping: policy %s uses slice not in am-data nssai", key)
		}
		if (r.GbrUp == "") != (r.GbrDown == "") {
			return fmt.Errorf("mapping: policy %s: gbr up/down must be set together", key)
		}
	}
	if p.Auth != nil {
		if err := p.Auth.validate(); err != nil {
			return err
		}
	}
	if p.IMS != nil {
		if err := p.IMS.validate(p.Auth != nil); err != nil {
			return err
		}
	}
	return nil
}

// validate the IMS block. hasAuth mirrors the shared-key-set rule in
// the IMS doc comment: no credentials, no HSS row.
func (m IMS) validate(hasAuth bool) error {
	if !hasAuth {
		return errors.New("mapping: ims requires the auth characteristic (the HSS stores the same Milenage key set for IMS-AKA)")
	}
	if !impiRe.MatchString(m.IMPI) {
		return fmt.Errorf("mapping: ims impi %q not in NAI form (TS 23.003 §13.3)", m.IMPI)
	}
	if len(m.IMPUs) == 0 {
		return errors.New("mapping: ims requires at least one impu (TS 23.003 §13.4)")
	}
	for _, u := range append(append([]string{}, m.IMPUs...), m.Barred...) {
		if !impuRe.MatchString(u) {
			return fmt.Errorf("mapping: ims impu %q must be a sip: or tel: URI", u)
		}
	}
	for i, f := range m.IFCs {
		if f.SessionCase != 0 && f.SessionCase != 1 {
			return fmt.Errorf("mapping: ims ifc %d: sessionCase must be 0 (orig) or 1 (term)", i)
		}
		if f.AS == "" || !impuRe.MatchString(f.AS) {
			return fmt.Errorf("mapping: ims ifc %d: as must be a sip: URI", i)
		}
		if f.Method == "" {
			return fmt.Errorf("mapping: ims ifc %d: method required", i)
		}
	}
	return nil
}

// validArp checks the TS 29.571 Arp enumerations (empty = mapper default).
func validArp(cap, vuln string) error {
	switch cap {
	case "", "MAY_PREEMPT", "NOT_PREEMPT":
	default:
		return fmt.Errorf("arpPreemptCap %q must be MAY_PREEMPT|NOT_PREEMPT", cap)
	}
	switch vuln {
	case "", "PREEMPTABLE", "NOT_PREEMPTABLE":
	default:
		return fmt.Errorf("arpPreemptVuln %q must be PREEMPTABLE|NOT_PREEMPTABLE", vuln)
	}
	return nil
}

func (a Auth) validate() error {
	switch a.Method {
	case "5G_AKA", "EAP_AKA_PRIME", "EAP_TLS":
	default:
		return fmt.Errorf("mapping: auth method %q must be 5G_AKA|EAP_AKA_PRIME|EAP_TLS", a.Method)
	}
	if a.K == "" {
		return errors.New("mapping: auth: k (permanent key) required")
	}
	if !keyRe.MatchString(a.K) {
		return errors.New("mapping: auth: k must be 32 hex chars (128-bit, TS 35.205 §5)")
	}
	switch a.OpType {
	case "", "OPC", "OP":
	default:
		return fmt.Errorf("mapping: auth: opType %q must be OPC|OP", a.OpType)
	}
	if a.Opc != "" && !keyRe.MatchString(a.Opc) {
		return errors.New("mapping: auth: op/opc must be 32 hex chars (TS 35.205 §8.3)")
	}
	if a.OpType == "OP" && a.Opc == "" {
		return errors.New("mapping: auth: opType OP requires the OP value")
	}
	if a.Sqn != "" && !sqnRe.MatchString(a.Sqn) {
		return errors.New("mapping: auth: sqn must be 12 hex chars (48-bit, TS 33.102 §C.1)")
	}
	if a.Amf != "" && !amfRe.MatchString(a.Amf) {
		return errors.New("mapping: auth: amf must be 4 hex chars (TS 33.102 §6.3.2)")
	}
	return nil
}

func (p SubscriberProfile) sliceKnown(s Slice) bool {
	for _, d := range p.DefaultSlices {
		if d == s {
			return true
		}
	}
	for _, e := range p.ExtraSlices {
		if e == s {
			return true
		}
	}
	return false
}
