# product-catalog — BSS

Commercial anchor of the stack. Offerings, prices, and product
specifications live here; everything the customer can buy — and every
price charging-mediation rates against — resolves to an entity in this
catalog. Product specifications reference service specifications in the
OSS `service-catalog` (TMF633) rather than duplicating them.

**Status:** Phase-1 implemented — offerings/specs/prices with forward-
only lifecycle, attribute immutability once active (PATCH carries
lifecycleStatus only; corrections are new versions), in-catalog ref
validation at create, the orderable flag product-ordering keys on, and
TMF688 events. Phase-1 bounds: in-memory store; TMF633 href validation
awaits the service-catalog implementation.

## Contract

| Direction | Surface | Spec |
|---|---|---|
| North in | Product Catalog (catalog / category / offering / price / spec CRUD, hub) | TMF620 v4.1.0 (`openapi/TMF620-ProductCatalog-v4.1.0.swagger.json`) |
| Consumers | Offer validation + decomposition refs | `product-ordering` |
| Consumers | Rating input (productOfferingPrice) | `charging-mediation` |
| Consumers | Storefront / exposure views | `portal`, `camara-gateway` |
| Sideways | CFS spec references | TMF633 `service-catalog` (href validation) |
| Sideways | Lifecycle events | TMF688 → `event-management` |

## Behaviour

- **Entity chain:** `productOffering` → `productSpecification` →
  (via `serviceSpecification` hrefs) the TMF633 CFS tree. Ordering
  resolves this chain top-down; hrefs into service-catalog are validated
  at publish time, not resolved lazily at order time.
- **Pricing:** `productOfferingPrice` is the single rating authority —
  charging-mediation rates, it never prices (repo rule from the charging
  feature doc). Price changes are new POP versions with validity periods;
  in-flight orders keep the version they were quoted.
- **Lifecycle:** TMF620 states (inStudy → inDesign → inTest → active →
  launched → retired → obsolete); only `active`/`launched` offerings are
  orderable. Retirement never breaks in-flight orders.
- **Versioning:** published offering/spec/price versions are immutable —
  same rule as service-catalog, same reason: auditable order provenance.
- **6G posture:** the catalog model deliberately treats connectivity as
  one product class among many — sensing and AI service classes
  (IMT-2030) are new productSpecifications, not new machinery.

## Layout

```
product-catalog/
  README.md
  openapi/
    TMF620-ProductCatalog-v4.1.0.swagger.json   # from specs/tmf/open-apis/
  src/
    north/                # TMF620 server + hub
    store/                # versioned entity store + cache
    refs/                 # TMF633 href validation at publish time
  test/
  conformance/            # TMF620 Conformance Profile evidence
```

## Cross-cutting

- **State ownership:** commercial design-time entities only; product
  *instances* belong to product-inventory (TMF637, slot pending).
- **TMF630 compliance:** REST patterns per the design guidelines (pinned
  in `specs/tmf/foundation/` once downloaded).
- **Spec pins:** TMF620 v4.1.0 — vendored in `specs/tmf/open-apis/`.
  Data model aligns with GB922 SID `Product Specification` ABE.
