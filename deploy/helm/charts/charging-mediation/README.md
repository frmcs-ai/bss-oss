# charging-mediation (chart)

Helm chart for the BSS charging-mediation component. See
`../../../impl/bss/charging-mediation/README.md` for the contract.

## Why two Deployments

Online (prepaid) and offline (postpaid) have **incompatible tuning
profiles**:

|  | online (prepaid) | offline (postpaid) |
|---|---|---|
| Latency budget | sub-100 ms p99 | none |
| Throughput | bursty | sustained |
| Grace period | 15 s (short) | 120 s (drain batches) |
| HPA | aggressive (200%/30s) | off by default |
| MinAvailable | 2 | 1 |

A single Deployment cannot satisfy both. Splitting also lets ops
update postpaid logic without touching the prepaid hot path.

## Install

```sh
helm install cm deploy/helm/charts/charging-mediation -n bss-oss --create-namespace
```

## Wire CHF to the right service

In the 5G core's CHF NF config (`mmt-studio-5g6g-ha/nf/chf/...`):

```yaml
charging:
  converged:
    target: http://cm-charging-mediation-online.bss-oss.svc.cluster.local:8080
  offlineOnly:
    target: http://cm-charging-mediation-offline.bss-oss.svc.cluster.local:8081
```

## Standards traceability

- South: **3GPP TS 32.290** (architecture), **TS 32.291** (services),
  **TS 29.594** (HTTP/JSON stage-3 for Nchf_ConvergedCharging)
- North: **TMF635** Usage, **TMF654** Prepay Balance, **TMF677**
  Usage Consumption, **TMF678** Customer Bill
- Audit / fan-out: **TMF688** Event Management
