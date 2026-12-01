# nfvo-adapter (chart)

Helm chart for the K8s-native NFVO adapter. See
`../../../impl/oss/nfvo-adapter/README.md` for the REST contract.

## Install

```sh
helm install nfvo deploy/helm/charts/nfvo-adapter -n bss-oss --create-namespace
```

## What gets exposed

| Op | Method | Path | Backend |
|---|---|---|---|
| List NFs | GET | `/nfvo/v1/nfs` | K8s apps/v1 + Argo |
| Get NF | GET | `/nfvo/v1/nfs/{ns}/{name}` | K8s apps/v1 + Argo |
| Scale NF | POST | `/nfvo/v1/nfs/{ns}/{name}/scale` | K8s scale subresource |
| Sync app | POST | `/nfvo/v1/apps/{name}/sync` | Argo CD |
| Rollback app | POST | `/nfvo/v1/apps/{name}/rollback` | Argo CD |
| Metrics | GET | `:9100/metrics` | Prometheus |

Every scale/sync/rollback also fans out a TMF688 event (configurable
URL) onto the single OSS event spine.

## RBAC

The adapter reads its in-cluster ServiceAccount token to call the K8s
API. `rbac.create` provisions:

- **Namespaced (default):** a `Role` + `RoleBinding` in each namespace in
  `.Values.rbac.namespaces` — least privilege. Keep it aligned with
  `.Values.config.nfvo.namespaces`.
- **Cluster-wide:** set `.Values.rbac.clusterRole.enabled=true` for a
  `ClusterRole` + `ClusterRoleBinding` (use when scanning many
  namespaces).

Verbs granted: `get`/`list` on `deployments`,`statefulsets` and
`get`/`patch` on `deployments/scale`,`statefulsets/scale`.

## Argo CD token

Mount an Argo CD API token (project token) via
`.Values.argocdToken.existingSecret` (a Secret with a `token` key); it is
mounted at `config.argocd.tokenFile`. If Argo is disabled or unreachable
the adapter degrades — NF `syncStatus`/`healthStatus` become `Unknown`,
it never crashes.

## NetworkPolicy

Egress is opened to: the K8s API server (by CIDR, `apiServerCidrs`, since
the apiserver is typically not a namespaced Service), the Argo CD server,
and the TMF688 event spine. Ingress is restricted to the portal BFF
namespaces in `.Values.networkPolicy.ingress.fromNamespaces`.

## ApplicationSet auto-discovery

The umbrella ApplicationSet discovers this chart by its directory under
`deploy/helm/charts/`, matching the sibling component charts.

## Standards traceability

- **ETSI GS NFV-SOL 005** — the Os-Ma-nfvo NS/VNF lifecycle surface this
  adapter is *shaped after* (adapted onto GitOps + K8s, not a full
  implementation).
- **TMF688** Event Management (fan-out target).
