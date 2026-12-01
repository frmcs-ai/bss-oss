# provisioning-gateway (chart)

Helm chart for the OSS provisioning gateway. See
`../../../impl/oss/provisioning-gateway/README.md` for the component
contract (TMF664 ↔ Nudr/Nudm).

## Install

```sh
helm install pgw deploy/helm/charts/provisioning-gateway -n bss-oss --create-namespace
```

## Override the south endpoints per environment

```yaml
config:
  south:
    nudr:
      url: http://udr.5gc-prod.svc.cluster.local:8080
    nudm:
      url: http://udm.5gc-prod.svc.cluster.local:8080
```

## What this chart ships

| Resource | Purpose |
|---|---|
| Deployment | Stateless TMF664 server + Nudr/Nudm client |
| Service (ClusterIP) | `http` (8080), `metrics` (9100) |
| ConfigMap | `config.yaml` rendered from `.Values.config` |
| ServiceAccount | Dedicated, token automount off |
| ServiceMonitor | Prometheus scrape on `metrics` port |
| PodDisruptionBudget | `minAvailable: 1` by default |
| NetworkPolicy | Default-deny + explicit peers (UDR/UDM, service-inventory, OTEL) |
| HPA (optional) | CPU+memory, off by default |

## Standards traceability

- North API: **TMF664** Resource Function Activation & Configuration
- South APIs: **3GPP TS 29.503** (Nudm_SDM), **TS 29.504** /
  **TS 29.505** (Nudr_DR data repository)
- Reconciliation events: **TMF688**
- Observability contract: `/healthz`, `/readyz`, `/metrics` per
  `../../README.md`
