# intent-oss — OSS

Intent manager. The single place where a declarative "what" (an intent)
enters the OSS and is decomposed, delegated, and continuously assessed —
instead of a human driving imperative CRUD across ordering and activation.

TMF921 northbound, TS 28.312 southbound, ZSM 016 for the fulfilment loop.

**Status:** Phase-1 implemented and smoke-tested — `src/model` (state
machine + admission validation + conflict detection), `src/store`
(transitions gated through the state machine), `src/south` (TMF641,
MnS MOI binding `PUT {mns}/ProvMnS/IntentExpectation/{intent}--{exp}`,
Prometheus), `src/north` (TMF921 server + hub), `src/loop` (ZSM 016:
evidence-unavailable skips evaluation, no-data degrades, act = MOI
re-assert, escalation after N misses always lands in a report), and
`cmd/intent-oss`. Go module depends only on `impl/common` — CI builds
and tests it. Phase-1 bounds: in-memory store; `negotiate` degrades to
`reject` (logged); service-only intents await order-outcome assessment.

## Contract

| Direction | Surface | Spec |
|---|---|---|
| North in | Intent Management (create / patch / delete, hub) | TMF921 v4 (`openapi/TMF921_..._swagger.json`) |
| North out | Intent Report (fulfilment, degradation) | TMF921 `intentReport` |
| South out | Service-scoped expectations → service orders | TMF641 (`service-ordering`) |
| South out | RAN/core-scoped expectations → Intent MOIs | 3GPP TS 28.312 via `mns-northbound` Provisioning MnS (`openapi/TS28312_IntentNrm.yaml`) |
| Sideways | Fulfilment evidence (KPIs) | TS 28.554 KPIs from the Prometheus pipeline (`exporters/`) |
| Sideways | Lifecycle events | TMF688 fan-out (same spine as everything else) |

## Intent lifecycle (TMF921 state machine)

```
received → acknowledged → inProgress ──→ fulfilled ──┐
                             │                       │ (continuous
                             └────→ degraded ←───────┘  assessment)
   terminal: cancelled / failed / removed
```

State is owned here; nothing downstream may mutate it. Every transition
emits a TMF688 event and, where a listener is registered, a TMF921
notification.

## Decomposition

An incoming TMF921 intent carries `intentExpectation`s. Each expectation
is classified and routed:

1. **Service expectations** (deliver service X with characteristics Y)
   → a TMF641 service order; the order ref is recorded so fulfilment
   can be traced back per-expectation.
2. **Network expectations** (coverage, capacity, latency targets on a
   scope) → TS 28.312 `IntentExpectation` MOIs written through the
   Provisioning MnS. The TMF921→28.312 field map lives in
   `src/mapping/tmf921-to-ts28312.md` once code lands (same convention
   as `provisioning-gateway`'s SID↔NRM map).
3. **Unsupported expectations** → the whole intent is rejected up front
   (TMF921 conflict/feasibility response) — never partially accepted
   silently.

## Fulfilment loop (ZSM 016)

Assessment runs as a closed loop, defined in `closed-loop/loop-def.yaml`:
monitor (TS 28.554 KPIs via PromQL) → analyze (compare against each
expectation's targets) → decide (keep / escalate / re-decompose per
policy) → act (patch TMF641 order or TS 28.312 MOI). `fulfilmentInfo`
on the intent and periodic + on-change `intentReport`s are produced from
the same evaluation.

Phase 1 evaluation is rule-based (threshold comparison). Phase 2 adds
predictive degradation via `mda-adapter` (TS 28.104 MDA) — scoped in
`ai-canvas.md`, not in the first slice.

## Conflict handling

At admission, the new intent's expectations are checked against all
active intents sharing scope (same slice, same cell set, same service).
Default policy `reject` returns the conflicting intent refs per TMF921;
`negotiate` (report best-achievable instead of rejecting) is a config
switch, off until the evaluation loop has soak time.

## AN maturity target (IG1218)

**L3 — conditional autonomy**: intents are decomposed and assessed
without a human in the loop; remediation beyond re-decomposition
escalates to the NOC via TMF688/incident. L4 (self-evolving strategies)
is explicitly out of scope for this component generation.

## Layout

```
intent-oss/
  README.md
  openapi/
    TMF921_Intent_Management_API_v4.0.0_swagger.json   # north (from specs/tmf/ai-intent/)
    TS28312_IntentNrm.yaml                             # south NRM (from specs/3gpp/intent-son/openapi/)
    TS28312_IntentExpectations.yaml
  src/
    north/                # TMF921 server + hub/listener
    lifecycle/            # state machine + intent store
    decomposition/        # expectation classifier + TMF641/28.312 emitters
    assessment/           # ZSM 016 loop: PromQL evaluation, reports
    mapping/              # TMF921 ↔ TS 28.312 field map
  test/
    conformance/          # TMF921 CTK replay
  closed-loop/
    loop-def.yaml         # ZSM 016 / 009-2 pattern citation
  ai-canvas.md            # IG1251 canvas for the phase-2 predictor
```

## Cross-cutting

- **Idempotency:** intent `id` is the client's; replayed creates converge.
- **Provenance:** every southbound artifact (order, MOI) carries the
  originating intent + expectation refs for audit and rollback.
- **Single event spine:** all lifecycle transitions fan out as TMF688.
- **Spec pins:** TMF921 v4.0.0, TS 28.312 Rel-19 (v19.5.0), ZSM 016
  v1.1.1 — all vendored in `specs/`.
