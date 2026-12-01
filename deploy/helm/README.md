# deploy/helm

One chart per BSS/OSS component slotted in `impl/`. Each chart is a
stub until its component lands real code.

## Conventions

- Chart name = component slot name (e.g. `charging-mediation`,
  `provisioning-gateway`).
- `Chart.yaml` `version` bumps with the chart; `appVersion` tracks
  the component's git tag.
- `values.yaml` ships safe defaults; environment overlays live in
  `values/<env>.yaml`.
- Every chart includes:
  - `ServiceMonitor` template (gated by `.Values.metrics.enabled`)
  - `PodDisruptionBudget` template
  - `NetworkPolicy` stub (deny-all egress except declared peers)

## Umbrella

`charts/mmt-bss-oss/` is the umbrella that depends on all component
subcharts. The same umbrella is what Argo CD `apps/umbrella-bss-oss.yaml`
points at.

## Layout (target)

```
helm/
  charts/
    mmt-bss-oss/              # umbrella
      Chart.yaml
      values.yaml
    provisioning-gateway/
    charging-mediation/
    mns-northbound/
    exporters/
    ...                       # one per impl/ slot
  values/
    dev.yaml
    stage.yaml
    prod.yaml
```
