# mns-northbound (chart)

Helm chart for the 3GPP TS 28.532 MnS producer. See
`../../../impl/oss/mns-northbound/README.md` for the contract.

## Install

```sh
helm install mns deploy/helm/charts/mns-northbound -n bss-oss --create-namespace
```

## Persistence note

The performance MnS writes measurement files (TS 28.552 / TS 28.550)
to a PVC. **You need a ReadWriteMany StorageClass** if you want
multiple replicas reading the same file set, or you can switch to
`ReadWriteOnce` + a single replica for environments that only need
NOC integration, not high-throughput collection.

## What gets exposed

| Service | Port | Path | Spec |
|---|---|---|---|
| Provisioning MnS | 8080 | `/3GPPManagement/...` | TS 28.532 §11.1 |
| Fault MnS | 8080 | `/3GPPManagement/.../alarms` | TS 28.532 §11.2 |
| Performance MnS | 8080 | `/3GPPManagement/.../perf` | TS 28.532 §11.3 |
| Metrics | 9100 | `/metrics` | Prometheus |

Every MnS notification also fans out as a TMF688 event (configurable
URL) so the OSS ecosystem sees a single event spine regardless of
source.

## Vendor NOC integration

Add the vendor NOC namespace to `.Values.networkPolicy.ingress.fromNamespaces`
so its pollers can reach the MnS endpoint.

## Standards traceability

- **TS 28.532** Generic MnS (provisioning, fault, perf)
- **TS 28.541** 5G NRM (information model)
- **TS 28.545** Fault Supervision
- **TS 28.550 / TS 28.552 / TS 28.554** Performance assurance + 5G
  measurements + E2E KPIs
- **TMF688** Event Management (fan-out target)
