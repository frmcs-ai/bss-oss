# service-catalog — OSS

Authoritative store for service specifications. The CFS→RFS spec tree
that `service-ordering` decomposes against lives here; the BSS product
catalog (TMF620) references these serviceSpecifications from its
productSpecifications rather than duplicating them.

## Contract

| Direction | Surface | Spec |
|---|---|---|
| North in | Service Catalog (catalog / category / candidate / specification CRUD, hub) | TMF633 v4.0.0 (`openapi/TMF633-ServiceCatalog-v4.0.0.swagger.json`) |
| North out | Spec lifecycle notifications | TMF633 hub events |
| Consumers | Decomposition lookups | `service-ordering` (read-heavy) |
| Consumers | Product catalog references | `product-catalog` (TMF620, when scaffolded) |
| Sideways | Lifecycle events | TMF688 → `event-management` |

## Behaviour

- **Spec tree:** `serviceSpecification` entities carry
  `serviceSpecRelationship` links (composedOf / dependsOn) — this graph
  *is* the CFS→RFS decomposition input. Resource-facing leaves reference
  TMF634 resourceSpecifications (slot pending; refs held as opaque hrefs
  until then).
- **Lifecycle:** TMF633 states (inStudy → inDesign → inTest → active →
  launched → retired → obsolete). Only `active`/`launched` specs are
  eligible for decomposition; retiring a spec never breaks in-flight
  orders (service-ordering resolved its tree at order admission).
- **Versioning:** specs are immutable per version; changes create a new
  `version` — consumers pin the version they resolved.
- **Read path:** read-heavy; responses carry ETags and the store keeps a
  warm cache. Writes are rare (design-time) and evented.

## Layout

```
service-catalog/
  README.md
  openapi/
    TMF633-ServiceCatalog-v4.0.0.swagger.json   # from specs/tmf/open-apis/
  src/
    north/                # TMF633 server + hub
    store/                # versioned spec store + cache
    graph/                # spec relationship traversal (decomposition input)
  test/
    conformance/          # TMF633 CTK replay
```

## Cross-cutting

- **State ownership:** service *specifications* live here; service
  *instances* live in `service-inventory` — never mix design-time and
  run-time state.
- **Immutability:** published spec versions never mutate; corrections are
  new versions. This is what makes order provenance auditable.
- **Spec pins:** TMF633 v4.0.0 — vendored in `specs/tmf/open-apis/`.
  Data model aligns with GB922 SID `Service Specification` ABE (pinned in
  `specs/tmf/foundation/` once downloaded).
