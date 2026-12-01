/**
 * 3GPP TS 28.541 (5G NRM) class catalog for the Network Configuration
 * GUI. Each entry describes one IOC (Information Object Class) the
 * Provisioning MnS (TS 28.532) can hold, with spec-cited attributes,
 * validation, and estate-aligned defaults, so the editor renders
 * real 3GPP parameters — not free-form JSON.
 *
 * Structured attributes (lists of objects) are edited as JSON with a
 * template + spec hint; scalars get typed fields. The MnS itself is
 * generic (TS 28.622 Top/ManagedElement pattern) — this catalog is the
 * portal's schema layer on top.
 */

export type AttrType = "string" | "number" | "boolean" | "enum" | "json";

/**
 * Editor widget for a structured attribute. Friendly builders replace
 * raw-JSON editing: attach reusable PLMNs/slices from the library as
 * chips, add TACs as tags, build GUAMIs/DNN-infos as rows. "json" is
 * the advanced fallback for anything not modelled by a builder.
 */
export type Widget =
  | "plmnRefs" // pick PLMNs from the library → [{mcc,mnc}]
  | "snssaiRefs" // pick slices from the library → [{sst,sd?}]
  | "tacList" // tag input → ["000001", ...]
  | "guamiList" // rows: PLMN + region/set/pointer
  | "sliceDnnList" // rows: slice + DNNs (SMF/UPF per-slice info)
  | "serviceProfileList" // NetworkSlice SLA rows (GST-aligned)
  | "sliceProfileList" // NetworkSliceSubnet SLA rows
  | "stringList" // generic tag list of strings (DNs, ...)
  | "json";

export interface AttrDef {
  name: string;
  label: string;
  type: AttrType;
  /** 3GPP clause that defines the attribute. */
  specRef: string;
  hint?: string;
  required?: boolean;
  /** For type "enum". */
  options?: readonly string[];
  /** Regex for string validation (client-side guard, not a substitute for the NF's own). */
  pattern?: string;
  /** Default used by "new instance" templates. */
  default?: unknown;
  /** For type "json": which friendly builder to render (else raw JSON). */
  widget?: Widget;
}

export interface NrmClass {
  className: string;
  label: string;
  group: "5gc" | "slicing" | "generic";
  specRef: string;
  description: string;
  attributes: readonly AttrDef[];
}

/** Estate-aligned building blocks (PLMN 001/01, TAC 0001, slice 1-000001). */
const PLMN_LIST_DEFAULT = [{ mcc: "001", mnc: "01" }];
const SNSSAI_LIST_DEFAULT = [
  { sst: 1, sd: "000001" },
  { sst: 2, sd: "000002" },
  { sst: 3, sd: "000003" },
];

const userLabel: AttrDef = {
  name: "userLabel",
  label: "User label",
  type: "string",
  specRef: "TS 28.622 §4.3.4 (Top_)",
  hint: "Free-form operator label",
};

const pLMNIdList: AttrDef = {
  name: "pLMNIdList",
  label: "PLMNs served",
  type: "json",
  widget: "plmnRefs",
  specRef: "TS 28.541 §5.3 / TS 38.413",
  hint: "[{mcc, mnc}] — PLMNs this function serves",
  required: true,
  default: PLMN_LIST_DEFAULT,
};

const sBIFqdn: AttrDef = {
  name: "sBIFqdn",
  label: "SBI FQDN",
  type: "string",
  specRef: "TS 28.541 §5.3 (ManagedNFService)",
  hint: "FQDN the NF registers on the SBI",
};

const administrativeState: AttrDef = {
  name: "administrativeState",
  label: "Administrative state",
  type: "enum",
  specRef: "TS 28.625 (ITU-T X.731)",
  options: ["LOCKED", "UNLOCKED", "SHUTTINGDOWN"],
  default: "UNLOCKED",
};

const operationalState: AttrDef = {
  name: "operationalState",
  label: "Operational state",
  type: "enum",
  specRef: "TS 28.625 (ITU-T X.731)",
  options: ["ENABLED", "DISABLED"],
  default: "ENABLED",
};

