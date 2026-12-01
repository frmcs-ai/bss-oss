# provisioning-gateway — OSS

Southbound from TMF activation to 3GPP subscriber data services.
This is the component that makes the network operable from BSS — a
TMF622 order eventually lands in the UDR through here.

**Status:** Phase-1 implemented end-to-end and smoke-tested — TMF664
server (`src/north/`: strict characteristic vocabulary, Idempotency-Key
replay, 501 on unimplemented task resources), sid-to-nrm.md mappers
(`src/mapping/`), Nudr client (`src/south/`), drift reconciler
(`src/reconciler/`: expected-vs-actual per dataset, read errors never
fake drift), TMF688 emitter (`src/events/`, best-effort by design), and
the service entrypoint (`cmd/provisioning-gateway/`, config file in the
chart's configmap shape). Known Phase-1 bounds: in-memory activation
store, DELETE retains UDR data until the codecs grow subscription-data
DELETE ops.

Build note: the Go module consumes SBI codecs and platform helpers from
the 5G core studio via a `replace ../../../../mmt-studio-5g6g-ha` —
the two repos must be checked out side by side (`go test ./...` from
this directory).

## Contract

| Direction | Surface | Spec |
|---|---|---|
| North in | Resource Function Activation & Configuration | TMF664 |
| North in | Service Ordering (delegated from service-ordering) | TMF641 |
| South out | Nudr (data repository) | 3GPP TS 29.504 / TS 29.505 |
| South out | Nudm (subscriber data mgmt) | 3GPP TS 29.503 |

Translates a TMF664 `activate` (subscriber profile, allowed S-NSSAI,
allowed DNN, session AMBR, SMS subscription, charging characteristics,
etc.) into Nudr `PUT /subscription-data/{ueId}/...` writes, then
triggers Nudm `Notify` so AMF/SMF refresh their cached view.
Reverse path (deactivate / suspend / resume) follows the same shape.

## Per-spec field map

**Authored:** [`src/mapping/sid-to-nrm.md`](src/mapping/sid-to-nrm.md) —
one row per provisioned attribute, SID ABE → TMF664 characteristic →
TS 29.505/29.503 dataset field → Nudr PUT path, verified against the
vendored Rel-19 yamls in `openapi/`. Notable decisions recorded there:
smf-selection is synthesized from sm-data (never independently
characterized), SIM credentials are out of TMF664 scope (secure
side-channel), and operator-set fields are unmapped-by-design so the
reconciler doesn't report false drift.

## Layout

```
provisioning-gateway/
  README.md
  openapi/
    TMF664-ResourceFunctionActivation-v4.0.0.swagger.json   # from specs/tmf/open-apis/
    TS29504_Nudr_DR.yaml                                    # from specs/3gpp/subscriber-data/openapi/
    TS29505_Subscription_Data.yaml
    TS29503_Nudm_SDM.yaml
    TS29503_Nudm_UECM.yaml
  src/
    north/                # TMF664 server
    south/                # Nudr + Nudm clients
    mapping/              # sid-to-nrm.md + translation code
    reconciler/           # TMF638-expected vs Nudr-actual drift sweep
  test/
    conformance/          # TMF664 + 3GPP CT replay
```

## Cross-cutting

- **Idempotency:** every northbound `activate` maps to UPSERT
  semantics on Nudr — BSS replays must converge, not duplicate.
- **Provenance:** every Nudr write carries the originating TMF664
  order ref for audit + reconciliation.
- **Reconciliation:** a periodic sweep compares TMF638 service
  inventory against Nudr state and emits TMF688 events on drift.
