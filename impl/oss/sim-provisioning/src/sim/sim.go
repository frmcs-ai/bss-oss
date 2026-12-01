// Package sim is a lean eSIM-lite SIM-provisioning surface: it stores the
// per-subscriber SIM personalization (identity, credentials, and the
// SUCI-related USIM fields the UDR never holds) and renders the USIM
// personalization profile a card/eUICC is loaded with. This is the SIM
// side of the divide from the network-side UDR provisioning: the routing
// indicator (TS 23.003 §2.10, EF_Routing_Indicator) and SUCI calc info
// (TS 31.102 §4.4.11.10, EF_SUCI_Calc_Info) live on the USIM, not the UDR.
package sim

import (
	"crypto/aes"
	"encoding/hex"
	"fmt"
	"regexp"
	"sort"
	"sync"
	"time"
)

// Profile is one SIM/eUICC personalization record.
type Profile struct {
	ICCID string `json:"iccid"` // 19-20 digits (ITU-T E.118)
	IMSI  string `json:"imsi"`  // 5-15 digits (bare) — the SUPI's MSIN part
	EID   string `json:"eid,omitempty"`
	State string `json:"state"` // CREATED | RELEASED | DOWNLOADED | INSTALLED
	MCC   string `json:"mcc"`
	MNC   string `json:"mnc"`
	// Credentials. K is the Milenage key; OpType selects how Opc is read
	// (OPC = per-subscriber OPc; OP = operator-wide, OPc derived for the
	// USIM blob). Both 32 hex.
	K      string `json:"k"`
	OpType string `json:"opType"` // OPC | OP; "" = OPC
	Opc    string `json:"opc"`
	// Amf is the AuthenticationManagementField (TS 33.102 §6.3.2, 4 hex) the
	// UDM needs for Milenage f1 when building the 5G AV — a network-side auth
	// parameter (written to the UDR, not stored on the card). "" defaults to
	// "8000" (5G AKA, separation bit set). Without it the UDM's
	// generate-auth-data returns 500 and the UE can never authenticate.
	Amf string `json:"amf,omitempty"`
	// SUCI-related USIM data (TS 33.501 / 31.102).
	RoutingIndicator string `json:"routingIndicator"` // 1-4 decimal digits
	ProtectionScheme string `json:"protectionScheme"` // null | A | B
	HnPublicKeyId    int    `json:"hnPublicKeyId"`     // 0-255
	HnPublicKey      string `json:"hnPublicKey,omitempty"`
	// SeedDefaultConnectivity, when set, makes the UDR push additionally
	// write a default am-data slice + one DNN session (sm-data/smf-selection)
	// so a single SIM create yields an end-to-end registerable test UE. The
	// values come from the SA tester's baseline.yaml (see DefaultConnectivity).
	SeedDefaultConnectivity bool `json:"seedDefaultConnectivity,omitempty"`
	CreatedAt        string `json:"createdAt"`
	UpdatedAt        string `json:"updatedAt"`
	// UDR integration state: whether this SIM's credentials have been
	// pushed to the UDR as an AuthenticationSubscription (K → encPermanentKey,
	// OP/OPc → encOpcKey) via the provisioning-gateway, and the last error.
	// The SUCI-related USIM fields (routing indicator, SUCI calc info) have
	// no UDR target and stay SIM-side.
	UdrProvisioned bool   `json:"udrProvisioned"`
	UdrProvisionedAt string `json:"udrProvisionedAt,omitempty"`
	UdrError       string `json:"udrError,omitempty"`
}

var (
	iccidRe = regexp.MustCompile(`^[0-9]{18,20}$`)
	imsiRe  = regexp.MustCompile(`^[0-9]{5,15}$`)
	keyRe   = regexp.MustCompile(`^[0-9A-Fa-f]{32}$`)
	riRe    = regexp.MustCompile(`^[0-9]{1,4}$`)
	amfRe   = regexp.MustCompile(`^[0-9A-Fa-f]{4}$`)
	hexRe   = regexp.MustCompile(`^[0-9A-Fa-f]+$`)
	states  = map[string]bool{"CREATED": true, "RELEASED": true, "DOWNLOADED": true, "INSTALLED": true}
)

