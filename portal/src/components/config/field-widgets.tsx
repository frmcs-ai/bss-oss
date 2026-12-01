"use client";

import { useState } from "react";
import { Check, Plus, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { Skeleton } from "@/components/ui/skeleton";
import {
  SLICE_TYPES,
  refKeyPlmn,
  refKeySnssai,
  type ChargingProfile,
  type Dnn,
  type Plmn,
  type PlmnRef,
  type Service,
  type Snssai,
  type SnssaiRef,
  type Tac,
} from "@/lib/nrm/library";
import { useLibraryAttach as useLibrary } from "@/lib/nrm/use-library";

function asArray<T>(v: unknown): T[] {
  return Array.isArray(v) ? (v as T[]) : [];
}

// ── PLMN picker ─────────────────────────────────────────────────────
export function PlmnPicker({ value, onChange }: { value: unknown; onChange: (v: PlmnRef[]) => void }) {
  const { data, isLoading, add } = useLibrary<Plmn>("plmn");
  const attached = asArray<PlmnRef>(value);
  const isOn = (p: Plmn) => attached.some((r) => refKeyPlmn(r) === `${p.mcc}-${p.mnc}`);
  const toggle = (p: Plmn) =>
    onChange(
      isOn(p)
        ? attached.filter((r) => refKeyPlmn(r) !== `${p.mcc}-${p.mnc}`)
        : [...attached, { mcc: p.mcc, mnc: p.mnc }],
    );

  const [mcc, setMcc] = useState("");
  const [mnc, setMnc] = useState("");
  const [adding, setAdding] = useState(false);

  if (isLoading) return <Skeleton className="h-10" />;
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-2">
        {(data?.items ?? []).map((p) => (
          <button
            key={p.id}
            type="button"
            onClick={() => toggle(p)}
            className={
              "flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-colors " +
              (isOn(p) ? "border-primary bg-primary/15 text-foreground" : "border-border text-muted-foreground hover:bg-muted")
            }
          >
            {isOn(p) ? <Check className="size-3" /> : null}
            <span className="font-mono">
              {p.mcc}/{p.mnc}
            </span>
            {p.label ? <span className="text-muted-foreground">· {p.label}</span> : null}
          </button>
        ))}
        {data?.canWrite ? (
          <button
            type="button"
            onClick={() => setAdding((a) => !a)}
            className="flex items-center gap-1 rounded-full border border-dashed px-3 py-1 text-xs text-muted-foreground hover:bg-muted"
          >
            <Plus className="size-3" /> new PLMN
          </button>
        ) : null}
      </div>
      {adding ? (
        <div className="flex items-end gap-2 rounded-md border p-2">
          <LabeledMini label="MCC">
            <Input className="h-8 w-16 font-mono" placeholder="001" value={mcc} onChange={(e) => setMcc(e.target.value.trim())} />
          </LabeledMini>
          <LabeledMini label="MNC">
            <Input className="h-8 w-16 font-mono" placeholder="01" value={mnc} onChange={(e) => setMnc(e.target.value.trim())} />
          </LabeledMini>
          <Button
            size="sm"
            disabled={!/^\d{3}$/.test(mcc) || !/^\d{2,3}$/.test(mnc)}
            onClick={async () => {
              if (await add({ mcc, mnc })) {
                onChange([...attached, { mcc, mnc }]);
                setMcc("");
                setMnc("");
                setAdding(false);
              }
            }}
          >
            Add &amp; attach
          </Button>
        </div>
      ) : null}
      <p className="text-[11px] text-muted-foreground">Click to attach/detach. {attached.length} attached.</p>
    </div>
  );
}

