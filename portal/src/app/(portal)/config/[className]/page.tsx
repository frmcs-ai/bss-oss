"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ArrowLeft, Loader2, Pencil, Plus, Trash2, X } from "lucide-react";
import { PageHeader } from "@/components/common/page-header";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Timestamp } from "@/components/common/timestamp";
import type { MOI } from "@/lib/mns/client";
import { nrmClass, templateFor, type AttrDef } from "@/lib/nrm/schema";
import {
  GuamiBuilder,
  PlmnPicker,
  ProfileBuilder,
  SliceDnnBuilder,
  SnssaiPicker,
  StringList,
  TacList,
} from "@/components/config/field-widgets";

interface ListResp {
  live: boolean;
  canWrite: boolean;
  mois: MOI[];
  error?: string;
}

export default function Page() {
  const params = useParams<{ className: string }>();
  const className = params.className;
  const cls = nrmClass(className);
  const qc = useQueryClient();
  const [editing, setEditing] = useState<{ id: string; attrs: Record<string, unknown> } | null>(
    null,
  );

  const { data, isLoading } = useQuery({
    queryKey: ["config.nrm", className],
    queryFn: async () => (await (await fetch(`/api/config/nrm/${className}`)).json()) as ListResp,
    enabled: !!cls,
  });

  const del = useMutation({
    mutationFn: async (id: string) => {
      const res = await fetch(`/api/config/nrm/${className}?id=${encodeURIComponent(id)}`, {
        method: "DELETE",
      });
      if (!res.ok) throw new Error(((await res.json()) as { error?: string }).error ?? "delete failed");
    },
    onSettled: () => qc.invalidateQueries({ queryKey: ["config.nrm"] }),
  });

  // Scroll the inline form into view when it opens.
  const editorRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (editing) editorRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
  }, [editing]);

  if (!cls) {
    return (
      <div className="space-y-4">
        <PageHeader title="Unknown class" subtitle={className} />
        <Link href="/config" className="text-sm underline">
          Back to network configuration
        </Link>
      </div>
    );
  }

  // Write capability is a ROLE question, not "did the list load". Only
  // disable the create/edit controls when the API has positively told
  // us the caller lacks the role (live read that returned canWrite:false).
  // A failed/loading read must not block creating the first instance.
  const writeBlocked = data?.live === true && data.canWrite === false;

  return (
    <div className="space-y-6">
      <PageHeader title={cls.label} subtitle={cls.description} />
      <div className="flex flex-wrap items-center gap-3">
        <Link href="/config" className="flex items-center gap-1 text-sm text-muted-foreground hover:underline">
          <ArrowLeft className="size-3.5" /> All classes
        </Link>
        <span className="font-mono text-xs text-muted-foreground">
          {cls.className} · {cls.specRef}
        </span>
        <Button
          size="sm"
          className="ml-auto"
          disabled={writeBlocked}
          onClick={() => setEditing({ id: "", attrs: templateFor(cls) })}
        >
          <Plus className="size-4" /> New instance
        </Button>
      </div>

      {data && !data.live ? (
        <div className="rounded-md border border-severity-major/40 bg-severity-major/10 p-3 text-sm">
          Provisioning MnS unreachable{data.error ? ` — ${data.error}` : ""} — you can still open the
          editor, but saving needs the MnS reachable.
        </div>
      ) : null}

      {/* Inline editor — a form on the page (no modal). */}
      {editing ? (
        <Card ref={editorRef} className="scroll-mt-4 border-primary/40">
          <CardHeader className="flex flex-row items-center justify-between space-y-0">
            <CardTitle className="text-base">
              {editing.id === "" ? `New ${cls.label}` : `Edit ${cls.className} / ${editing.id}`}
            </CardTitle>
            <Button variant="ghost" size="sm" onClick={() => setEditing(null)}>
              <X className="size-4" /> Cancel
            </Button>
          </CardHeader>
          <CardContent>
            <Editor
              className={className}
              label={cls.label}
              attrs={cls.attributes}
              instanceId={editing.id}
              initial={editing.attrs}
              onSaved={() => {
                setEditing(null);
                qc.invalidateQueries({ queryKey: ["config.nrm"] });
              }}
            />
          </CardContent>
        </Card>
      ) : null}

      <Card>
        <CardHeader>
          <CardTitle className="flex items-center justify-between">
            <span>Instances</span>
            {editing ? (
              <span className="text-xs font-normal text-muted-foreground">
                {data?.mois.length ?? 0} hidden while editing
              </span>
            ) : null}
          </CardTitle>
        </CardHeader>
        <CardContent className={editing ? "hidden" : "space-y-2"}>
          {isLoading ? (
            <Skeleton className="h-24" />
          ) : (data?.mois.length ?? 0) === 0 ? (
            <p className="text-sm text-muted-foreground">
              No {cls.className} instances yet — click <span className="font-medium">New instance</span> to
              configure one.
            </p>
          ) : (
            data!.mois.map((m) => (
              <div key={m.id} className="flex items-center justify-between rounded-md border p-3">
                <div>
                  <div className="font-mono text-sm">{m.id}</div>
                  <div className="text-xs text-muted-foreground">
                    updated <Timestamp value={m.updated} />
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={writeBlocked}
                    onClick={() => setEditing({ id: m.id, attrs: m.attributes })}
                  >
                    <Pencil className="size-3.5" /> Edit
                  </Button>
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={writeBlocked || del.isPending}
                    onClick={() => {
                      if (confirm(`Delete ${cls.className}/${m.id}?`)) del.mutate(m.id);
                    }}
                  >
                    <Trash2 className="size-3.5" />
                  </Button>
                </div>
              </div>
            ))
          )}
        </CardContent>
      </Card>

    </div>
  );
}

