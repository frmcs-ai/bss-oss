# product-ordering (chart)

Helm chart for the TMF622 product order capture. See
`../../../impl/bss/product-ordering/README.md` for the contract.

## Install

```sh
helm install po deploy/helm/charts/product-ordering -n bss-oss --create-namespace
```

## What gets exposed

| Service | Port | Path | Spec |
|---|---|---|---|
| Product Ordering | 8080 | `/tmf-api/productOrderingManagement/v4/...` | TMF622 v4.0.0 |
| Metrics | 9100 | `/metrics` | Prometheus |

## Persistence note

The default `embedded` store keeps product order state on a small RWO
PVC. For HA switch `config.store.driver` to `postgres` in the env
overlay and set `persistence.enabled=false`.

## Price grandfathering

`config.validation.priceGrace` controls how long a superseded
productOfferingPrice version stays acceptable on incoming orders —
covers quotes issued just before a price change.

## Standards traceability

- **TMF622 v4.0.0** Product Ordering Management (northbound contract)
- **TMF620 v4.1.0** Product Catalog (validation + decomposition source)
- **TMF641 v4.1.0** Service Ordering (southbound handoff)
- **TMF688** Event Management (fan-out target)