// ── PLMN single-select (returns "mccmnc") ───────────────────────────
export function PlmnSinglePicker({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const { data, isLoading } = useLibrary<Plmn>("plmn");
  if (isLoading) return <Skeleton className="h-9 w-40" />;
  return (
    <div className="flex flex-wrap gap-2">
      {(data?.items ?? []).map((p) => {
        const key = `${p.mcc}${p.mnc}`;
        const on = value === key;
        return (
          <button
            key={p.id}
            type="button"
            onClick={() => onChange(key)}
            className={
              "flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-colors " +
              (on ? "border-primary bg-primary/15 text-foreground" : "border-border text-muted-foreground hover:bg-muted")
            }
          >
            {on ? <Check className="size-3" /> : null}
            <span className="font-mono">
              {p.mcc}/{p.mnc}
            </span>
            {p.label ? <span className="text-muted-foreground">· {p.label}</span> : null}
          </button>
        );
      })}
    </div>
  );
}

// ── Slice (S-NSSAI) picker ──────────────────────────────────────────
export function SnssaiPicker({ value, onChange }: { value: unknown; onChange: (v: SnssaiRef[]) => void }) {
  const { data, isLoading, add } = useLibrary<Snssai>("snssai");
  const attached = asArray<SnssaiRef>(value);
  const isOn = (s: Snssai) => attached.some((r) => refKeySnssai(r) === refKeySnssai(s));
  const toggle = (s: Snssai) =>
    onChange(
      isOn(s)
        ? attached.filter((r) => refKeySnssai(r) !== refKeySnssai(s))
        : [...attached, s.sd ? { sst: s.sst, sd: s.sd } : { sst: s.sst }],
    );

  const [sst, setSst] = useState("1");
  const [sd, setSd] = useState("");
  const [label, setLabel] = useState("");
  const [adding, setAdding] = useState(false);

  if (isLoading) return <Skeleton className="h-10" />;
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-2">
        {(data?.items ?? []).map((s) => (
          <button
            key={s.id}
            type="button"
            onClick={() => toggle(s)}
            title={s.label}
            className={
              "flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-colors " +
              (isOn(s) ? "border-primary bg-primary/15 text-foreground" : "border-border text-muted-foreground hover:bg-muted")
            }
          >
            {isOn(s) ? <Check className="size-3" /> : null}
            <span className="font-mono">
              SST{s.sst}
              {s.sd ? `/${s.sd}` : ""}
            </span>
            {s.sliceType ? <Badge variant="outline">{s.sliceType}</Badge> : null}
            {s.label ? <span className="text-muted-foreground">· {s.label}</span> : null}
          </button>
        ))}
        {data?.canWrite ? (
          <button
            type="button"
            onClick={() => setAdding((a) => !a)}
            className="flex items-center gap-1 rounded-full border border-dashed px-3 py-1 text-xs text-muted-foreground hover:bg-muted"
          >
            <Plus className="size-3" /> new slice
          </button>
        ) : null}
      </div>
      {adding ? (
        <div className="flex flex-wrap items-end gap-2 rounded-md border p-2">
          <LabeledMini label="Type">
            <select
              className="h-8 rounded-md border bg-background px-2 text-sm"
              value={sst}
              onChange={(e) => setSst(e.target.value)}
            >
              {SLICE_TYPES.map((t) => (
                <option key={t.name} value={t.sst}>
                  {t.name} (SST {t.sst})
                </option>
              ))}
            </select>
          </LabeledMini>
          <LabeledMini label="SD">
            <Input className="h-8 w-24 font-mono" placeholder="000001" value={sd} onChange={(e) => setSd(e.target.value.trim())} />
          </LabeledMini>
          <LabeledMini label="Label">
            <Input className="h-8 w-40" placeholder="Mission-critical" value={label} onChange={(e) => setLabel(e.target.value)} />
          </LabeledMini>
          <Button
            size="sm"
            disabled={!!sd && !/^[0-9A-Fa-f]{6}$/.test(sd)}
            onClick={async () => {
              const sstN = Number(sst);
              const type = SLICE_TYPES.find((t) => t.sst === sstN)?.name;
              if (await add({ sst: sstN, sd: sd || undefined, label, sliceType: type })) {
                onChange([...attached, sd ? { sst: sstN, sd } : { sst: sstN }]);
                setSd("");
                setLabel("");
                setAdding(false);
              }
            }}
          >
            Add &amp; attach
          </Button>
        </div>
      ) : null}
      <p className="text-[11px] text-muted-foreground">Click to attach/detach. {attached.length} attached.</p>
    </div>
  );
}

