# service-inventory (chart)

Helm chart for the TMF638 service instance inventory. See
`../../../impl/oss/service-inventory/README.md` for the contract.

## Install

```sh
helm install inv deploy/helm/charts/service-inventory -n bss-oss --create-namespace
```

## What gets exposed

| Service | Port | Path | Spec |
|---|---|---|---|
| Service Inventory | 8080 | `/tmf-api/serviceInventoryManagement/v4/...` | TMF638 v4.0.0 |
| Metrics | 9100 | `/metrics` | Prometheus |

## Single-writer enforcement

`config.authn.writerAudience` names the only OAuth2 audience allowed to
mutate records (service-ordering). NOC corrections go through a service
order, never a direct PATCH — this is what keeps inventory a trustworthy
"expected state" side for the provisioning-gateway drift sweep.

## Persistence note

The default `embedded` store keeps instances on a 10Gi RWO PVC. For HA
switch `config.store.driver` to `postgres` in the env overlay and set
`persistence.enabled=false`.

## Standards traceability

- **TMF638 v4.0.0** Service Inventory Management (northbound contract)
- **GB922 SID** Service ABE (data model alignment)
- **TMF688** Event Management (inventory change events)
