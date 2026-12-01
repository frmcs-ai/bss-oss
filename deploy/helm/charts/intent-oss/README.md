# intent-oss (chart)

Helm chart for the TMF921 intent manager. See
`../../../impl/oss/intent-oss/README.md` for the contract.

## Install

```sh
helm install intent deploy/helm/charts/intent-oss -n bss-oss --create-namespace
```

## What gets exposed

| Service | Port | Path | Spec |
|---|---|---|---|
| Intent Management | 8080 | `/tmf-api/intent/v4/...` | TMF921 v4 |
| Metrics | 9100 | `/metrics` | Prometheus |

## Persistence note

The default `embedded` store keeps intent state on a small RWO PVC —
fine for dev/stage and single-replica prod. For HA (replicaCount > 1)
switch `config.lifecycle.store.driver` to `postgres` in the env overlay
and set `persistence.enabled=false`; the state then lives in the
database and replicas stay stateless.

## Southbound reachability

The NetworkPolicy allows egress to `service-ordering` (TMF641),
`mns-northbound` (TS 28.312 MOIs via Provisioning MnS),
`event-management` (TMF688), and Prometheus (KPI evaluation). Add
further targets to `.Values.networkPolicy.egress.toServices` as
decomposition grows.

## Standards traceability

- **TMF921 v4** Intent Management (northbound contract)
- **3GPP TS 28.312 Rel-19** Intent driven management (southbound NRM)
- **ETSI GS ZSM 016** Intent-driven closed loops (fulfilment assessment)
- **TS 28.554** E2E KPIs (fulfilment evidence)
- **TMF688** Event Management (fan-out target)
