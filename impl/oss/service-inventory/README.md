# service-inventory — OSS

Run-time record of service instances. `service-ordering` writes outcomes
here on order completion; assurance, reconciliation, and the portal read
from here. Inventory reflects what *is*, never drives what *should be* —
the repo's state-ownership rule applied to services.

## Contract

| Direction | Surface | Spec |
|---|---|---|
| North in | Service inventory (create / patch / delete, hub) | TMF638 v4.0.0 (`openapi/TMF638-ServiceInventory-v4.0.0.swagger.json`) |
| Writers | Order outcomes (completed / modified / terminated RFS+CFS) | `service-ordering` only |
| Readers | Drift reconciliation (expected state) | `provisioning-gateway` sweep |
| Readers | NOC views, impact analysis | `portal`, assurance loop |
| Sideways | Inventory change events | TMF688 → `event-management` |

## Behaviour

- **Single writer:** only `service-ordering` creates/updates service
  records (enforced by authn audience) — everything else is a reader.
  Manual NOC corrections go through a service order, not a direct PATCH;
  the API accepts writes solely from the orchestrator identity.
- **Provenance:** every service carries `relatedEntity` refs to its
  serviceOrder and, for intent-originated services, the intentRef —
  the audit chain from commercial request to running service.
- **Relationships:** `supportingService` links model CFS→RFS instance
  composition (mirroring the TMF633 spec tree that produced them);
  `supportingResource` refs point to TMF639 resource inventory (slot
  pending; held as opaque hrefs until then).
- **States:** TMF638 service states (feasibilityChecked, designed,
  reserved, active, inactive, terminated); state changes emit
  TMF688 `ServiceStateChangeEvent`.
- **Reconciliation contract:** the pgw drift sweep reads `active`
  services scoped by resource refs and compares against UDR actuals —
  inventory is the "expected" side of that comparison.

## Layout

```
service-inventory/
  README.md
  openapi/
    TMF638-ServiceInventory-v4.0.0.swagger.json   # from specs/tmf/open-apis/
  src/
    north/                # TMF638 server + hub
    store/                # service instance store
    query/                # scoped reads (by order, intent, resource ref)
  test/
    conformance/          # TMF638 CTK replay
```

## Cross-cutting

- **Never authoritative for desired state:** orders and intents own
  "should be"; inventory owns "is". Drift between the two is an event,
  not an inventory edit.
- **Retention:** terminated services are kept (state=terminated) for the
  audit window, then archived — deletion is an archival policy, not an
  API-driven purge.
- **Spec pins:** TMF638 v4.0.0 — vendored in `specs/tmf/open-apis/`.
  Data model aligns with GB922 SID `Service` ABE.
