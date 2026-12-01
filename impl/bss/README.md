# impl/bss — BSS Implementation

Each component is a self-contained microservice (or equivalent) backed by a
TMF Open API contract from `specs/tmf/open-apis/`.

## Component slots

- [x] **product-catalog**         — TMF620 — implemented (Phase-1)
- [x] **product-ordering**        — TMF622 — implemented (Phase-1)
- [ ] **product-inventory**       — TMF637
- [x] **party**                   — TMF632 — implemented (Phase-1, consolidated in `records`)
- [ ] **party-role**              — TMF669
- [ ] **user-roles**              — TMF672
- [x] **account**                 — TMF666 — implemented (Phase-1, consolidated in `records`)
- [x] **customer-bill**           — TMF678 — implemented (Phase-1, consolidated in `records`)
- [x] **usage**                   — TMF635 — implemented (Phase-1, spine UsageEvent consumer + rollups)
- [ ] **usage-consumption**       — TMF677
- [ ] **quote**                   — TMF648
- [ ] **agreement**               — TMF651
- [ ] **prepay-balance**          — TMF654
- [ ] **payment**                 — TMF676
- [x] **charging-mediation**      — CHF Nchf ↔ TMF635/677/654/678 (3GPP TS 32.290/32.291, TS 29.594) — online leg implemented (Phase-1)
- [ ] **performance-threshold**   — TMF649
- [ ] **ai-management**           — TMF915
- [ ] **intent-bss**              — TMF921 (BSS-scoped intents)
- [x] **camara-gateway**          — exposes CAMARA APIs from specs/camara/ — QoD implemented (Phase-1, sessions = TMF921 intents)

## Per-component layout (when scaffolded)

```
<component>/
  README.md              # which TMF/CAMARA spec + version, ODA component type
  openapi/               # symlink or copy of the OAS from specs/
  src/
  test/
  conformance/           # TMF Conformance Profile evidence
  ai-canvas.md           # only if the component uses AI (IG1251)
```

## Cross-cutting

- All components MUST follow **TMF630** API Design Guidelines.
- Events MUST conform to **TMF688** (OSS side uses the same, plus VES).
- Data model MUST align with **GB922 SID** version pinned in `specs/tmf/foundation/`.
