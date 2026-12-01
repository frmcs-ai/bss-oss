# service-catalog (chart)

Helm chart for the TMF633 service specification catalog. See
`../../../impl/oss/service-catalog/README.md` for the contract.

## Install

```sh
helm install cat deploy/helm/charts/service-catalog -n bss-oss --create-namespace
```

## What gets exposed

| Service | Port | Path | Spec |
|---|---|---|---|
| Service Catalog | 8080 | `/tmf-api/serviceCatalogManagement/v4/...` | TMF633 v4.0.0 |
| Metrics | 9100 | `/metrics` | Prometheus |

## Persistence note

The spec store is small (design-time data) — 2Gi RWO by default. For HA
switch `config.store.driver` to `postgres` and disable the PVC. Because
published spec versions are immutable, the read path is aggressively
cacheable; replicas serve stale-tolerant reads even with the embedded
store on a single writer.

## Standards traceability

- **TMF633 v4.0.0** Service Catalog Management (northbound contract)
- **GB922 SID** Service Specification ABE (data model alignment)
- **TMF688** Event Management (spec lifecycle events)
