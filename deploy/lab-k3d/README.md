# lab-k3d — BSS/OSS beside the core on one k3d node

Brings the operator GUI (portal) and the services it needs up on a
single-node k3d cluster that already runs the `mmt-5gc` core — the
`gnb-dev` box layout. Values: `deploy/helm/values/lab-k3d.yaml`.
Everything here is declarative; the sequence below is the install order,
not a script.

## What runs

| Component            | Why it is here                                            |
|----------------------|-----------------------------------------------------------|
| portal               | the GUI (`/noc`, `/provisioning`, `/admin/software`, …)   |
| swlcm                | portal hard-requires it at start (`SWLCM_URL`, API token) |
| mns-northbound       | NOC alarms (`/api/alarms`)                                |
| event-management     | TMF688 audit events every write route emits               |
| provisioning-gateway | `/provisioning/*` → Nudr/Nudm into the core (`mmt-5gc`)   |
| keycloak             | the portal's only login path (next-auth Keycloak provider) |

Not run: Prometheus/Grafana (NOC health panels degrade to empty),
charging-mediation, the catalog/ordering/intent services (mock-backed in
the portal), mda-adapter (no chart — alarm list stays empty).

## Images

No registry: build from the Dockerfiles and import into the cluster.

```sh
cd <components dir holding mmt-studio-bss-oss and mmt-studio-5g6g-ha>
B=mmt-studio-bss-oss
git -C $B submodule update --init impl/oss/provisioning-gateway/third_party/mmt-studio-core
for n in mns-northbound event-management swlcm; do
  docker build -f $B/impl/oss/$n/Dockerfile -t ghcr.io/makemytechnology/$n:0.1.0 $B
done
docker build -f $B/impl/oss/provisioning-gateway/Dockerfile -t ghcr.io/makemytechnology/provisioning-gateway:0.1.0 .   # context = parent dir
docker build -f $B/portal/Dockerfile -t ghcr.io/makemytechnology/portal:0.1.0 $B/portal
k3d image import -c <cluster> ghcr.io/makemytechnology/{mns-northbound,event-management,swlcm,provisioning-gateway,portal}:0.1.0
```

swlcm is referenced by digest, never by tag. After the import, read the
digest containerd assigned and give the image a digest-named ref so the
kubelet can resolve `repository@sha256:…` without a registry:

```sh
NODE=k3d-<cluster>-server-0
DIGEST=$(docker exec $NODE ctr -n k8s.io images ls | awk '/makemytechnology\/swlcm:0.1.0/{print $3}')
docker exec $NODE ctr -n k8s.io images tag ghcr.io/makemytechnology/swlcm:0.1.0 ghcr.io/makemytechnology/swlcm@$DIGEST
```

## Secrets (created on the target, never committed)

```sh
kubectl create namespace bss-oss
kubectl -n bss-oss create secret generic swlcm-credentials --from-literal=api-token=$(openssl rand -hex 32)
kubectl -n bss-oss create secret generic keycloak-admin \
  --from-literal=username=admin --from-literal=password=admin   # lab: Keycloak master console = admin/admin
PORTAL_CLIENT_SECRET=$(openssl rand -hex 32); OPERATOR_PASSWORD=$(openssl rand -hex 12)
kubectl -n bss-oss create secret generic portal-auth \
  --from-literal=AUTH_SECRET=$(openssl rand -hex 32) \
  --from-literal=AUTH_KEYCLOAK_ID=mmt-portal \
  --from-literal=AUTH_KEYCLOAK_SECRET=$PORTAL_CLIENT_SECRET \
  --from-literal=AUTH_KEYCLOAK_ISSUER=http://keycloak.bss-oss.svc.cluster.local:8080/realms/mmt
PORTAL_CLIENT_SECRET=$PORTAL_CLIENT_SECRET OPERATOR_PASSWORD=$OPERATOR_PASSWORD \
  envsubst < deploy/lab-k3d/realm-mmt.template.json > /tmp/realm-mmt.json
kubectl -n bss-oss create configmap keycloak-realm --from-file=realm-mmt.json=/tmp/realm-mmt.json
```

Portal logins (realm `mmt`, realm role `admin` — every persona, every write
route, TMF672 role names in `portal/README.md`): **`admin` / `admin`** (baked
into `realm-mmt.template.json`) and `operator` / `$OPERATOR_PASSWORD`. The
Keycloak master console is also `admin` / `admin`. Keycloak runs `start-dev
--import-realm` on an EPHEMERAL dev DB, so it re-imports this ConfigMap on
every restart — any client/user/redirectUri MUST live in the template above,
never as a runtime `kcadm` edit (those are wiped on the next pod restart).