// ── TAC picker (attach from the TAC library) ────────────────────────
export function TacList({ value, onChange }: { value: unknown; onChange: (v: string[]) => void }) {
  const { data, isLoading, add } = useLibrary<Tac>("tac");
  const attached = asArray<string>(value);
  const toggle = (code: string) =>
    onChange(attached.includes(code) ? attached.filter((c) => c !== code) : [...attached, code]);

  const [code, setCode] = useState("");
  const [label, setLabel] = useState("");
  const [adding, setAdding] = useState(false);

  if (isLoading) return <Skeleton className="h-10" />;
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-2">
        {(data?.items ?? []).map((t) => {
          const on = attached.includes(t.code);
          return (
            <button
              key={t.id}
              type="button"
              onClick={() => toggle(t.code)}
              title={t.area}
              className={
                "flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs transition-colors " +
                (on ? "border-primary bg-primary/15 text-foreground" : "border-border text-muted-foreground hover:bg-muted")
              }
            >
              {on ? <Check className="size-3" /> : null}
              <span className="font-mono">{t.code}</span>
              {t.label ? <span className="text-muted-foreground">· {t.label}</span> : null}
            </button>
          );
        })}
        {data?.canWrite ? (
          <button
            type="button"
            onClick={() => setAdding((a) => !a)}
            className="flex items-center gap-1 rounded-full border border-dashed px-3 py-1 text-xs text-muted-foreground hover:bg-muted"
          >
            <Plus className="size-3" /> new TAC
          </button>
        ) : null}
      </div>
      {adding ? (
        <div className="flex items-end gap-2 rounded-md border p-2">
          <LabeledMini label="Code (6 hex)">
            <Input className="h-8 w-24 font-mono" placeholder="000001" value={code} onChange={(e) => setCode(e.target.value.trim())} />
          </LabeledMini>
          <LabeledMini label="Label">
            <Input className="h-8 w-40" placeholder="Downtown" value={label} onChange={(e) => setLabel(e.target.value)} />
          </LabeledMini>
          <Button
            size="sm"
            disabled={!/^[0-9A-Fa-f]{6}$/.test(code)}
            onClick={async () => {
              if (await add({ code, label })) {
                onChange([...attached, code]);
                setCode("");
                setLabel("");
                setAdding(false);
              }
            }}
          >
            Add &amp; attach
          </Button>
        </div>
      ) : null}
      <p className="text-[11px] text-muted-foreground">Click to attach/detach. {attached.length} attached.</p>
    </div>
  );
}

// ── DNN picker (attach from the DNN/APN library) ────────────────────
export function DnnPicker({ value, onChange }: { value: string[]; onChange: (v: string[]) => void }) {
  const { data, add } = useLibrary<Dnn>("dnn");
  const attached = value;
  const toggle = (name: string) =>
    onChange(attached.includes(name) ? attached.filter((n) => n !== name) : [...attached, name]);
  const [name, setName] = useState("");
  const [adding, setAdding] = useState(false);
  return (
    <div className="flex flex-wrap items-center gap-2">
      {(data?.items ?? []).map((d) => {
        const on = attached.includes(d.name);
        return (
          <button
            key={d.id}
            type="button"
            onClick={() => toggle(d.name)}
            title={d.ipv4Pool}
            className={
              "flex items-center gap-1 rounded-full border px-2.5 py-0.5 font-mono text-xs " +
              (on ? "border-primary bg-primary/15 text-foreground" : "border-border text-muted-foreground hover:bg-muted")
            }
          >
            {on ? <Check className="size-3" /> : null}
            {d.name}
          </button>
        );
      })}
      {data?.canWrite && !adding ? (
        <button type="button" onClick={() => setAdding(true)} className="rounded-full border border-dashed px-2.5 py-0.5 text-xs text-muted-foreground hover:bg-muted">
          <Plus className="inline size-3" /> DNN
        </button>
      ) : null}
      {adding ? (
        <span className="flex items-center gap-1">
          <Input
            className="h-7 w-28 font-mono"
            placeholder="internet"
            value={name}
            autoFocus
            onChange={(e) => setName(e.target.value.trim())}
            onKeyDown={async (e) => {
              if (e.key === "Enter" && name) {
                e.preventDefault();
                if (await add({ name })) onChange([...attached, name]);
                setName("");
                setAdding(false);
              }
            }}
          />
        </span>
      ) : null}
    </div>
  );
}