export const NRM_CLASSES: readonly NrmClass[] = [
  // ── 5GC NF functions (TS 28.541 clause 5.3) ─────────────────────────
  {
    className: "AMFFunction",
    label: "AMF function",
    group: "5gc",
    specRef: "TS 28.541 §5.3.2",
    description:
      "Access and Mobility Management Function — registration areas, served GUAMIs, slice support.",
    attributes: [
      userLabel,
      pLMNIdList,
      {
        name: "amfRegionId",
        label: "AMF region Id",
        type: "string",
        specRef: "TS 28.541 §5.3.2 / TS 23.003 §2.10.1",
        hint: "8-bit hex (2 chars)",
        pattern: "^[0-9A-Fa-f]{2}$",
        required: true,
        default: "01",
      },
      {
        name: "amfSetId",
        label: "AMF set Id",
        type: "string",
        specRef: "TS 28.541 §5.3.2 / TS 23.003 §2.10.1",
        hint: "10-bit — 3 hex chars by convention here",
        required: true,
        default: "001",
      },
      {
        name: "amfPointer",
        label: "AMF pointer",
        type: "string",
        specRef: "TS 28.541 §5.3.2 / TS 23.003 §2.10.1",
        hint: "6-bit",
        default: "00",
      },
      {
        name: "servedGuamiList",
        label: "Served GUAMIs",
        type: "json",
        widget: "guamiList",
        specRef: "TS 28.541 §5.3.2 / TS 23.003 §2.10.1",
        hint: "GUAMI = PLMN + AMF region/set/pointer",
        default: [
          { plmnId: { mcc: "001", mnc: "01" }, amfRegionId: "01", amfSetId: "001", amfPointer: "00" },
        ],
      },
      {
        name: "tACList",
        label: "Tracking Area Codes",
        type: "json",
        widget: "tacList",
        specRef: "TS 28.541 §5.3.2 / TS 38.413 §9.3.3.10",
        hint: "Add TACs served (3-byte hex, e.g. 000001)",
        default: ["000001"],
      },
      {
        name: "snssaiList",
        label: "Slices supported",
        type: "json",
        widget: "snssaiRefs",
        specRef: "TS 28.541 §5.3.2 / TS 23.003 §28.4.2",
        hint: "Attach the slices this AMF supports",
        default: SNSSAI_LIST_DEFAULT,
      },
      sBIFqdn,
      {
        name: "weightFactor",
        label: "Weight factor",
        type: "number",
        specRef: "TS 28.541 §5.3.2 / TS 23.501 §6.3.5",
        hint: "AMF load-balancing weight within the set",
        default: 1,
      },
      administrativeState,
      operationalState,
    ],
  },
  {
    className: "SMFFunction",
    label: "SMF function",
    group: "5gc",
    specRef: "TS 28.541 §5.3.5",
    description: "Session Management Function — per-slice DNN support, PFCP toward UPF.",
    attributes: [
      userLabel,
      pLMNIdList,
      {
        name: "sNSSAISmfInfoList",
        label: "Per-slice DNN support",
        type: "json",
        widget: "sliceDnnList",
        specRef: "TS 28.541 §5.3.5 / TS 29.510 SmfInfo",
        hint: "For each slice, the DNNs this SMF serves",
        required: true,
        default: [
          { sNSSAI: { sst: 1, sd: "000001" }, dnnSmfInfoList: [{ dnn: "internet" }] },
        ],
      },
      sBIFqdn,
      administrativeState,
      operationalState,
    ],
  },
  {
    className: "UPFFunction",
    label: "UPF function",
    group: "5gc",
    specRef: "TS 28.541 §5.3.6",
    description: "User Plane Function — N3/N6 anchoring, per-slice DNN support, TACs served.",
    attributes: [
      userLabel,
      pLMNIdList,
      {
        name: "nRTACList",
        label: "Tracking Area Codes",
        type: "json",
        widget: "tacList",
        specRef: "TS 28.541 §5.3.6",
        hint: "TACs whose traffic this UPF anchors",
        default: ["000001"],
      },
      {
        name: "sNSSAIUpfInfoList",
        label: "Per-slice DNN support",
        type: "json",
        widget: "sliceDnnList",
        specRef: "TS 28.541 §5.3.6 / TS 29.510 UpfInfo",
        hint: "For each slice, the DNNs this UPF anchors",
        required: true,
        default: [
          { sNSSAI: { sst: 1, sd: "000001" }, dnnUpfInfoList: [{ dnn: "internet" }] },
        ],
      },
      administrativeState,
      operationalState,
    ],
  },
  {
    className: "AUSFFunction",
    label: "AUSF function",
    group: "5gc",
    specRef: "TS 28.541 §5.3.9",
    description: "Authentication Server Function — 5G-AKA / EAP anchoring per PLMN.",
    attributes: [userLabel, pLMNIdList, sBIFqdn, administrativeState, operationalState],
  },
  {
    className: "UDMFunction",
    label: "UDM function",
    group: "5gc",
    specRef: "TS 28.541 §5.3.8",
    description: "Unified Data Management — subscription data front-end (SDM/UECM/UEAU).",
    attributes: [
      userLabel,
      pLMNIdList,
      {
        name: "groupId",
        label: "UDM group Id",
        type: "string",
        specRef: "TS 28.541 §5.3.8 / TS 29.510 UdmInfo",
        hint: "SUPI-range group this UDM serves",
      },
      sBIFqdn,
      administrativeState,
      operationalState,
    ],
  },
  {
    className: "PCFFunction",
    label: "PCF function",
    group: "5gc",
    specRef: "TS 28.541 §5.3.11",
    description: "Policy Control Function — AM/SM policy, QoS decisions.",
    attributes: [
      userLabel,
      pLMNIdList,
      {
        name: "snssaiList",
        label: "Slices supported",
        type: "json",
        widget: "snssaiRefs",
        specRef: "TS 28.541 §5.3.11",
        hint: "Slices this PCF makes policy for",
        default: SNSSAI_LIST_DEFAULT,
      },
      sBIFqdn,
      administrativeState,
      operationalState,
    ],
  },
  {
    className: "NSSFFunction",
    label: "NSSF function",
    group: "5gc",
    specRef: "TS 28.541 §5.3.10",
    description: "Network Slice Selection Function — maps requested NSSAI to allowed/configured.",
    attributes: [
      userLabel,
      pLMNIdList,
      {
        name: "nssaiList",
        label: "Configured NSSAI",
        type: "json",
        widget: "snssaiRefs",
        specRef: "TS 28.541 §5.3.10 / TS 23.501 §5.15",
        hint: "Slices the network offers per PLMN",
        default: SNSSAI_LIST_DEFAULT,
      },
      sBIFqdn,
      administrativeState,
      operationalState,
    ],
  },
  {
    className: "NRFFunction",
    label: "NRF function",
    group: "5gc",
    specRef: "TS 28.541 §5.3.7",
    description: "NF Repository Function — SBI service discovery domain.",
    attributes: [userLabel, pLMNIdList, sBIFqdn, administrativeState, operationalState],
  },

  // ── Network slicing (TS 28.541 clause 6) ────────────────────────────
  {
    className: "NetworkSlice",
    label: "Network slice",
    group: "slicing",
    specRef: "TS 28.541 §6.3.1",
    description:
      "End-to-end slice instance; the ServiceProfile carries the SLA the customer bought (GSMA GST-aligned).",
    attributes: [
      userLabel,
      {
        name: "serviceProfileList",
        label: "Service profiles (SLA)",
        type: "json",
        widget: "serviceProfileList",
        specRef: "TS 28.541 §6.3.3 (ServiceProfile)",
        hint: "The SLA each customer bought — latency, throughput, availability per slice",
        required: true,
        default: [
          {
            serviceProfileId: "sp-frmcs-1",
            sST: 1,
            pLMNIdList: PLMN_LIST_DEFAULT,
            maxNumberofUEs: 1000,
            latency: 20,
            dLThptPerSlice: { guaThpt: 100000, maxThpt: 500000 },
            uLThptPerSlice: { guaThpt: 50000, maxThpt: 200000 },
            availability: 99.99,
            coverageAreaTAList: ["000001"],
          },
        ],
      },
      {
        name: "networkSliceSubnetRef",
        label: "Slice subnet ref",
        type: "string",
        specRef: "TS 28.541 §6.3.1",
        hint: "DN of the constituent NetworkSliceSubnet MOI",
      },
      administrativeState,
      operationalState,
    ],
  },
  {
    className: "NetworkSliceSubnet",
    label: "Network slice subnet",
    group: "slicing",
    specRef: "TS 28.541 §6.3.2",
    description:
      "Constituent subnet (RAN / CN / TN); the SliceProfile carries what this subnet must deliver toward the slice SLA.",
    attributes: [
      userLabel,
      {
        name: "sliceProfileList",
        label: "Slice profiles (SLA)",
        type: "json",
        widget: "sliceProfileList",
        specRef: "TS 28.541 §6.3.4 (SliceProfile)",
        hint: "What this subnet must deliver toward the slice SLA",
        required: true,
        default: [
          {
            sliceProfileId: "slp-frmcs-1",
            sNSSAIList: [{ sst: 1, sd: "000001" }],
            pLMNIdList: PLMN_LIST_DEFAULT,
            maxNumberofUEs: 1000,
            latency: 20,
            dLThptPerSliceSubnet: { guaThpt: 100000, maxThpt: 500000 },
            uLThptPerSliceSubnet: { guaThpt: 50000, maxThpt: 200000 },
            coverageAreaTAList: ["000001"],
          },
        ],
      },
      {
        name: "managedFunctionRefList",
        label: "Managed function refs",
        type: "json",
        widget: "stringList",
        specRef: "TS 28.541 §6.3.2",
        hint: "DNs of the NF function MOIs realizing this subnet",
        default: [],
      },
      administrativeState,
      operationalState,
    ],
  },

  // ── Generic containment root (TS 28.622) ────────────────────────────
  {
    className: "ManagedElement",
    label: "Managed element",
    group: "generic",
    specRef: "TS 28.622 §4.3.14",
    description: "Containment root for managed functions (a node / CNF deployment).",
    attributes: [
      userLabel,
      {
        name: "vendorName",
        label: "Vendor",
        type: "string",
        specRef: "TS 28.622 §4.3.14",
        default: "MakeMyTechnology",
      },
      {
        name: "locationName",
        label: "Location",
        type: "string",
        specRef: "TS 28.622 §4.3.14",
      },
      {
        name: "swVersion",
        label: "Software version",
        type: "string",
        specRef: "TS 28.622 §4.3.14",
      },
      administrativeState,
      operationalState,
    ],
  },
];

export function nrmClass(className: string): NrmClass | undefined {
  return NRM_CLASSES.find((c) => c.className === className);
}

/** Default attribute document for a new instance of the class. */
export function templateFor(cls: NrmClass): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const a of cls.attributes) {
    if (a.default !== undefined) out[a.name] = a.default;
  }
  return out;
}
