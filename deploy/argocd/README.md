# deploy/argocd

Argo CD Application + ApplicationSet manifests. Points at
`../helm/charts/`.

## Layout (target)

```
argocd/
  bootstrap/
    project.yaml             # AppProject scoping the BSS/OSS stack
    repo-credentials.yaml    # SealedSecret or ExternalSecret
  apps/
    umbrella-bss-oss.yaml    # Application → deploy/helm/charts/mmt-bss-oss
    core.yaml                # Application → mmt-studio-5g6g-ha helm chart
  appsets/
    per-component.yaml       # ApplicationSet, one App per impl/ component
    per-env.yaml             # ApplicationSet across dev/stage/prod overlays
```

## Sync policy

- Non-prod Applications use `automated: { prune: true, selfHeal: true }`.
- Prod overrides require manual sync plus a change-ticket ref in the
  `argocd.argoproj.io/manifest-generate-paths` annotation.
- The `per-component` ApplicationSet generator reads from `impl/` —
  a new directory with a `chart/` subdir auto-onboards as a new
  Argo Application without manifest edits.
