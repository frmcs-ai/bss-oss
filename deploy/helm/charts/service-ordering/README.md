# service-ordering (chart)

Helm chart for the TMF641 service order orchestrator. See
`../../../impl/oss/service-ordering/README.md` for the contract.

## Install

```sh
helm install so deploy/helm/charts/service-ordering -n bss-oss --create-namespace
```

## What gets exposed

| Service | Port | Path | Spec |
|---|---|---|---|
| Service Ordering | 8080 | `/tmf-api/serviceOrdering/v4/...` | TMF641 v4.1.0 |
| Metrics | 9100 | `/metrics` | Prometheus |

## Persistence note

The default `embedded` store keeps order state on a small RWO PVC — fine
for dev/stage and single-replica prod. For HA switch
`config.orchestrator.store.driver` to `postgres` in the env overlay and
set `persistence.enabled=false`.

## Peer wiring

`decomposition.catalogUrl` and `inventory.serviceInventoryUrl` default to
the in-cluster service-catalog and service-inventory services. Setting
either to empty degrades gracefully: inline decomposition from the order
payload / log-only inventory (useful for isolated dev).

## Standards traceability

- **TMF641 v4.1.0** Service Ordering (northbound contract)
- **TMF664** Resource Function Activation (southbound via provisioning-gateway)
- **TMF633 / TMF638** Catalog decomposition / inventory record
- **TMF688** Event Management (fan-out target)