/** Schema-driven attribute editor: scalars get typed fields, structured
 *  attributes get FRIENDLY builders (attach PLMNs/slices as chips, TAC
 *  tags, GUAMI/DNN rows), with an Advanced (JSON) escape hatch. */
function Editor({
  className,
  attrs,
  instanceId,
  initial,
  onSaved,
}: {
  className: string;
  label: string;
  attrs: readonly AttrDef[];
  instanceId: string;
  initial: Record<string, unknown>;
  onSaved: () => void;
}) {
  const isNew = instanceId === "";
  const [id, setId] = useState(instanceId);
  // Scalars held as strings; structured/json attrs held as parsed values.
  const init = useMemo(() => {
    const f: Record<string, string> = {};
    const j: Record<string, unknown> = {};
    for (const a of attrs) {
      const v = initial[a.name] ?? a.default;
      if (a.type === "json") j[a.name] = v ?? (a.widget && a.widget !== "json" ? [] : null);
      else if (a.type === "boolean") f[a.name] = String(v ?? false);
      else f[a.name] = v === undefined || v === null ? "" : String(v);
    }
    return { f, j };
  }, [attrs, initial]);
  const [form, setForm] = useState(init.f);
  const [jvals, setJvals] = useState(init.j);

  const setJ = (name: string, v: unknown) => setJvals((s) => ({ ...s, [name]: v }));

  const save = useMutation({
    mutationFn: async () => {
      const attributes: Record<string, unknown> = {};
      for (const a of attrs) {
        if (a.type === "json") {
          // Every structured attribute is edited by a form widget.
          const v = jvals[a.name];
          if (v !== null && v !== undefined) attributes[a.name] = v;
        } else if (a.type === "number") {
          if (form[a.name] !== "") attributes[a.name] = Number(form[a.name]);
        } else if (a.type === "boolean") {
          attributes[a.name] = form[a.name] === "true";
        } else if (form[a.name] !== "") {
          attributes[a.name] = form[a.name];
        }
      }
      const res = await fetch(`/api/config/nrm/${className}`, {
        method: "PUT",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ id, attributes }),
      });
      const body = (await res.json()) as { error?: string };
      if (!res.ok) throw new Error(body.error ?? `HTTP ${res.status}`);
    },
    onSuccess: onSaved,
  });

  const scalars = attrs.filter((a) => a.type !== "json");
  const structured = attrs.filter((a) => a.type === "json");

  return (
    <div className="space-y-5">
      <p className="font-mono text-[11px] text-muted-foreground">{className}</p>
        <div className="space-y-1.5">
          <Label className="text-xs">Instance id (MOI id / DN leaf)</Label>
          <Input
            className="font-mono"
            placeholder="e.g. amf-frmcs-1"
            value={id}
            disabled={!isNew}
            onChange={(e) => setId(e.target.value.trim())}
          />
        </div>

        {/* Scalars */}
        <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
          {scalars.map((a) => (
            <div key={a.name} className="space-y-1.5">
              <FieldLabel a={a} />
              {a.type === "enum" ? (
                <select
                  className="h-9 w-full rounded-md border bg-background px-3 text-sm"
                  value={form[a.name]}
                  onChange={(e) => setForm((f) => ({ ...f, [a.name]: e.target.value }))}
                >
                  {(a.options ?? []).map((o) => (
                    <option key={o} value={o}>
                      {o}
                    </option>
                  ))}
                </select>
              ) : a.type === "boolean" ? (
                <select
                  className="h-9 w-full rounded-md border bg-background px-3 text-sm"
                  value={form[a.name]}
                  onChange={(e) => setForm((f) => ({ ...f, [a.name]: e.target.value }))}
                >
                  <option value="false">false</option>
                  <option value="true">true</option>
                </select>
              ) : (
                <Input
                  type={a.type === "number" ? "number" : "text"}
                  value={form[a.name]}
                  onChange={(e) => setForm((f) => ({ ...f, [a.name]: e.target.value }))}
                />
              )}
              {a.hint ? <p className="text-[11px] text-muted-foreground">{a.hint}</p> : null}
            </div>
          ))}
        </div>

        {/* Structured — friendly builders + advanced JSON */}
        {structured.map((a) => {
          return (
            <div key={a.name} className="space-y-2 rounded-md border p-3">
              <FieldLabel a={a} />
              {a.hint ? <p className="text-[11px] text-muted-foreground">{a.hint}</p> : null}

              {a.widget === "plmnRefs" ? (
                <PlmnPicker value={jvals[a.name]} onChange={(v) => setJ(a.name, v)} />
              ) : a.widget === "snssaiRefs" ? (
                <SnssaiPicker value={jvals[a.name]} onChange={(v) => setJ(a.name, v)} />
              ) : a.widget === "tacList" ? (
                <TacList value={jvals[a.name]} onChange={(v) => setJ(a.name, v)} />
              ) : a.widget === "guamiList" ? (
                <GuamiBuilder value={jvals[a.name]} onChange={(v) => setJ(a.name, v)} />
              ) : a.widget === "sliceDnnList" ? (
                <SliceDnnBuilder
                  value={jvals[a.name]}
                  innerKey={a.name === "sNSSAIUpfInfoList" ? "dnnUpfInfoList" : "dnnSmfInfoList"}
                  onChange={(v) => setJ(a.name, v)}
                />
              ) : a.widget === "serviceProfileList" ? (
                <ProfileBuilder value={jvals[a.name]} kind="service" onChange={(v) => setJ(a.name, v)} />
              ) : a.widget === "sliceProfileList" ? (
                <ProfileBuilder value={jvals[a.name]} kind="slice" onChange={(v) => setJ(a.name, v)} />
              ) : a.widget === "stringList" ? (
                <StringList value={jvals[a.name]} onChange={(v) => setJ(a.name, v)} placeholder="e.g. ManagedElement=me-1,AMFFunction=amf-1" />
              ) : null}
            </div>
          );
        })}

        <div className="flex items-center gap-3 pt-1">
          <Button onClick={() => save.mutate()} disabled={save.isPending || !id}>
            {save.isPending ? <Loader2 className="size-4 animate-spin" /> : null}
            {isNew ? "Create" : "Save"}
          </Button>
          {save.isError ? (
            <span className="font-mono text-xs text-severity-critical">{(save.error as Error).message}</span>
          ) : null}
        </div>
    </div>
  );
}

function FieldLabel({ a }: { a: AttrDef }) {
  return (
    <Label className="flex flex-wrap items-center gap-2 text-xs">
      {a.label}
      {a.required ? <span className="text-severity-critical">*</span> : null}
      <span className="font-mono text-[10px] text-muted-foreground/70">{a.specRef}</span>
    </Label>
  );
}
