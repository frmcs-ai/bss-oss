# deploy/helm/values

Environment overlays for the umbrella chart `charts/mmt-bss-oss/`.

| File | Purpose |
|---|---|
| `dev.yaml` | Single-zone dev cluster. 1 replica each, no PDB, no PagerDuty/Slack. |
| `stage.yaml` | Production shape, smaller capacity. HPA on. Slack only. |
| `prod.yaml` | Multi-zone HA. Strict PDB. HPA aggressive on prepaid path. PagerDuty + Slack. |

## Render locally

```sh
helm template mmt deploy/helm/charts/mmt-bss-oss \
  -f deploy/helm/values/dev.yaml \
  --namespace bss-oss
```

## Apply via Argo

These files are referenced by `deploy/argocd/appsets/per-env.yaml`
through the ApplicationSet `valueFiles` field, so a fresh env onboards
by adding a row in `per-env.yaml` and dropping a new overlay here.

## Secrets

Webhook URLs and routing keys in these files are **placeholders**
for `helm template` to succeed in CI. In real ops, inject via:

- `ExternalSecret` (External Secrets Operator) sourcing from
  Vault / AWS Secrets Manager / GCP Secret Manager.
- Or `SealedSecret` (Bitnami sealed-secrets), checked into
  `deploy/argocd/bootstrap/`.
