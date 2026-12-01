# exporters (chart)

Pure config bundle — no Deployment. Ships PrometheusRule CRs,
AlertmanagerConfig, Grafana dashboard ConfigMaps, and the TS 28.545
probable-cause map. See `../../../impl/oss/exporters/README.md`.

## Prerequisites

- **kube-prometheus-stack** (Prometheus operator + Alertmanager
  operator) — the chart renders `PrometheusRule` and
  `AlertmanagerConfig` CRs.
- **Grafana** with the sidecar dashboard discovery enabled (default
  label `grafana_dashboard=1`).
- Optional: **Promtail** or **Vector** for log shipping.

## Install

```sh
helm install obs deploy/helm/charts/exporters -n observability --create-namespace
```

## What ships

| Resource | Purpose |
|---|---|
| `PrometheusRule -recording` | Per-component recording rules + per-slice KPIs (TS 28.554) |
| `PrometheusRule -alerts` | Alert set, each tagged with a TS 28.545 `probableCause` label |
| `PrometheusRule -slo` | Multi-window multi-burn-rate SLO alerts (Google SRE Workbook) |
| `AlertmanagerConfig` | Routing tree: prepaid critical → PagerDuty, warnings → Slack |
| `ConfigMap dash-*` | Grafana JSON: BSS overview, per-slice KPI, MnS health |
| `ConfigMap probable-cause-map` | Maps Prometheus alerts ↔ TS 28.545 codes so NOC paths agree |
| `ConfigMap promtail` | Drop-in Promtail scrape config (if enabled) |
| `ConfigMap vector` | Vector pipeline TOML (if enabled) |

## Cross-path parity

The Prometheus alerts and the `mns-northbound/fault` notifications
describe the **same incident**: the `ts28545_probable_cause` label
on every alert here matches an entry in `probable-cause-map.yaml`,
which `mns-northbound` reads when emitting fault MnS notifications.
Operators running both NOC paths get one ticket, not two.

## Standards traceability

- **TS 28.545** Fault Supervision — probableCause/specificProblem
  vocabulary used in alert labels
- **TS 28.552** 5G measurements — recording rules consume these
  series via the textfile exporter fed by `mns-northbound/perf`
- **TS 28.554** 5G end-to-end KPIs — slice dashboard panels
- **Google SRE Workbook** — multi-window burn-rate alert pattern