// Validate rejects profiles the store cannot personalize.
func (p Profile) Validate() error {
	if !iccidRe.MatchString(p.ICCID) {
		return fmt.Errorf("iccid must be 18-20 digits")
	}
	imsi := p.IMSI
	if len(imsi) > 5 && imsi[:5] == "imsi-" {
		imsi = imsi[5:]
	}
	if !imsiRe.MatchString(imsi) {
		return fmt.Errorf("imsi must be 5-15 digits")
	}
	if !keyRe.MatchString(p.K) {
		return fmt.Errorf("k must be 32 hex chars (128-bit Milenage K)")
	}
	if !keyRe.MatchString(p.Opc) {
		return fmt.Errorf("op/opc must be 32 hex chars")
	}
	switch p.OpType {
	case "", "OPC", "OP":
	default:
		return fmt.Errorf("opType must be OPC|OP")
	}
	if p.Amf != "" && !amfRe.MatchString(p.Amf) {
		return fmt.Errorf("amf must be 4 hex chars (TS 33.102 §6.3.2)")
	}
	if !regexp.MustCompile(`^[0-9]{3}$`).MatchString(p.MCC) || !regexp.MustCompile(`^[0-9]{2,3}$`).MatchString(p.MNC) {
		return fmt.Errorf("mcc must be 3 digits, mnc 2-3 digits")
	}
	if p.RoutingIndicator != "" && !riRe.MatchString(p.RoutingIndicator) {
		return fmt.Errorf("routingIndicator must be 1-4 decimal digits (TS 23.003 §2.10)")
	}
	switch p.ProtectionScheme {
	case "", "null", "A", "B":
	default:
		return fmt.Errorf("protectionScheme must be null|A|B (TS 33.501 Annex C)")
	}
	if p.HnPublicKeyId < 0 || p.HnPublicKeyId > 255 {
		return fmt.Errorf("hnPublicKeyId must be 0-255")
	}
	// Profile A/B conceal with a home-network public key; null-scheme does not.
	if (p.ProtectionScheme == "A" || p.ProtectionScheme == "B") && p.HnPublicKey == "" {
		return fmt.Errorf("protection scheme %s requires a home-network public key", p.ProtectionScheme)
	}
	if p.HnPublicKey != "" && !hexRe.MatchString(p.HnPublicKey) {
		return fmt.Errorf("hnPublicKey must be hex")
	}
	return nil
}

