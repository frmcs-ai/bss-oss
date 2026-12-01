# service-ordering — OSS

Service order orchestrator. Both decomposition paths in the studio land
here: TMF622 product orders (via product-ordering) and TMF921 intents (via
intent-oss) become TMF641 service orders whose items are driven to
completion against activation and inventory.

## Contract

| Direction | Surface | Spec |
|---|---|---|
| North in | Service Ordering (create / patch / cancel, hub) | TMF641 v4.1.0 (`openapi/TMF641-ServiceOrdering-v4.1.0.swagger.json`) |
| South out | Resource Function Activation (RFS activation) | TMF664 → `provisioning-gateway` |
| South out | Resource ordering (when the slot lands) | TMF652 → `resource-ordering` |
| Sideways | Service catalog lookup (CFS→RFS decomposition) | TMF633 → `service-catalog` |
| Sideways | Service inventory write on completion | TMF638 → `service-inventory` |
| Sideways | Lifecycle events | TMF688 → `event-management` |

## Order orchestration

A serviceOrder carries orderItems referencing service specifications. The
orchestrator:

1. **Decomposes** each CFS item into RFS items using the TMF633 spec tree
   (until `service-catalog` is scaffolded, the spec ref is resolved from
   the order payload itself — decomposition inline, catalog authoritative
   later).
2. **Sequences** items into a dependency DAG (`orderItemRelationship`) and
   dispatches ready items — RFS activation via TMF664.
3. **Tracks** per-item state (`acknowledged → inProgress → completed |
   failed | cancelled`) and rolls item states up to the order state per
   TMF641 rules.
4. **Records** completed services in TMF638 inventory with provenance
   (productOrderRef or intentRef), and emits TMF688 events on every order
   and item transition.

Compensation: a failed item triggers cancellation of dependent items and a
`deactivate` for already-activated siblings in the same atomic group —
partial fulfilment is never silently left behind.

**Status:** Phase-1 implemented and integration-tested end to end (one
TMF921 intent drove TMF641 → TMF664 → three provenance-stamped Nudr
writes through five live services). `src/model` (validation + the
rollup rules incl. mandatory-vs-optional failure semantics), `src/south`
(TMF664 activation with X-Provenance-Ref = order id; TMF638 records,
log-only when unwired), `src/north` (create with externalId idempotency,
dispatch, compensation, cancel task), `cmd` + Dockerfile. Phase-1
bounds: inline decomposition (TMF633 spec-tree walk arrives with the
service-catalog implementation), in-memory store, sequential dispatch.

## Layout

```
service-ordering/
  README.md
  openapi/
    TMF641-ServiceOrdering-v4.1.0.swagger.json   # from specs/tmf/open-apis/
  src/
    north/                # TMF641 server + hub/listener
    orchestrator/         # item DAG, sequencing, compensation
    decomposition/        # CFS→RFS against TMF633
    south/                # TMF664 client (provisioning-gateway)
  test/
    conformance/          # TMF641 CTK replay
```

## Cross-cutting

- **State ownership:** order + item state lives here; inventory reflects
  outcomes, never drives them.
- **Idempotency:** `externalId` dedupes replayed creates from
  product-ordering and intent-oss.
- **Provenance:** every southbound TMF664 call carries the serviceOrder +
  orderItem refs; intent-originated orders keep the intentRef end-to-end.
- **Spec pins:** TMF641 v4.1.0, TMF664 v4, TMF688 v4 — vendored in
  `specs/tmf/open-apis/`.
