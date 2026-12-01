# product-ordering — BSS

Commercial order capture and BSS→OSS handoff. A productOrder is
validated against the catalog, decomposed to customer-facing services,
and delegated to OSS `service-ordering` (TMF641); state rolls back up as
the service orders progress. This is the entry point of the
order-to-activation flow (`docs/features/order-to-activation.md`).

**Status:** Phase-1 implemented and smoke-tested through the full
commercial chain (publish offering → TMF622 order → TMF620 validation →
TMF641 → TMF664 → Nudr writes → completed). Validation: offering
orderable, quoted price resolves and belongs to the offering.
Decomposition: one TMF641 item per CFS ref, product characteristics
pass through verbatim; externalId idempotency for channel retries;
synchronous rollup of the TMF641 outcome. Phase-1 bounds: in-memory
store; price grandfathering window and characteristic-constraint
validation await price versioning and the spec model.

## Contract

| Direction | Surface | Spec |
|---|---|---|
| North in | Product Ordering (create / patch / cancel, hub) | TMF622 v4.0.0 (`openapi/TMF622-ProductOrder-v4.0.0.swagger.json`) |
| Sideways | Offer validation + spec chain | TMF620 → `product-catalog` |
| South out | Service orders (CFS items) | TMF641 → `service-ordering` |
| Sideways | Party / account refs | TMF632 / TMF666 (slots pending; refs held opaque) |
| Sideways | Lifecycle events | TMF688 → `event-management` |

## Order flow

1. **Capture + validate:** offering exists, is `active`/`launched`, the
   quoted productOfferingPrice version is current or grandfathered, and
   characteristics satisfy the productSpec constraints.
2. **Decompose:** productSpecification → referenced CFS
   serviceSpecifications; one TMF641 serviceOrder per delivery domain,
   orderItems carrying the productOrderItem refs.
3. **Track:** TMF622 item states roll up from TMF641 outcomes
   (acknowledged → inProgress → completed | failed | partial per TMF622
   rules); cancellation before completion propagates a TMF641 cancel.
4. **Event:** TMF688 `ProductOrderStateChangeEvent` on every transition;
   completion is the trigger the customer-facing channels (portal,
   notifications) key off.

Failure semantics: if any mandatory service order fails after
compensation, the product order lands in `failed` with the per-item
detail preserved — a partial fulfilment is reported as `partial` only
when the offering marks the failed items as optional.

## Layout

```
product-ordering/
  README.md
  openapi/
    TMF622-ProductOrder-v4.0.0.swagger.json   # from specs/tmf/open-apis/
  src/
    north/                # TMF622 server + hub
    validation/           # catalog checks (offering, price, characteristics)
    decomposition/        # productSpec → CFS service orders
    tracking/             # TMF641 rollup + compensation propagation
  test/
  conformance/            # TMF622 Conformance Profile evidence
```

## Cross-cutting

- **State ownership:** product order state lives here; service order
  state lives in `service-ordering` — rollup is read-only aggregation.
- **Idempotency:** `externalId` dedupes channel retries (portal,
  camara-gateway).
- **Provenance:** productOrderRef flows into every TMF641 order and from
  there to inventory and Nudr writes — the end-to-end audit chain starts
  at this component.
- **Spec pins:** TMF622 v4.0.0, TMF620 v4.1.0, TMF641 v4.1.0 — vendored
  in `specs/tmf/open-apis/`.
