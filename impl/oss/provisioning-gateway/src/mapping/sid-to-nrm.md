# Field map — SID → TMF664 → 3GPP subscription data (Nudr)

The authoritative translation table for `provisioning-gateway`. One row
per provisioned attribute: where it comes from in the GB922 SID model,
how it arrives on the TMF664 `resourceFunction` (characteristic name),
which TS 29.505 / TS 29.503 dataset it lands in, and the Nudr write that
persists it. Field names below are verified against the vendored yamls
in `../../openapi/` (Rel-19).

Conventions:
- All Nudr writes are `PUT` (UPSERT) under
  `/nudr-dr/v1/subscription-data/{ueId}/...` — replays converge.
- `{ueId}` = SUPI (`imsi-<...>`); `{servingPlmnId}` from the resource
  characteristic `plmn` (home PLMN for non-roaming).
- Every write carries the TMF664 order ref in the `User-Agent`-adjacent
  provenance header (`3gpp-Sbi-Message-Priority` untouched; provenance
  in `X-Provenance-Ref`, logged both sides).

## 1. Identity

| SID (GB922) | TMF664 characteristic | Dataset / field | Nudr path |
|---|---|---|---|
| CustomerAccount → Subscriber identity | `supi` | key (`{ueId}`) | all paths below |
| Subscriber MSISDN | `msisdn` | `AccessAndMobilitySubscriptionData.gpsis[]` (`msisdn-<...>`) | `PUT .../{servingPlmnId}/provisioned-data/am-data` |

## 2. Access & mobility (am-data)

| SID | TMF664 characteristic | `AccessAndMobilitySubscriptionData` field | Nudr path |
|---|---|---|---|
| Service → allowed slices | `allowedNssai[]` (sst, sd) | `nssai.defaultSingleNssais[]` / `.singleNssais[]` | `.../provisioned-data/am-data` |
| ServiceLevelAgreement → aggregate bandwidth | `ueAmbrUplink`, `ueAmbrDownlink` | `subscribedUeAmbr.uplink/.downlink` | `.../provisioned-data/am-data` |
| Service restriction policy | `ratRestrictions[]` | `ratRestrictions` | `.../provisioned-data/am-data` |
| Roaming agreement scope | `forbiddenAreas[]`, `serviceAreaRestriction` | same-named fields | `.../provisioned-data/am-data` |

## 3. Session management (sm-data, per S-NSSAI)

| SID | TMF664 characteristic | `SessionManagementSubscriptionData` / `DnnConfiguration` field | Nudr path |
|---|---|---|---|
| Service → slice binding | `snssai` | `singleNssai` | `.../provisioned-data/sm-data` |
| Service → APN/DNN | `dnn` | key of `dnnConfigurations{}` | `.../provisioned-data/sm-data` |
| SLA → per-session bandwidth | `sessionAmbrUplink/-Downlink` | `dnnConfigurations{dnn}.sessionAmbr` | `.../provisioned-data/sm-data` |
| SLA → QoS profile | `fiveQi`, `arpPriority` | `dnnConfigurations{dnn}.5gQosProfile.5qi` / `.arp.priorityLevel` | `.../provisioned-data/sm-data` |
| SLA → ARP pre-emption (TS 29.571 Arp) | `arpPreemptCap` (`MAY_PREEMPT`\|`NOT_PREEMPT`), `arpPreemptVuln` (`PREEMPTABLE`\|`NOT_PREEMPTABLE`); empty = conservative defaults | `.arp.preemptCap` / `.arp.preemptVuln` | `.../provisioned-data/sm-data` |
| Product/charging class | `chargingCharacteristics` | `dnnConfigurations{dnn}.3gppChargingCharacteristics` (fallback: SM-level `3gppChargingCharacteristics`) | `.../provisioned-data/sm-data` |
| Static IP product option | `staticIpv4`, `staticIpv6Prefix` | `dnnConfigurations{dnn}.staticIpAddress[]` | `.../provisioned-data/sm-data` |
| Session continuity class | `sscModes[]` | `dnnConfigurations{dnn}.sscModes` | `.../provisioned-data/sm-data` |

