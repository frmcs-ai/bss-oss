/**
 * Infrastructure scenario catalog — the deployment combinations the
 * operator can stand up from the Admin → Infrastructure page. Mirrors
 * frmcs/deploy/scenarios.yaml (the CLI source of truth); the portal
 * owns this copy so the GUI is self-contained.
 *
 * Two axes:
 *   dataPlane   socket/TUN  vs  DPDK PMD fast path (ENA, bare metal)
 *   resilience  monolithic core  vs  stateless CNF, single/multi node
 *
 * How each scenario deploys from the GUI:
 *   - stateless (C/D): Argo CD sync of the scenario's Application
 *     (mmt-5gc-single / mmt-5gc-multi) via the nfvo-adapter — the same
 *     surface the NF-Deployments page already drives.
 *   - monolithic (A/B): set infra_config.upf_mode (socket|pmd) on the
 *     running core via its config API; the box itself is provisioned by
 *     deploy/aws/bootstrap.sh (a browser can't run the EC2 launch).
 */

export type CoreKind = "monolithic" | "stateless";
export type DataPlane = "socket" | "pmd";
export type Topology = "single-node" | "k3d-single" | "k3s-multi";
export type DeployVia = "core-config" | "argo-sync";

export interface Scenario {
  id: string; // matches deploy/scenarios.yaml keys
  title: string;
  core: CoreKind;
  dataPlane: DataPlane;
  topology: Topology;
  instance: string;
  enaExpress: boolean;
  replicas: string; // human summary
  failover: string;
  guiDriver: string;
  deployVia: DeployVia;
  argoApp?: string; // set for argo-sync scenarios
  proves: string;
  costHint: string;
}

export const SCENARIOS: readonly Scenario[] = [
  {
    id: "A-core-nopmd",
    title: "Monolithic core — socket/TUN data plane",
    core: "monolithic",
    dataPlane: "socket",
    topology: "single-node",
    instance: "c6i.2xlarge",
    enaExpress: false,
    replicas: "single process",
    failover: "—",
    guiDriver: "core web :5000",
    deployVia: "core-config",
    proves: "3GPP conformance baseline (registration, 5G-AKA, PDU session, VoNR).",
    costHint: "~$0.34/hr on-demand",
  },
  {
    id: "B-core-pmd",
    title: "Monolithic core — DPDK PMD fast path (ENA, bare metal)",
    core: "monolithic",
    dataPlane: "pmd",
    topology: "single-node",
    instance: "c6in.metal",
    enaExpress: true,
    replicas: "single process",
    failover: "—",
    guiDriver: "core web :5000",
    deployVia: "core-config",
    proves:
      "Line-rate GTP-U through the C/DPDK dataplane on real hardware — the accelerated 5G UPF path (ENA PMD + ENA Express SRD).",
    costHint: "~$8.1/hr (metal); c6in.8xlarge ~$1.8/hr cheaper",
  },
  {
    id: "C-stateless-single",
    title: "Stateless CNF core — single-node (pod-kill failover)",
    core: "stateless",
    dataPlane: "socket",
    topology: "k3d-single",
    instance: "m6i.2xlarge",
    enaExpress: false,
    replicas: "1 pod / NF",
    failover: "pod-kill",
    guiDriver: "this portal",
    deployVia: "argo-sync",
    argoApp: "mmt-5gc-single",
    proves:
      "State externalization — any single NF pod dies and reschedules with zero UE-visible loss (UDSF, TS 29.598).",
    costHint: "~$0.38/hr on-demand",
  },
  {
    id: "D-stateless-multi",
    title: "Stateless CNF core — multi-node (node-kill + scale)",
    core: "stateless",
    dataPlane: "socket",
    topology: "k3s-multi",
    instance: "3× m6i.xlarge",
    enaExpress: false,
    replicas: "2–3 pods / NF, anti-affinity",
    failover: "node-kill",
    guiDriver: "this portal",
    deployVia: "argo-sync",
    argoApp: "mmt-5gc-multi",
    proves:
      "Real node-loss failover + horizontal scale; the FRMCS apps campaign stays green while an AMF/SMF node is killed.",
    costHint: "~$0.57/hr on-demand",
  },
] as const;

export function getScenario(id: string): Scenario | undefined {
  return SCENARIOS.find((s) => s.id === id);
}
