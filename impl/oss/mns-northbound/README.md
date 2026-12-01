# mns-northbound — OSS

3GPP Management Service (MnS) producer. Exposes the 5G core's
provisioning, fault, and performance management surface to the
operator's NOC tooling per TS 28.x, in addition to the TMF688
event spine.

This is the slot vendor NOCs (Netcracker, Nokia NetAct, Ericsson
ENM) actually plug into. The open-source NOC stack consumes the
same data through `exporters/` instead.

**Status:** Phase-1 implemented and integration-tested with intent-oss —
Provisioning MnS as a generic MOI registry (`src/nrm` + `src/north`:
`PUT/GET/DELETE {base}/ProvMnS/{className}/{id}`, serving the
IntentExpectation binding intent-oss writes; MOI change events on the
spine) and Fault MnS (`src/fault`: alarm ingest correlating on
instance+cause, X.733 severity validation, ack, ring eviction,
webhook subscriptions, TMF688 fan-out per the single-spine rule).
Performance MnS is mounted as an explicit 501 — TS 28.552 counters
flow through the exporters pipeline in this studio; the file-based
Perf MnS is NOC-integration scope. Module depends only on impl/common
(CI builds and tests it).

## Services exposed

| MnS | Spec | Operations |
|---|---|---|
| Provisioning MnS | TS 28.532 §11.1, TS 28.622, TS 28.541 | createMOI / modifyMOIAttributes / deleteMOI / getMOIAttributes |
| Fault Supervision MnS | TS 28.532 §11.2, TS 28.545 | notifyNewAlarm / notifyAckStateChanged / notifyClearedAlarm |
| Performance Assurance MnS | TS 28.532 §11.3, TS 28.550, TS 28.552, TS 28.554 | createMeasurementJob / file-ready notifications |

Network resource model used in all three MnS: **TS 28.541** 5G NRM
(GNBDUFunction, NRCellCU, AMFFunction, SMFFunction, …).

## Solution sets

- **HTTP/JSON** stage-3 binding per TS 28.532 — primary surface.
- **YANG/NETCONF** solution set per TS 28.623 — added only when a
  downstream NOC tool requires it. Not in default scope.

## North consumers (typical)

- Vendor OSS: Netcracker / Nokia NetAct / Ericsson ENM via the
  HTTP/JSON binding.
- The TMF stack inside this repo (TMF688 events, TMF638 inventory)
  via an internal adapter that maps MnS notifications onto TMF688
  so the rest of `impl/oss/` sees a single event format.

## Layout (when scaffolded)

```
mns-northbound/
  README.md
  openapi/
    ts28532-provMnS.yaml      # from 3gpp forge
    ts28532-faultMnS.yaml
    ts28532-perfMnS.yaml
    ts28541-nrm.yaml          # NRM stage-3 (JSON)
  src/
    mns-server/               # HTTP/JSON listener
    nrm/                      # MOI registry + validators
    fault/                    # alarm cache + notify fan-out
    perf/                     # measurement job runner
  test/
    conformance/              # 3GPP CT 28.532 replay
```

## Cross-cutting

- Every MnS notification also fans out as a TMF688 event so the OSS
  ecosystem sees a single event spine, regardless of source.
- **NRM authority:** `mns-northbound` is the *read-side* over data
  owned by `provisioning-gateway` (subscriber data), the core NFs
  (live state), and the metrics pipeline (measurements). It does
  not own any state of its own.