## 3a. Mission-critical / priority (FRMCS)

For FRMCS railway subscribers a session may carry mission-critical
provisioning. These land in an opaque `missionCritical` object the 5G
core reads (`mmt-studio-5g6g-ha` nf/smf `DnnConfig.missionCritical`);
omitted for ordinary subscribers so the sm-data stays byte-identical.

| SID / order option | TMF664 session characteristic | NRM / dataset | Nudr target |
|---|---|---|---|
| MPS (priority service) | `mps` (bool) | `dnnConfigurations{dnn}.missionCritical.mps` — SMF elevates default-flow ARP (TS 23.501 §5.16.6) | `.../provisioned-data/sm-data` |
| MC service identities | `mcServiceIds` ([]string) | `dnnConfigurations{dnn}.missionCritical.mcServiceIds` (TS 23.280 §8) | `.../provisioned-data/sm-data` |

## 3b. IMS subscription (HSS, non-Nudr target)

The IMS profile does NOT land in the UDR: the IMS core's HSS is the
Cx-side owner of the subscription (TS 29.228) with its own durable
tier, so the south target is the mmt-ims-core HSS provisioning API
(`POST {south.hss.url}/provision`, idempotent upsert by IMPI —
src/south/hss.go). The Milenage key set is SHARED with §6: `ims`
requires `auth` in the same activation, and the gateway writes
K/OPc/SQN/AMF to both stores (OP→OPc derivation applies identically,
`EffectiveOpc`).

| SID / order option | TMF664 `ims` characteristic field | HSS field | Notes |
|---|---|---|---|
| Private user identity (TS 23.003 §13.3) | `impi` | `impi` | NAI form enforced |
| Public user identities (TS 23.003 §13.4) | `impus` ([]string) | `impus` | `impus[0]` = default IMPU; implicit registration set |
| MSISDN | `msisdn` | `msisdn` | ENUM correlation only |
| Barred IMPUs | `barred` ([]string) | `barred` | TS 29.228 §6.1.1 barring check |
| Initial filter criteria (TS 29.228 Annex B) | `ifc[]` `{priority, method, sessionCase, as}` | `ifc[]` | sessionCase 0=orig, 1=term; `as` = SIP URI |
| Key set (shared with §6) | — (from `auth`) | `k`, `opc`, `amf`, `sqn` | SQN converted 12-hex → integer |

Drift reconciliation for the IMS store is not in this generation —
the reconciler diffs Nudr only.

## 4. SMF selection

| SID | TMF664 characteristic | `SmfSelectionSubscriptionData` field | Nudr path |
|---|---|---|---|
| (derived from §3 rows) | `snssai` + `dnn` | `subscribedSnssaiInfos{snssai}.dnnInfos[].dnn` | `.../provisioned-data/smf-selection-subscription-data` |

Derived, never independently characterized: the gateway synthesizes
smf-selection from the sm-data rows so the two can't diverge.

## 5. SMS

| SID | TMF664 characteristic | Dataset field | Nudr path |
|---|---|---|---|
| SMS product option | `smsSubscribed` (bool) | `SmsSubscriptionData.smsSubscribed` | `.../provisioned-data/sms-data` |
| SMS routing | `smsMoAllowed`/`smsMtAllowed` | `SmsManagementSubscriptionData.moSmsSubscribed/.mtSmsSubscribed` | `.../provisioned-data/sms-mng-data` |

## 6. Authentication (restricted path)

