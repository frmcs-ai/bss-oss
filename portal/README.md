# portal — operator-grade BSS/OSS UI

Single-pane-of-glass portal for the MMT Studio BSS/OSS stack. Built
as one Next.js 15 app (App Router) with eight role-gated module
groups, each mapping to an operator persona:

| Persona | Path | Backend |
|---|---|---|
| NOC | `/noc` | mns-northbound (TS 28.532), Prometheus, TMF688/656/657/653 |
| Care / CSR | `/care` | TMF632/666/672/678/635/725 |
| Catalog Studio | `/catalog` | TMF620/633/634 + charging policy |
| Provisioning | `/provisioning` | TMF622/641/664 + provisioning-gateway |
| Charging | `/charging` | charging-mediation + TMF635/654/677/678 |
| Intent Studio | `/intent` | TMF921 |
| AI/ML Studio | `/ai` | TMF915 + IG1251 |
| Admin | `/admin` | TMF672 + audit |

All eight personas are now usable. The **NOC** is wired to real
upstreams (Prometheus, mns-northbound, Grafana embeds) and the
other seven are wired to a mock-data BFF layer in `src/lib/mock/`,
shaped so the wiring stays unchanged once each `impl/` backend
lands — only the BFF route swaps from the mock to the real client.

## Stack

- **Next.js 15** App Router, RSC + Server Actions + Route Handlers
- **TypeScript** strict, path alias `@/*`
- **Tailwind 3.4** + **shadcn/ui** (Radix primitives) — operator
  design tokens in `src/styles/tokens.css`
- **NextAuth 5** (Auth.js) OIDC against Keycloak — RBAC sourced
  from TMF672-style roles in the ID token
- **next-intl** with `en` + `ar` (RTL) message catalogs
- **TanStack Query** for server cache, **Zustand** for transient
  client state
- **Server-Sent Events** for live alarm feed
- **Grafana iframe embeds** for dashboards already published by
  `deploy/helm/charts/exporters/`

## Architecture

```
[Browser] ─ Next.js (App Router) ─┐
                                  │
            BFF (Route Handlers) ─┼─► Prometheus /api/v1/query
                                  ├─► mns-northbound (TS 28.532)
                                  ├─► TMF Open APIs (impl/bss + impl/oss)
                                  ├─► CAMARA gateway
                                  └─► Grafana (iframe + alert API)
```

The BFF lives inside Next.js Route Handlers — same deployable, no
separate Go service yet. Extract to its own service when the
portal becomes the bottleneck.

## Run locally

```sh
cp .env.example .env.local       # fill in IdP + backend URLs
pnpm install
pnpm dev                          # http://localhost:3000
```

## Deploy

```sh
helm install portal ../deploy/helm/charts/portal -n bss-oss
```

The chart targets the same operator contracts as the other
component charts: `/healthz`, `/readyz`, `/metrics`, SIGTERM-clean
shutdown, ServiceMonitor + PDB + NetworkPolicy.

## RBAC

Role names follow TMF672:

| Role | Personas accessible |
|---|---|
| `noc.operator` | NOC |
| `noc.engineer` | NOC, Provisioning (read) |
| `care.agent` | Care |
| `care.supervisor` | Care, Admin (read) |
| `catalog.designer` | Catalog |
| `billing.ops` | Charging, Care (read) |
| `intent.designer` | Intent |
| `ai.engineer` | AI/ML |
| `admin` | All |

Roles are read from the `roles` claim in the OIDC ID token. Map
your IdP groups to these names in your Keycloak realm.

## Audit

Every write the portal performs — alarm ack, ticket transition,
order action — emits a TMF688 event to the configured
`TMF_EVENT_MGMT_URL`. The audit payload includes the operator's
`sub`, the action, the target, and the request id.
