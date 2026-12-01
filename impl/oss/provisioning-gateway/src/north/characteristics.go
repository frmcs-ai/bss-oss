// Package north is the gateway's TMF664 face: the Resource Function
// Activation & Configuration server that turns resourceCharacteristics
// into a validated mapping.SubscriberProfile and drives the south side.
package north

import (
	"encoding/json"
	"fmt"

	"github.com/makemytechnology/mmt-studio-bss-oss/impl/oss/provisioning-gateway/src/mapping"
)

// Characteristic is the TMF664 name/value pair (Characteristic.value is
// schema-free "Any"; we accept structured JSON values).
type Characteristic struct {
	Name  string          `json:"name"`
	Value json.RawMessage `json:"value"`
}

// Characteristic vocabulary — the TMF664 column of sid-to-nrm.md.
// Scalar characteristics are JSON strings; the two structured ones
// (allowedNssai, sessions) are JSON arrays.
const (
	chSupi          = "supi"
	chPlmn          = "plmn"
	chAllowedNssai  = "allowedNssai"
	chUeAmbrUp      = "ueAmbrUplink"
	chUeAmbrDown    = "ueAmbrDownlink"
	chChargingChars = "chargingCharacteristics"
	chSessions      = "sessions"
	chAuth          = "auth"
	chPolicy        = "policy"
	chIms           = "ims"
)

type sliceValue struct {
	Sst     int    `json:"sst"`
	Sd      string `json:"sd,omitempty"`
	Default bool   `json:"default,omitempty"`
}

type sessionValue struct {
	Sst             int      `json:"sst"`
	Sd              string   `json:"sd,omitempty"`
	Dnn             string   `json:"dnn"`
	SessionAmbrUp   string   `json:"sessionAmbrUplink,omitempty"`
	SessionAmbrDown string   `json:"sessionAmbrDownlink,omitempty"`
	FiveQi          int      `json:"fiveQi"`
	ArpPriority     int      `json:"arpPriority"`
	ArpPreemptCap   string   `json:"arpPreemptCap,omitempty"`
	ArpPreemptVuln  string   `json:"arpPreemptVuln,omitempty"`
	ChargingChars   string   `json:"chargingCharacteristics,omitempty"`
	Mps             bool     `json:"mps,omitempty"`
	McServiceIds    []string `json:"mcServiceIds,omitempty"`
}

// policyValue is one SM Policy Data rule characteristic (sid-to-nrm.md
// §7): the per-DNN policy control the PCF reads (TS 29.519
// SmPolicyDnnData). allowedServices lists the service identifiers
// permitted on the DNN; gbr* authorize a guaranteed bit-rate;
// online/offline select the charging method.
type policyValue struct {
	Sst             int      `json:"sst"`
	Sd              string   `json:"sd,omitempty"`
	Dnn             string   `json:"dnn"`
	AllowedServices []string `json:"allowedServices,omitempty"`
	GbrUplink       string   `json:"gbrUplink,omitempty"`
	GbrDownlink     string   `json:"gbrDownlink,omitempty"`
	Online          bool     `json:"online,omitempty"`
	Offline         bool     `json:"offline,omitempty"`
}

// authValue is the AuthenticationSubscription characteristic
// (sid-to-nrm.md §6): the 5G-AKA long-term key set, TS 29.505
// §6.1.6.2.7 field names on the k/opc shorthand the SIM feed uses.
type authValue struct {
	Method      string `json:"authenticationMethod"`
	K           string `json:"k"`
	OpType      string `json:"opType,omitempty"` // OPC | OP; "" = OPC
	Opc         string `json:"opc,omitempty"`    // OPc or OP per opType
	Sqn         string `json:"sqn,omitempty"`
	Amf         string `json:"amf,omitempty"`
	AlgorithmId string `json:"algorithmId,omitempty"`
}

// imsValue is the IMS subscription characteristic (sid-to-nrm.md
// §3b): the HSS-side identity set + initial filter criteria. The
// Milenage keys ride in the SEPARATE auth characteristic (shared
// with the 5G side; mapping.IMS doc comment).
type imsValue struct {
	Impi   string        `json:"impi"`
	Impus  []string      `json:"impus"`
	Msisdn string        `json:"msisdn,omitempty"`
	Barred []string      `json:"barred,omitempty"`
	Ifc    []imsIfcValue `json:"ifc,omitempty"`
}

type imsIfcValue struct {
	Priority    int    `json:"priority"`
	Method      string `json:"method"`
	SessionCase int    `json:"sessionCase"`
	As          string `json:"as"`
}