// ── Service picker (TS 29.519 allowedServices) ──────────────────────
export function ServicePicker({ value, onChange }: { value: string[]; onChange: (v: string[]) => void }) {
  const { data, add } = useLibrary<Service>("service");
  const attached = value;
  const toggle = (name: string) =>
    onChange(attached.includes(name) ? attached.filter((n) => n !== name) : [...attached, name]);
  const [name, setName] = useState("");
  const [adding, setAdding] = useState(false);
  return (
    <div className="flex flex-wrap items-center gap-2">
      {(data?.items ?? []).map((s) => {
        const on = attached.includes(s.name);
        const qos = [
          s.fiveQi ? `5QI ${s.fiveQi}` : "",
          s.resourceType,
          s.gbrDlKbps || s.gbrUlKbps ? `GBR ${s.gbrDlKbps ?? 0}/${s.gbrUlKbps ?? 0} kbps` : "",
        ].filter(Boolean).join(" ");
        return (
          <button
            key={s.id}
            type="button"
            onClick={() => toggle(s.name)}
            title={[s.label, s.category, qos].filter(Boolean).join(" · ")}
            className={
              "flex items-center gap-1 rounded-full border px-2.5 py-0.5 font-mono text-xs " +
              (on ? "border-primary bg-primary/15 text-foreground" : "border-border text-muted-foreground hover:bg-muted")
            }
          >
            {on ? <Check className="size-3" /> : null}
            {s.name}
          </button>
        );
      })}
      {/* Any name already attached but not (yet) in the library still shows
          as a chip so an ad-hoc identifier is never silently dropped. */}
      {attached
        .filter((n) => !(data?.items ?? []).some((s) => s.name === n))
        .map((n) => (
          <button
            key={`x-${n}`}
            type="button"
            onClick={() => toggle(n)}
            title="not in library — click to detach"
            className="flex items-center gap-1 rounded-full border border-primary bg-primary/15 px-2.5 py-0.5 font-mono text-xs text-foreground"
          >
            <Check className="size-3" />
            {n}
          </button>
        ))}
      {data?.canWrite && !adding ? (
        <button type="button" onClick={() => setAdding(true)} className="rounded-full border border-dashed px-2.5 py-0.5 text-xs text-muted-foreground hover:bg-muted">
          <Plus className="inline size-3" /> service
        </button>
      ) : null}
      {adding ? (
        <span className="flex items-center gap-1">
          <Input
            className="h-7 w-32 font-mono"
            placeholder="mcptt"
            value={name}
            autoFocus
            onChange={(e) => setName(e.target.value.trim())}
            onKeyDown={async (e) => {
              if (e.key === "Enter" && name) {
                e.preventDefault();
                await add({ name });
                if (!attached.includes(name)) onChange([...attached, name]);
                setName("");
                setAdding(false);
              }
            }}
          />
        </span>
      ) : null}
    </div>
  );
}

