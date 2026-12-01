# exporters — OSS

Adapters that take the 5G core's telemetry and present it in the
shape an open-source NOC stack expects: **Prometheus** (metrics),
**Alertmanager** (alerting), **Grafana** (dashboards), **Loki**
(logs via Promtail/Vector).

Coexists with `mns-northbound/` (3GPP-shaped) and `event-management/`
(TMF688-shaped). Same underlying data, three packagings, one per
operator OSS profile.

## Components

| Subdir | Purpose |
|---|---|
| `metrics/` | `/metrics` endpoint contracts per NF + recording rules + SLO burn-rate rules |
| `alerts/` | PrometheusRule sets, severity-mapped to TS 28.545 alarm types, routed via Alertmanager |
| `dashboards/` | Grafana JSON: per-NF, per-slice (S-NSSAI), end-to-end KPI (TS 28.554) |
| `logs/` | Promtail / Vector configs that scrape `oam/logger` JSON and forward to Loki |

## Source data

- Per-NF Prom counters/histograms from `oam/logger` plus per-NF
  instrumentation in the core repo (`oam/metrics`, planned during
  the core's Phase 5).
- TS 28.552 measurement files emitted by `mns-northbound/perf` —
  fed into a Prometheus textfile exporter so operators see the
  3GPP-defined measurements alongside live metrics.

## Alert ↔ alarm mapping

Every Alertmanager route MUST cite the corresponding TS 28.545
`probableCause` so the same incident appears identically in both
NOC paths (Prometheus alert and `mns-northbound/fault`
notification). Mapping table lives in
`alerts/probable-cause-map.yaml`.

## Layout (when scaffolded)

```
exporters/
  README.md
  metrics/
    recording-rules.yaml
    slo-burn-rates.yaml
  alerts/
    prometheus-rules.yaml
    probable-cause-map.yaml
    routes.yaml             # Alertmanager routing
  dashboards/
    nf/                     # per-NF JSON
    slice/                  # per-S-NSSAI JSON
    e2e-kpi/                # TS 28.554 KPI dashboards
  logs/
    promtail-config.yaml
    vector.toml
```