// ProfileFromCharacteristics builds (and validates) the subscriber
// profile from a TMF664 characteristic list. Unknown characteristic
// names are rejected — a silently ignored characteristic is a
// provisioning bug waiting to be discovered in production.
func ProfileFromCharacteristics(chars []Characteristic) (mapping.SubscriberProfile, error) {
	var p mapping.SubscriberProfile
	seen := map[string]bool{}
	for _, c := range chars {
		if seen[c.Name] {
			return p, fmt.Errorf("north: duplicate characteristic %q", c.Name)
		}
		seen[c.Name] = true
		switch c.Name {
		case chSupi:
			if err := json.Unmarshal(c.Value, &p.Supi); err != nil {
				return p, fmt.Errorf("north: characteristic %s: %w", c.Name, err)
			}
		case chPlmn:
			if err := json.Unmarshal(c.Value, &p.ServingPlmn); err != nil {
				return p, fmt.Errorf("north: characteristic %s: %w", c.Name, err)
			}
		case chUeAmbrUp:
			if err := json.Unmarshal(c.Value, &p.UeAmbrUp); err != nil {
				return p, fmt.Errorf("north: characteristic %s: %w", c.Name, err)
			}
		case chUeAmbrDown:
			if err := json.Unmarshal(c.Value, &p.UeAmbrDown); err != nil {
				return p, fmt.Errorf("north: characteristic %s: %w", c.Name, err)
			}
		case chChargingChars:
			if err := json.Unmarshal(c.Value, &p.ChargingChars); err != nil {
				return p, fmt.Errorf("north: characteristic %s: %w", c.Name, err)
			}
		case chAllowedNssai:
			var slices []sliceValue
			if err := json.Unmarshal(c.Value, &slices); err != nil {
				return p, fmt.Errorf("north: characteristic %s: %w", c.Name, err)
			}
			for _, s := range slices {
				sl := mapping.Slice{Sst: s.Sst, Sd: s.Sd}
				if s.Default {
					p.DefaultSlices = append(p.DefaultSlices, sl)
				} else {
					p.ExtraSlices = append(p.ExtraSlices, sl)
				}
			}
		case chSessions:
			var sessions []sessionValue
			if err := json.Unmarshal(c.Value, &sessions); err != nil {
				return p, fmt.Errorf("north: characteristic %s: %w", c.Name, err)
			}
			for _, s := range sessions {
				p.Sessions = append(p.Sessions, mapping.Session{
					Slice:           mapping.Slice{Sst: s.Sst, Sd: s.Sd},
					Dnn:             s.Dnn,
					SessionAmbrUp:   s.SessionAmbrUp,
					SessionAmbrDown: s.SessionAmbrDown,
					FiveQi:          s.FiveQi,
					ArpPriority:     s.ArpPriority,
					ArpPreemptCap:   s.ArpPreemptCap,
					ArpPreemptVuln:  s.ArpPreemptVuln,
					ChargingChars:   s.ChargingChars,
					Mps:             s.Mps,
					McServiceIds:    s.McServiceIds,
				})
			}
		case chAuth:
			var a authValue
			if err := json.Unmarshal(c.Value, &a); err != nil {
				return p, fmt.Errorf("north: characteristic %s: %w", c.Name, err)
			}
			p.Auth = &mapping.Auth{
				Method:      a.Method,
				K:           a.K,
				OpType:      a.OpType,
				Opc:         a.Opc,
				Sqn:         a.Sqn,
				Amf:         a.Amf,
				AlgorithmId: a.AlgorithmId,
			}
		case chPolicy:
			var rules []policyValue
			if err := json.Unmarshal(c.Value, &rules); err != nil {
				return p, fmt.Errorf("north: characteristic %s: %w", c.Name, err)
			}
			for _, r := range rules {
				p.Policy = append(p.Policy, mapping.PolicyRule{
					Slice:           mapping.Slice{Sst: r.Sst, Sd: r.Sd},
					Dnn:             r.Dnn,
					AllowedServices: r.AllowedServices,
					GbrUp:           r.GbrUplink,
					GbrDown:         r.GbrDownlink,
					Online:          r.Online,
					Offline:         r.Offline,
				})
			}
		case chIms:
			var m imsValue
			if err := json.Unmarshal(c.Value, &m); err != nil {
				return p, fmt.Errorf("north: characteristic %s: %w", c.Name, err)
			}
			ims := &mapping.IMS{
				IMPI:   m.Impi,
				IMPUs:  m.Impus,
				MSISDN: m.Msisdn,
				Barred: m.Barred,
			}
			for _, f := range m.Ifc {
				ims.IFCs = append(ims.IFCs, mapping.IMSIfc{
					Priority:    f.Priority,
					Method:      f.Method,
					SessionCase: f.SessionCase,
					AS:          f.As,
				})
			}
			p.IMS = ims
		default:
			return p, fmt.Errorf("north: unknown characteristic %q (vocabulary: %s)", c.Name,
				"supi, plmn, allowedNssai, ueAmbrUplink, ueAmbrDownlink, chargingCharacteristics, sessions, auth, policy, ims")
		}
	}
	if err := p.Validate(); err != nil {
		return p, err
	}
	return p, nil
}