// ── Charging profile picker (TS 32.255) ─────────────────────────────
// Selecting a profile is a shortcut that stamps the rule/session's
// online/offline charging from the profile's method; the rating group
// is shown for context (it is the PCC rule's charging key). Returns the
// full profile so the caller can apply it, or null for "none".
export function ChargingProfilePicker({
  value,
  onChange,
}: {
  value: string;
  onChange: (p: ChargingProfile | null) => void;
}) {
  const { data } = useLibrary<ChargingProfile>("charging");
  const items = data?.items ?? [];
  const sel = items.find((p) => p.name === value);
  return (
    <div className="flex items-center gap-2">
      <select
        className="h-9 rounded-md border bg-background px-2 text-sm"
        value={value}
        onChange={(e) => onChange(items.find((p) => p.name === e.target.value) ?? null)}
      >
        <option value="">— none —</option>
        {items.map((p) => (
          <option key={p.id} value={p.name}>
            {p.name}
            {p.chargingMethod ? ` · ${p.chargingMethod}` : ""}
          </option>
        ))}
      </select>
      {sel ? (
        <span className="flex items-center gap-1 text-xs text-muted-foreground">
          {sel.ratingGroup ? <Badge variant="outline">RG {sel.ratingGroup}</Badge> : null}
          {sel.finalUnitAction ? <span>{sel.finalUnitAction}</span> : null}
        </span>
      ) : null}
    </div>
  );
}

// ── GUAMI builder ───────────────────────────────────────────────────
interface Guami {
  plmnId: PlmnRef;
  amfRegionId: string;
  amfSetId: string;
  amfPointer: string;
}
export function GuamiBuilder({ value, onChange }: { value: unknown; onChange: (v: Guami[]) => void }) {
  const { data } = useLibrary<Plmn>("plmn");
  const rows = asArray<Guami>(value);
  const plmns = data?.items ?? [];
  const patch = (i: number, p: Partial<Guami>) => onChange(rows.map((r, j) => (j === i ? { ...r, ...p } : r)));
  const add = () =>
    onChange([
      ...rows,
      {
        plmnId: plmns[0] ? { mcc: plmns[0].mcc, mnc: plmns[0].mnc } : { mcc: "001", mnc: "01" },
        amfRegionId: "01",
        amfSetId: "001",
        amfPointer: "00",
      },
    ]);
  return (
    <div className="space-y-2">
      {rows.map((g, i) => (
        <div key={i} className="flex flex-wrap items-end gap-2 rounded-md border p-2">
          <LabeledMini label="PLMN">
            <select
              className="h-8 rounded-md border bg-background px-2 text-sm"
              value={`${g.plmnId.mcc}-${g.plmnId.mnc}`}
              onChange={(e) => {
                const [mcc, mnc] = e.target.value.split("-");
                patch(i, { plmnId: { mcc: mcc!, mnc: mnc! } });
              }}
            >
              {plmns.map((p) => (
                <option key={p.id} value={`${p.mcc}-${p.mnc}`}>
                  {p.mcc}/{p.mnc}
                </option>
              ))}
            </select>
          </LabeledMini>
          <LabeledMini label="Region">
            <Input className="h-8 w-16 font-mono" value={g.amfRegionId} onChange={(e) => patch(i, { amfRegionId: e.target.value })} />
          </LabeledMini>
          <LabeledMini label="Set">
            <Input className="h-8 w-16 font-mono" value={g.amfSetId} onChange={(e) => patch(i, { amfSetId: e.target.value })} />
          </LabeledMini>
          <LabeledMini label="Pointer">
            <Input className="h-8 w-16 font-mono" value={g.amfPointer} onChange={(e) => patch(i, { amfPointer: e.target.value })} />
          </LabeledMini>
          <Button variant="ghost" size="sm" className="ml-auto" onClick={() => onChange(rows.filter((_, j) => j !== i))}>
            <X className="size-3.5" />
          </Button>
        </div>
      ))}
      <Button variant="outline" size="sm" onClick={add}>
        <Plus className="size-3.5" /> add GUAMI
      </Button>
    </div>
  );
}

