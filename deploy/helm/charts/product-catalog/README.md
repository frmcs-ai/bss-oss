# product-catalog (chart)

Helm chart for the TMF620 product catalog. See
`../../../impl/bss/product-catalog/README.md` for the contract.

## Install

```sh
helm install pc deploy/helm/charts/product-catalog -n bss-oss --create-namespace
```

## What gets exposed

| Service | Port | Path | Spec |
|---|---|---|---|
| Product Catalog | 8080 | `/tmf-api/productCatalogManagement/v4/...` | TMF620 v4.1.0 |
| Metrics | 9100 | `/metrics` | Prometheus |

## Persistence note

Design-time data — 2Gi RWO by default; immutable published versions make
the read path aggressively cacheable. For HA switch `config.store.driver`
to `postgres` and disable the PVC.

## Cross-catalog reference validation

`config.refs.serviceCatalogUrl` points at the OSS TMF633 catalog;
productSpecification → serviceSpecification hrefs are validated at
publish time so orders never chase dangling CFS refs.

## Standards traceability

- **TMF620 v4.1.0** Product Catalog Management (northbound contract)
- **TMF633** Service Catalog (CFS reference target)
- **GB922 SID** Product Specification ABE (data model alignment)
- **TMF688** Event Management (lifecycle events)
