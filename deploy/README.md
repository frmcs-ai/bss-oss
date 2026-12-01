# deploy/

Kubernetes packaging + GitOps surface for `impl/bss/` and `impl/oss/`,
and (via the umbrella chart) the 5G core in `../mmt-studio-5g6g-ha/`.

| Subdir | Tool | Purpose |
|---|---|---|
| `helm/` | Helm 3 | One chart per BSS/OSS component, plus an umbrella chart |
| `argocd/` | Argo CD | Application + ApplicationSet manifests that point at `helm/` |
| `flux/` (optional) | Flux v2 | HelmRelease + Kustomization equivalents |

## Principles

- **One chart per component.** Long-term direction is for each chart
  to live next to its code (`impl/.../<component>/chart/`); until
  every component is real, the charts live here as stubs.
- **Declarative everything.** No imperative bootstrap scripts. If a
  thing needs to exist in the cluster, it is a manifest under
  `argocd/` (or `flux/`).
- **Orchestrator-friendly contracts.** Every chart MUST expose:
  - `/healthz` (liveness) and `/readyz` (readiness)
  - `/metrics` (Prometheus, scraped via ServiceMonitor)
  - SIGTERM-clean shutdown with `terminationGracePeriodSeconds`
    tuned per component class
  - Resource requests/limits — no unbounded pods
- **Drives both BSS/OSS and the core.** The umbrella chart depends
  on charts from `../mmt-studio-5g6g-ha/deploy/helm/` (when those
  publish) alongside BSS/OSS charts, so a single Argo
  `ApplicationSet` can stand up the whole stack.

## Standards traceability

Helm chart structure follows the implicit conventions used by ONAP
OOM and SD-Core / Aether. Operator-side, each chart MUST be
deployable via all of:

- Argo CD (`argocd/`)
- Flux v2 (`flux/`, when enabled)
- ETSI SOL 005 NFVO instantiation (via `impl/oss/nfvo-adapter`)
- ONAP SO instantiation (via `impl/oss/onap-adapter`)

All four paths consume the same chart with the same values schema —
the chart is the only deployment artefact.