// ── per-slice DNN builder (SMF/UPF info) ────────────────────────────
export function SliceDnnBuilder({
  value,
  onChange,
  innerKey,
}: {
  value: unknown;
  onChange: (v: unknown[]) => void;
  innerKey: "dnnSmfInfoList" | "dnnUpfInfoList";
}) {
  const { data } = useLibrary<Snssai>("snssai");
  type Row = { sNSSAI: SnssaiRef } & Record<string, unknown>;
  const rows = asArray<Row>(value);
  const slices = data?.items ?? [];
  const dnnsOf = (r: Row): string[] =>
    ((r[innerKey] as { dnn: string }[]) ?? []).map((d) => d.dnn);
  const setRow = (i: number, r: Row) => onChange(rows.map((x, j) => (j === i ? r : x)));
  const setDnns = (i: number, dnns: string[]) =>
    setRow(i, { ...rows[i]!, [innerKey]: dnns.map((d) => ({ dnn: d })) });
  const add = () =>
    onChange([
      ...rows,
      {
        sNSSAI: slices[0] ? snRef(slices[0]) : { sst: 1, sd: "000001" },
        [innerKey]: [{ dnn: "internet" }],
      },
    ]);

  return (
    <div className="space-y-2">
      {rows.map((r, i) => (
        <div key={i} className="space-y-2 rounded-md border p-2">
          <div className="flex items-center gap-2">
            <LabeledMini label="Slice">
              <select
                className="h-8 rounded-md border bg-background px-2 text-sm"
                value={refKeySnssai(r.sNSSAI)}
                onChange={(e) => {
                  const s = slices.find((x) => refKeySnssai(snRef(x)) === e.target.value);
                  if (s) setRow(i, { ...r, sNSSAI: snRef(s) });
                }}
              >
                {slices.map((s) => (
                  <option key={s.id} value={refKeySnssai(snRef(s))}>
                    SST{s.sst}
                    {s.sd ? `/${s.sd}` : ""} {s.label ? `· ${s.label}` : ""}
                  </option>
                ))}
              </select>
            </LabeledMini>
            <Button variant="ghost" size="sm" className="ml-auto" onClick={() => onChange(rows.filter((_, j) => j !== i))}>
              <X className="size-3.5" />
            </Button>
          </div>
          <div>
            <div className="mb-1 text-[10px] uppercase tracking-wide text-muted-foreground">DNNs</div>
            <DnnPicker value={dnnsOf(r)} onChange={(d) => setDnns(i, d)} />
          </div>
        </div>
      ))}
      <Button variant="outline" size="sm" onClick={add}>
        <Plus className="size-3.5" /> add slice
      </Button>
    </div>
  );
}

// ── Service / Slice profile builder (the SLA docs) ──────────────────
interface Thpt {
  guaThpt?: number;
  maxThpt?: number;
}
type Profile = Record<string, unknown>;

/**
 * TS 28.541 ServiceProfile (§6.3.3) / SliceProfile (§6.3.4) rows. Same
 * SLA shape, a few different field names — driven by `kind`. Throughput
 * is shown in Mbps but stored as kbps (the spec unit), so the operator
 * types 100 and the MOI gets 100000.
 */