| SID | TMF664 characteristic | `AuthenticationSubscription` field | Nudr path |
|---|---|---|---|
| Auth method selection | `auth.authenticationMethod` (`5G_AKA`\|`EAP_AKA_PRIME`\|`EAP_TLS`, TS 29.505 §6.1.6.3.5) | `authenticationMethod` | `PUT .../authentication-data/authentication-subscription` |
| Subscriber key K (TS 35.205 §5, 32 hex) | `auth.k` | `encPermanentKey` (verbatim) | 〃 |
| OPc (TS 35.205 §8.3, 32 hex) | `auth.opc` | `encOpcKey` (verbatim) | 〃 |
| SQN start (TS 33.102 §C.1, 12 hex) | `auth.sqn` | `sequenceNumber.sqn` (scheme GENERAL) | 〃 |
| AMF (TS 33.102 §6.3.2, 4 hex) | `auth.amf` | `authenticationManagementField` | 〃 |
| Milenage selector | `auth.algorithmId` | `algorithmId` | 〃 |

3GPP defines only GET/PATCH on this Nudr resource — **creation is
OAM-scope** (TS 29.505 §5.2.2.2), and the gateway is that OAM writer.
The `auth` characteristic is **write-only**: the RF store redacts it
before echo (K never reads back out of TMF664; the UDR row is the only
holder). In production the k/opc values arrive pre-encrypted from the
SIM vendor feed with its own audit; the gateway transports them
verbatim into the `enc*` fields and never derives or decrypts.
Auth lands **before** the connectivity datasets — a UE without
credentials can never register.

## 7. SM Policy Data (Nudr policy-data, TS 29.519)

The per-service QoS + charging control layer. The `policy` characteristic
carries a list of per-DNN rules; the gateway derives a `SmPolicyData`
document (`smPolicySnssaiData[<snssai>] → smPolicyDnnData[<dnn>]`) and
writes it with **`PUT /policy-data/ues/{supi}/sm-data`** — per-SUPI, not
per-serving-PLMN. This write is **conditional and isolated**: a
policy-only activation (no `sessions`) touches *only* sm-policy-data and
leaves am-data / sm-data / smf-selection untouched, so operators can
attach or revise policy on an already-provisioned subscriber.

| SID ABE / product characteristic | TMF664 `policy[]` field | TS 29.519 `SmPolicyDnnData` | Notes |
|---|---|---|---|
| Slice the rule applies to | `sst` / `sd` | `smPolicySnssaiData` key + `snssai` | S-NSSAI keyed `<sst>` or `<sst>-<sd>` |
| Data network | `dnn` | `smPolicyDnnData` key + `dnn` | |
| Permitted services | `allowedServices[]` | `allowedServices` | service/app identifiers (e.g. `mcptt`, `mcdata`) |
| Authorized GBR | `gbrUplink` / `gbrDownlink` | `gbrUl` / `gbrDl` | TS 29.571 BitRate; set together ⇒ GBR service |
| Online charging | `online` | `online` | quota / Nchf converged charging |
| Offline charging | `offline` | `offline` | CDRs |

The PCF reads this document and folds it into the `SmPolicyDecision` the
SMF compiles — together with the subscription QoS defaults (§3) — into
the session's **PDR** (classify) / **QER** (enforce QoS) / **URR**
(meter → charge) set installed in the UPF over N4/PFCP. The OSS
provisions the policy **intent**; it never authors the runtime PFCP
rules directly.

## 8. Post-write propagation (Nudm)

After Nudr writes commit, the gateway pokes serving NFs so cached views
refresh (TS 29.503):

| Trigger | Nudm call | Vendored contract |
|---|---|---|
| am-data / sm-data changed for registered UE | SDM notification path (UDM handles fan-out to AMF/SMF) | `TS29503_Nudm_SDM.yaml` |
| Registration context queries during reconcile | `Nudm_UECM` reads (amf3gppAccessRegistration) | `TS29503_Nudm_UECM.yaml` |

## Unmapped-by-design

`ueUsageType`, `rfspIndex`, trace/LCS/V2X/ProSe datasets: not surfaced
as product characteristics in this studio generation — the reconciler
treats them as out-of-scope fields and never diffs them (avoids false
drift against operator-set values).
