# event-management (chart)

Helm chart for the TMF688 + VES event spine. See
`../../../impl/oss/event-management/README.md` for the contract.

## Install

```sh
helm install ev deploy/helm/charts/event-management -n bss-oss --create-namespace
```

## What gets exposed

| Service | Port | Path | Spec |
|---|---|---|---|
| Event publish + hub | 8080 | `/tmf-api/event/v4/...` | TMF688 v4 |
| VES collector | 8080 | `/eventListener/v7` | VES CommonEventFormat 30.2.1 |
| Metrics | 9100 | `/metrics` | Prometheus |

## Persistence note

The PVC holds only the replay ring buffer — losing it loses replay
history, not live fan-out. Dev runs happily on emptyDir
(`persistence.enabled=false`).

## VES producer access

Network functions publish VES from the 5G core namespace; it is admitted
via `networkPolicy.ingress.fromNamespaces` (default includes `5gc` —
adjust to your core deployment's namespace, e.g. `5gc-dev`).

## Standards traceability

- **TMF688 v4.0.0** Event Management (northbound contract)
- **VES CommonEventFormat 30.2.1** (ONAP) — NF producer format
- **TMF630** REST guidelines (retry/backpressure behaviour)