export function ProfileBuilder({
  value,
  onChange,
  kind,
}: {
  value: unknown;
  onChange: (v: Profile[]) => void;
  kind: "service" | "slice";
}) {
  const rows = asArray<Profile>(value);
  const idKey = kind === "service" ? "serviceProfileId" : "sliceProfileId";
  const dlKey = kind === "service" ? "dLThptPerSlice" : "dLThptPerSliceSubnet";
  const ulKey = kind === "service" ? "uLThptPerSlice" : "uLThptPerSliceSubnet";
  const hasAvail = kind === "service";

  const patch = (i: number, p: Profile) => onChange(rows.map((r, j) => (j === i ? { ...r, ...p } : r)));
  const num = (v: unknown) => (v === undefined || v === "" ? undefined : Number(v));
  const mbps = (kbps: unknown) => (kbps === undefined ? "" : String(Number(kbps) / 1000));
  const toKbps = (m: string) => (m === "" ? undefined : Math.round(Number(m) * 1000));
  const thpt = (r: Profile, key: string) => (r[key] as Thpt) ?? {};

  const add = () =>
    onChange([
      ...rows,
      {
        [idKey]: `${kind === "service" ? "sp" : "slp"}-${rows.length + 1}`,
        ...(kind === "service" ? { sST: 1 } : { sNSSAIList: [{ sst: 1, sd: "000001" }] }),
        pLMNIdList: [{ mcc: "001", mnc: "01" }],
        maxNumberofUEs: 1000,
        latency: 20,
        ...(hasAvail ? { availability: 99.99 } : {}),
        [dlKey]: { guaThpt: 100000, maxThpt: 500000 },
        [ulKey]: { guaThpt: 50000, maxThpt: 200000 },
        coverageAreaTAList: ["000001"],
      },
    ]);

  return (
    <div className="space-y-3">
      {rows.map((r, i) => (
        <div key={i} className="space-y-3 rounded-md border p-3">
          <div className="flex items-center gap-2">
            <LabeledMini label="Profile id">
              <Input
                className="h-8 w-44 font-mono"
                value={String(r[idKey] ?? "")}
                onChange={(e) => patch(i, { [idKey]: e.target.value })}
              />
            </LabeledMini>
            <Button variant="ghost" size="sm" className="ml-auto" onClick={() => onChange(rows.filter((_, j) => j !== i))}>
              <X className="size-3.5" />
            </Button>
          </div>

          {/* slice binding */}
          {kind === "service" ? (
            <LabeledMini label="Slice / service type (SST)">
              <SnssaiSstPicker sst={Number(r.sST ?? 1)} onChange={(sst) => patch(i, { sST: sst })} />
            </LabeledMini>
          ) : (
            <div className="space-y-1">
              <div className="text-[10px] uppercase tracking-wide text-muted-foreground">Slices</div>
              <SnssaiPicker value={r.sNSSAIList} onChange={(v) => patch(i, { sNSSAIList: v })} />
            </div>
          )}

          {/* PLMNs */}
          <div className="space-y-1">
            <div className="text-[10px] uppercase tracking-wide text-muted-foreground">PLMNs</div>
            <PlmnPicker value={r.pLMNIdList} onChange={(v) => patch(i, { pLMNIdList: v })} />
          </div>

          {/* SLA numbers */}
          <div className="flex flex-wrap gap-3">
            <LabeledMini label="Max UEs">
              <Input type="number" className="h-8 w-24" value={String(r.maxNumberofUEs ?? "")} onChange={(e) => patch(i, { maxNumberofUEs: num(e.target.value) })} />
            </LabeledMini>
            <LabeledMini label="Latency (ms)">
              <Input type="number" className="h-8 w-24" value={String(r.latency ?? "")} onChange={(e) => patch(i, { latency: num(e.target.value) })} />
            </LabeledMini>
            {hasAvail ? (
              <LabeledMini label="Availability (%)">
                <Input type="number" step="0.01" className="h-8 w-28" value={String(r.availability ?? "")} onChange={(e) => patch(i, { availability: num(e.target.value) })} />
              </LabeledMini>
            ) : null}
          </div>

          <div className="flex flex-wrap gap-3">
            <LabeledMini label="DL guaranteed (Mbps)">
              <Input type="number" className="h-8 w-32" value={mbps(thpt(r, dlKey).guaThpt)} onChange={(e) => patch(i, { [dlKey]: { ...thpt(r, dlKey), guaThpt: toKbps(e.target.value) } })} />
            </LabeledMini>
            <LabeledMini label="DL max (Mbps)">
              <Input type="number" className="h-8 w-32" value={mbps(thpt(r, dlKey).maxThpt)} onChange={(e) => patch(i, { [dlKey]: { ...thpt(r, dlKey), maxThpt: toKbps(e.target.value) } })} />
            </LabeledMini>
            <LabeledMini label="UL guaranteed (Mbps)">
              <Input type="number" className="h-8 w-32" value={mbps(thpt(r, ulKey).guaThpt)} onChange={(e) => patch(i, { [ulKey]: { ...thpt(r, ulKey), guaThpt: toKbps(e.target.value) } })} />
            </LabeledMini>
            <LabeledMini label="UL max (Mbps)">
              <Input type="number" className="h-8 w-32" value={mbps(thpt(r, ulKey).maxThpt)} onChange={(e) => patch(i, { [ulKey]: { ...thpt(r, ulKey), maxThpt: toKbps(e.target.value) } })} />
            </LabeledMini>
          </div>

          <div className="space-y-1">
            <div className="text-[10px] uppercase tracking-wide text-muted-foreground">Coverage TACs</div>
            <TacList value={r.coverageAreaTAList} onChange={(v) => patch(i, { coverageAreaTAList: v })} />
          </div>
        </div>
      ))}
      <Button variant="outline" size="sm" onClick={add}>
        <Plus className="size-3.5" /> add profile
      </Button>
    </div>
  );
}

