# impl/oss — OSS Implementation

Each component is backed by a TMF Open API, a 3GPP management service,
an ETSI NFV SOL interface, or a ZSM closed-loop pattern.

## Component slots

### Catalog & inventory
- [x] **service-catalog**         — TMF633 — implemented (Phase-1)
- [ ] **resource-catalog**        — TMF634
- [x] **service-inventory**       — TMF638 — implemented (Phase-1)
- [ ] **resource-inventory**      — TMF639

### Order & activation
- [x] **service-ordering**        — TMF641 — implemented (Phase-1)
- [ ] **resource-ordering**       — TMF652
- [ ] **resource-activation**     — TMF664
- [x] **provisioning-gateway**    — TMF664 north ↔ Nudr/Nudm south (3GPP TS 29.503/29.504/29.505) — implemented (Phase-1)
- [ ] **geographic-address**      — TMF673
- [ ] **geographic-site**         — TMF674

### OAM northbound
- [x] **mns-northbound**          — 3GPP TS 28.532 MnS (provisioning + fault; perf = exporters) — implemented (Phase-1)
- [ ] **exporters**               — Prometheus / Alertmanager / Grafana / Loki packaging of the same telemetry

### Assurance
- [x] **event-management**        — TMF688 (+ VES 7.x ingest) — implemented (Phase-1)
- [x] **incident-management**     — TMF724 — implemented (Phase-1)
- [ ] **trouble-ticket**          — TMF725
- [ ] **service-problem**         — TMF656
- [ ] **service-quality**         — TMF657
- [ ] **service-test**            — TMF653

### Autonomous / AI
- [x] **intent-oss**              — TMF921 (OSS-scoped intents) — implemented (Phase-1)
- [x] **mda-adapter**             — 3GPP TS 28.104 / 28.105 northbound — implemented (Phase-1, PromQL capabilities)
- [x] **nwdaf-client**            — 3GPP TS 29.520 Nnwdaf consumer — implemented (Phase-1, spine bridge)
- [x] **closed-loop-runtime**     — ETSI ZSM 009-1/2 patterns — implemented (Phase-1, L2 triage)
- [ ] **rca-engine**              — Holmes-style correlation (ONAP ref)
- [x] **ai-management**           — TMF915 (OSS-scoped models) — implemented (Phase-1, governance-gated lifecycle)

### Orchestration adapters
- [x] **swlcm**                  — immutable release catalog + approved deployment plans → SMO/GitOps executors
- [ ] **nfvo-adapter**            — ETSI SOL 005 Os-Ma-nfvo client
- [ ] **onap-adapter**            — ONAP SO + A&AI client

## Per-component layout

```
<component>/
  README.md              # spec + version pinned; AN maturity target (L0..L5)
  openapi/               # client/server contracts
  src/
  test/
  closed-loop/           # only for components that implement a loop
    loop-def.yaml        # ZSM 009-2 pattern + policy reference
  ai-canvas.md           # only for AI-backed components (IG1251)
```

## Cross-cutting

- Events: **TMF688** for TMF ecosystem, **VES 7.x** for DCAE/ONAP ingest.
- Data: align with **GB922 SID** version pinned in `specs/tmf/foundation/`.
- AN maturity: each component declares its target level from **IG1218**.
- Closed loops: each loop cites its **ZSM 009-2** solution pattern.
- Analytics contracts: AI producers/consumers cite **TMF915** + **TS 28.105**.