## Install

swlcm refuses to start without at least one domain executor, and the
executor is deployment policy (which SMO release coordinator, which
token), so it is passed at install time rather than committed. The
bearer token key must exist in `swlcm-credentials` (add `smo-token`
alongside `api-token`). On the gnb-dev box the gNB SMO's
`gnb-release-coordinator` is not part of the rig's estate yet, so the
executor is declared but reports unreachable until that service runs.

```sh
kubectl apply -f deploy/lab-k3d/keycloak.yaml
helm dependency build deploy/helm/charts/mmt-bss-oss     # packages the sibling charts (charts/ is gitignored)
helm upgrade --install mmt deploy/helm/charts/mmt-bss-oss -n bss-oss \
  -f deploy/helm/values/lab-k3d.yaml --set swlcm.image.digest=$DIGEST \
  --set-json 'swlcm.executors=[{"id":"gnb-smo","targetKind":"gnb","baseURL":"https://<coordinator listenAddress>","bearerTokenKey":"smo-token","timeout":"30s","responseMaxBytes":2097152,"allowLoopbackHTTP":false}]'
kubectl -n bss-oss get pods -w
```

## HTTPS front door (Caddy on the Box 1 EIP)

The lab is reached over one HTTPS entry per subdomain of
`lab.makemytechnology.com` (delegated to Route 53; Caddy on the EIP terminates
TLS with Let's Encrypt DNS-01). Portal → `https://bss-oss.lab.makemytechnology.com`,
Keycloak → `https://id.lab.makemytechnology.com`. To point this deployment at
the front door (once Caddy and the `bss-oss.` / `id.` DNS records exist):

```sh
# Keycloak advertises the front-door host; Caddy sends X-Forwarded-*.
kubectl -n bss-oss set env deploy/keycloak \
  KC_HOSTNAME=https://id.lab.makemytechnology.com \
  KC_PROXY_HEADERS=xforwarded KC_HOSTNAME_STRICT=false

# Portal uses the front-door issuer/URL. Its server-side (backchannel) OIDC
# calls resolve id.lab to the HOST running Caddy (Box 1 private IP), where the
# valid cert is served — NOT the keycloak ClusterIP (that has no :443).
kubectl -n bss-oss set env deploy/portal \
  AUTH_KEYCLOAK_ISSUER=https://id.lab.makemytechnology.com/realms/mmt \
  AUTH_URL=https://bss-oss.lab.makemytechnology.com AUTH_TRUST_HOST=true
kubectl -n bss-oss patch deploy/portal --type merge \
  -p '{"spec":{"template":{"spec":{"hostAliases":[{"ip":"<box1-private-ip>","hostnames":["id.lab.makemytechnology.com"]}]}}}}'
```

`https://bss-oss.lab.makemytechnology.com/*` is already in the realm client's
`redirectUris` above, so it survives the ephemeral-DB re-import. On the Box 1
host, Caddy reverse-proxies `bss-oss.`→portal:3000 and `id.`→keycloak:8080 via
resilient `pf-portal` / `pf-keycloak` systemd port-forwards — a watchdog
(`/usr/local/sbin/pf-watch.sh`) reconnects them when a pod restarts, since a
plain `kubectl port-forward` hangs on a dead endpoint and Caddy would 502.

## Reaching the GUI

The portal and Keycloak are ClusterIP services; reach them over SSH port
forwards. The OIDC issuer is `http://keycloak.bss-oss.svc.cluster.local:8080/realms/mmt`
on **both** legs — the portal pod validates tokens against it, and the
browser is redirected to it to log in — so the workstation must resolve
that name to its own tunnel:

1. On the workstation, add to the hosts file:
   `127.0.0.1  keycloak.bss-oss.svc.cluster.local`
2. On the box: `kubectl -n bss-oss port-forward --address 127.0.0.1 svc/portal 3000:3000 &`
   and `kubectl -n bss-oss port-forward --address 127.0.0.1 svc/keycloak 8080:8080 &`
3. From the workstation: `ssh -N -L 3000:127.0.0.1:3000 -L 8080:127.0.0.1:8080 ubuntu@<box>`
4. Open `http://localhost:3000` → redirected to Keycloak → `operator`.

`http://localhost:3000/*` is a registered redirect URI of the `mmt-portal`
client (`realm-mmt.template.json`).