/** Single-SST picker for ServiceProfile.sST — chips from the library. */
function SnssaiSstPicker({ sst, onChange }: { sst: number; onChange: (sst: number) => void }) {
  const { data } = useLibrary<Snssai>("snssai");
  // Distinct SSTs offered by the library.
  const ssts = Array.from(new Set((data?.items ?? []).map((s) => s.sst))).sort((a, b) => a - b);
  const typeFor = (n: number) => SLICE_TYPES.find((t) => t.sst === n)?.name;
  return (
    <div className="flex flex-wrap gap-2">
      {ssts.map((n) => (
        <button
          key={n}
          type="button"
          onClick={() => onChange(n)}
          className={
            "flex items-center gap-1.5 rounded-full border px-3 py-1 text-xs " +
            (sst === n ? "border-primary bg-primary/15 text-foreground" : "border-border text-muted-foreground hover:bg-muted")
          }
        >
          {sst === n ? <Check className="size-3" /> : null}
          SST {n}
          {typeFor(n) ? <Badge variant="outline">{typeFor(n)}</Badge> : null}
        </button>
      ))}
    </div>
  );
}

// ── generic string tag list (DN refs, ...) ──────────────────────────
export function StringList({
  value,
  onChange,
  placeholder,
}: {
  value: unknown;
  onChange: (v: string[]) => void;
  placeholder?: string;
}) {
  const items = asArray<string>(value);
  const [t, setT] = useState("");
  return (
    <div className="space-y-2">
      <div className="flex flex-wrap gap-2">
        {items.map((x) => (
          <span key={x} className="flex items-center gap-1 rounded-full bg-muted px-2.5 py-1 font-mono text-xs">
            {x}
            <button type="button" onClick={() => onChange(items.filter((y) => y !== x))}>
              <X className="size-3" />
            </button>
          </span>
        ))}
        {items.length === 0 ? <span className="text-xs text-muted-foreground">none</span> : null}
      </div>
      <div className="flex items-center gap-2">
        <Input
          className="h-8 w-72 font-mono"
          placeholder={placeholder ?? "add a value…"}
          value={t}
          onChange={(e) => setT(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && t.trim()) {
              e.preventDefault();
              if (!items.includes(t.trim())) onChange([...items, t.trim()]);
              setT("");
            }
          }}
        />
        <Button
          size="sm"
          variant="outline"
          disabled={!t.trim()}
          onClick={() => {
            if (!items.includes(t.trim())) onChange([...items, t.trim()]);
            setT("");
          }}
        >
          <Plus className="size-3.5" /> add
        </Button>
      </div>
    </div>
  );
}

function snRef(s: Snssai): SnssaiRef {
  return s.sd ? { sst: s.sst, sd: s.sd } : { sst: s.sst };
}

function LabeledMini({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="space-y-1">
      <div className="text-[10px] uppercase tracking-wide text-muted-foreground">{label}</div>
      {children}
    </div>
  );
}
