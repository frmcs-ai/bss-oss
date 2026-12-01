# portal (chart)

Helm chart for the operator-grade BSS/OSS portal. Source under
`../../../../portal/`.

## Install standalone

```sh
helm install portal deploy/helm/charts/portal -n bss-oss \
  --set auth.keycloak.issuer=https://idp.operator.example/realms/oss \
  --set auth.keycloak.clientSecret='REPLACE' \
  --set config.grafanaOrigin=https://grafana.operator.example
```

## Install via the umbrella

```sh
helm upgrade --install mmt deploy/helm/charts/mmt-bss-oss \
  -f deploy/helm/values/dev.yaml \
  -n bss-oss --create-namespace
```

## What ships

| Resource | Purpose |
|---|---|
| Deployment | Next.js standalone server (3000) |
| Service (ClusterIP) | `http` (3000) |
| Ingress | External entry point (set `ingress.hosts`) |
| ConfigMap | non-secret env (backend URLs, locale, dashboard UIDs) |
| Secret | `AUTH_SECRET` + OIDC credentials (or use `existingSecret`) |
| ServiceAccount | dedicated, token automount off |
| PDB | `minAvailable: 1` by default |
| NetworkPolicy | default-deny + ingress from ingress-nginx + egress to backends |

## Secrets in real ops

The chart's `auth.secret.create: true` mode is for dev/CI. In real
deploys:

1. Provision the secret via ExternalSecret / SealedSecret.
2. Set `auth.secret.create: false` and `auth.existingSecret: <name>`.