// makeOPc derives OPc from OP and K: OPc = AES_K(OP) ⊕ OP (TS 35.206 §4.1).
func makeOPc(k, op []byte) ([]byte, error) {
	if len(k) != 16 || len(op) != 16 {
		return nil, fmt.Errorf("k/op must be 16 bytes")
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

// opcHex returns the OPc hex for the USIM blob — derived from OP when
// OpType=OP, else the stored OPc verbatim.
func (p Profile) opcHex() string {
	if p.OpType != "OP" {
		return p.Opc
	}
	k, kerr := hex.DecodeString(p.K)
	op, operr := hex.DecodeString(p.Opc)
	if kerr != nil || operr != nil {
		return p.Opc
	}
	if opc, err := makeOPc(k, op); err == nil {
		return hex.EncodeToString(opc)
	}
	return p.Opc
}

// Supi returns the SUPI form of the IMSI ("imsi-" + bare digits), the
// key the UDR AuthenticationSubscription is filed under.
func (p Profile) Supi() string {
	imsi := p.IMSI
	if len(imsi) > 5 && imsi[:5] == "imsi-" {
		imsi = imsi[5:]
	}
	return "imsi-" + imsi
}

// Plmn returns the serving PLMN id (mcc+mnc) the credentials are written for.
func (p Profile) Plmn() string { return p.MCC + p.MNC }

func schemeID(s string) int {
	switch s {
	case "A":
		return 1
	case "B":
		return 2
	default:
		return 0 // null-scheme
	}
}

// USIMProfile renders the personalization blob a card/eUICC is loaded
// with (mirrors the core's BuildUSIMProfile), extended with the
// SUCI-related EFs. op_type is always OPC — any OP has been derived.
func (p Profile) USIMProfile() map[string]any {
	mncLen := 2
	if len(p.MNC) == 3 {
		mncLen = 3
	}
	ri := p.RoutingIndicator
	if ri == "" {
		ri = "0"
	}
	return map[string]any{
		"version": "2.3.1",
		"iccid":   p.ICCID,
		"imsi":    p.IMSI,
		"mcc":     p.MCC,
		"mnc":     p.MNC,
		"op_type": "OPC",
		"k":       p.K,
		"opc":     p.opcHex(),
		// EF_AD per TS 31.102 §4.2.18: byte4 = MNC length.
		"ef_ad":     fmt.Sprintf("000000%02x", mncLen),
		"algorithm": "milenage",
		"access_rules": map[string]any{
			"rat_list":  []string{"e-utran", "nr"},
			"plmn_list": []map[string]string{{"mcc": p.MCC, "mnc": p.MNC}},
		},
		// EF_Routing_Indicator (TS 31.102 §4.4.11.x / TS 23.003 §2.10).
		"ef_routing_indicator": ri,
		// EF_SUCI_Calc_Info (TS 31.102 §4.4.11.10): the protection scheme
		// priority list + the home-network public key the UE uses to
		// conceal its SUPI into a SUCI (TS 33.501 Annex C).
		"ef_suci_calc_info": map[string]any{
			"protection_scheme_id":       schemeID(p.ProtectionScheme),
			"home_network_public_key_id": p.HnPublicKeyId,
			"home_network_public_key":    p.HnPublicKey,
		},
	}
}

// Redacted returns a copy with the long-term secrets masked — list/get
// echoes never leak K/OP(c) (they leave the store only via the USIM feed).
func (p Profile) Redacted() Profile {
	if p.K != "" {
		p.K = "***REDACTED***"
	}
	if p.Opc != "" {
		p.Opc = "***REDACTED***"
	}
	return p
}

// Store is an in-memory SIM-profile store keyed by ICCID.
type Store struct {
	mu sync.RWMutex
	m  map[string]Profile
	// now is injected for testability; defaults to time.Now.
	now func() time.Time
}

func NewStore() *Store { return &Store{m: map[string]Profile{}, now: time.Now} }

func (s *Store) ts() string { return s.now().UTC().Format(time.RFC3339) }

// Put creates or replaces a profile (UPSERT by ICCID).
func (s *Store) Put(p Profile) Profile {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.ts()
	if existing, ok := s.m[p.ICCID]; ok {
		p.CreatedAt = existing.CreatedAt
		if p.State == "" {
			p.State = existing.State
		}
	} else {
		p.CreatedAt = now
	}
	if p.State == "" {
		p.State = "CREATED"
	}
	if p.OpType == "" {
		p.OpType = "OPC"
	}
	if p.Amf == "" {
		p.Amf = "8000"
	}
	p.UpdatedAt = now
	s.m[p.ICCID] = p
	return p
}

func (s *Store) Get(iccid string) (Profile, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.m[iccid]
	return p, ok
}

func (s *Store) List() []Profile {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Profile, 0, len(s.m))
	for _, p := range s.m {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ICCID < out[j].ICCID })
	return out
}

func (s *Store) Delete(iccid string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.m[iccid]; !ok {
		return false
	}
	delete(s.m, iccid)
	return true
}

// SetUdr records the outcome of a UDR credential push against a profile.
// A successful push clears any prior error and stamps the time; a failure
// leaves udrProvisioned false and records the error for the operator.
func (s *Store) SetUdr(iccid string, ok bool, errMsg string) (Profile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, found := s.m[iccid]
	if !found {
		return Profile{}, false
	}
	p.UdrProvisioned = ok
	if ok {
		p.UdrError = ""
		p.UdrProvisionedAt = s.ts()
	} else {
		p.UdrError = errMsg
	}
	s.m[iccid] = p
	return p, true
}

// SetState transitions a profile's SM-DP+-style lifecycle state.
func (s *Store) SetState(iccid, state string) (Profile, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.m[iccid]
	if !ok {
		return Profile{}, fmt.Errorf("not found")
	}
	if !states[state] {
		return Profile{}, fmt.Errorf("state must be one of CREATED|RELEASED|DOWNLOADED|INSTALLED")
	}
	p.State = state
	p.UpdatedAt = s.ts()
	s.m[iccid] = p
	return p, nil
}

