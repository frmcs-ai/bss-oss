# nfvo-adapter — OSS

K8s-native NFVO adapter. Exposes 5G core **NF (network function)
lifecycle** — list, scale, GitOps sync/rollback — over a small REST API
under `/nfvo/v1`, backing the portal deploy GUI. It reads live workload
state from the Kubernetes `apps/v1` API and desired/sync/health state
from the Argo CD Application API, and correlates the two into a single
NF view.

**Status:** Phase-1 implemented and offline-tested. K8s + Argo REST
clients are dependency-light stdlib `net/http` (deliberately **not**
client-go or the Argo SDK) so the module builds offline and matches the
`impl/oss/` idiom (chi + prometheus/client_golang + stdlib +
impl/common only). Every state change fans out a TMF688 event on the
spine.

**Honesty note:** this is a K8s-native NFVO adapter — it exposes NF
lifecycle via Argo CD + the Kubernetes API. It is **not** a full ETSI
SOL 005 NS/VNF LCM implementation. The SOL 005 alignment is the
"Os-Ma-nfvo"-style lifecycle *surface*, adapted onto GitOps + K8s.

**Authz:** the adapter **trusts its caller**. Role/authorization is
enforced at the portal BFF layer; there is no per-request authz here.

## Services exposed

Base path `/nfvo/v1`.

| Op | Method | Path | Body | Result |
|---|---|---|---|---|
| List NFs | GET | `/nfs` | — | `{"nfs":[NF,…]}` |
| Get NF | GET | `/nfs/{namespace}/{name}` | — | `NF` |
| Scale NF | POST | `/nfs/{namespace}/{name}/scale` | `{"replicas":int,"reason":string}` | `{"ok":true}` |
| Sync app | POST | `/apps/{name}/sync` | `{"reason":string}` | `{"ok":true}` |
| Rollback app | POST | `/apps/{name}/rollback` | `{"revision":int?,"reason":string}` | `{"ok":true}` |
| Health | GET | `/healthz`, `/readyz` | — | 200 |
| Metrics | GET | `:9100/metrics` | — | Prometheus |

`NF` = `{ id, name, nfType, namespace, kind, desired, ready, updated,
available, image, argoApp, syncStatus, healthStatus, generation }`.
`id` = `"{namespace}/{name}"`; `kind` ∈ `Deployment`|`StatefulSet`;
`syncStatus` ∈ `Synced`|`OutOfSync`|`Unknown`; `healthStatus` ∈
`Healthy`|`Progressing`|`Degraded`|`Missing`|`Unknown`.

## South dependencies

- **Kubernetes `apps/v1` API** (`src/k8s`) — in-cluster bearer token +
  CA from the ServiceAccount. Lists Deployments/StatefulSets by label
  selector across the configured namespaces; scales via a
  `application/merge-patch+json` PATCH on the `/scale` subresource.
- **Argo CD Application API** (`src/argo`) — reads
  `status.sync.status` + `status.health.status`; triggers `sync` and
  `rollback`. Bearer token from a mounted file / `ARGOCD_TOKEN`. If
  Argo is disabled or unreachable the NF's sync/health degrade to
  `Unknown` — the listing never fails.

Each NF is correlated to an Argo Application by the workload's
`argocd.argoproj.io/instance` label (configurable), falling back to the
workload name.

## Config (chart configmap shape)

```yaml
nfvo:
  bind: "0.0.0.0:8080"
  basePath: "/nfvo/v1"
  namespaces: ["5gc"]
  nfLabelSelector: "mmt.studio/nf"
  nfTypeLabel: "app"
  argoInstanceLabel: "argocd.argoproj.io/instance"
kubernetes:
  apiServer: "https://kubernetes.default.svc"
  tokenFile: "/var/run/secrets/kubernetes.io/serviceaccount/token"
  caFile: "/var/run/secrets/kubernetes.io/serviceaccount/ca.crt"
  insecureSkipVerify: false
argocd:
  enabled: true
  apiServer: "https://argocd-server.argocd.svc.cluster.local"
  tokenFile: "/var/run/secrets/argocd/token"
  insecureSkipVerify: false
observability:
  logLevel: info
  logFormat: json
  metricsBind: "0.0.0.0:9100"
events:
  tmf688Url: "http://event-management.bss-oss.svc.cluster.local:8080/tmf-api/event/v4"
```

## Layout

```
nfvo-adapter/
  cmd/nfvo-adapter/main.go   # config + slog + chi + metrics + graceful shutdown
  src/k8s/                   # stdlib K8s apps/v1 REST client
  src/argo/                  # stdlib Argo CD Application REST client
  src/north/                 # chi router composing the NF view
```

## Build & test

```sh
cd impl/oss/nfvo-adapter
go build ./... && go vet ./... && go test ./...
```

Module depends only on `impl/common` (+ chi/prometheus/yaml). CI builds
and tests it offline.
