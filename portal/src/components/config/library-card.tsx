"use client";

import { useState } from "react";
import type { LucideIcon } from "lucide-react";
import { Loader2, Pencil, Plus, Trash2, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import type { LibKind } from "@/lib/nrm/library";
import { useLibraryEditor } from "@/lib/nrm/use-library";

// Field-schema driving one add/edit form input. Numbers are just text
// (the API coerces); the form state is a flat {key: string|boolean}.
export type FieldValue = string | boolean;

export interface FieldDef {
  key: string;
  label: string;
  type: "text" | "select" | "checkbox";
  placeholder?: string;
  mono?: boolean;
  width?: string; // tailwind width class for text inputs (default w-28)
  options?: { value: string; label: string }[];
  trim?: boolean; // trim on change (default true; false for free-text labels)
  hidden?: (f: Record<string, FieldValue>) => boolean;
  disabled?: (f: Record<string, FieldValue>) => boolean;
}

export interface LibraryCardConfig<T> {
  kind: LibKind;
  title: string;
  icon: LucideIcon;
  addLabel: string;
  wide?: boolean; // span both grid columns
  blurb?: React.ReactNode;
  fields: FieldDef[];
  empty: Record<string, FieldValue>; // the "add new" form state
  toForm: (item: T) => Record<string, FieldValue>; // load a row for editing
  toBody: (f: Record<string, FieldValue>) => Record<string, unknown>; // PUT payload
  valid: (f: Record<string, FieldValue>) => boolean; // submit gate
  renderRow: (item: T) => React.ReactNode; // bespoke row display
}

/**
 * One building-block library card — list + add/edit form — driven by a
 * declarative field schema. The list rows, per-field inputs, edit/delete
 * actions and the editor+list (load-into-form → Save/upsert) behaviour
 * are all generic; only the schema and the row renderer are per-kind.
 */
export function LibraryCard<T extends { id: string }>({ config }: { config: LibraryCardConfig<T> }) {
  const { q, put, del } = useLibraryEditor<T>(config.kind);
  const [form, setForm] = useState<Record<string, FieldValue>>(config.empty);
  const [editId, setEditId] = useState<string | null>(null);
  const canWrite = q.data?.canWrite ?? false;
  const Icon = config.icon;
  const patch = (key: string, v: FieldValue) => setForm((f) => ({ ...f, [key]: v }));
  const reset = () => {
    setForm(config.empty);
    setEditId(null);
  };

  return (
    <Card className={config.wide ? "lg:col-span-2" : undefined}>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <Icon className="size-4" /> {config.title}
        </CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        {config.blurb ? <p className="text-xs text-muted-foreground">{config.blurb}</p> : null}
        {q.isLoading ? (
          <Skeleton className="h-24" />
        ) : (
          (q.data?.items ?? []).map((item) => (
            <div key={item.id} className="flex items-center justify-between rounded-md border p-2 text-sm">
              <div className="flex flex-wrap items-center gap-2">{config.renderRow(item)}</div>
              <RowActions
                disabled={!canWrite || del.isPending}
                onEdit={() => {
                  setForm(config.toForm(item));
                  setEditId(item.id);
                }}
                onDelete={() => del.mutate(item.id)}
              />
            </div>
          ))
        )}
        {canWrite ? (
          <div className="flex flex-wrap items-end gap-2 rounded-md border border-dashed p-2">
            {config.fields
              .filter((fd) => !fd.hidden?.(form))
              .map((fd) => (
                <FieldControl
                  key={fd.key}
                  fd={fd}
                  value={form[fd.key] ?? (fd.type === "checkbox" ? false : "")}
                  disabled={fd.disabled?.(form)}
                  onChange={(v) => patch(fd.key, v)}
                />
              ))}
            <SaveBtn
              editing={editId !== null}
              pending={put.isPending}
              disabled={!config.valid(form)}
              addLabel={config.addLabel}
              onCancel={reset}
              onSave={() => put.mutate(config.toBody(form), { onSuccess: reset })}
            />
          </div>
        ) : null}
      </CardContent>
    </Card>
  );
}

function FieldControl({
  fd,
  value,
  disabled,
  onChange,
}: {
  fd: FieldDef;
  value: FieldValue;
  disabled?: boolean;
  onChange: (v: FieldValue) => void;
}) {
  if (fd.type === "checkbox") {
    return (
      <label className="flex h-8 items-center gap-1 pb-1 text-xs">
        <input type="checkbox" checked={!!value} disabled={disabled} onChange={(e) => onChange(e.target.checked)} />
        {fd.label}
      </label>
    );
  }
  const control =
    fd.type === "select" ? (
      <select
        className="h-8 rounded-md border bg-background px-2 text-sm"
        value={String(value)}
        disabled={disabled}
        onChange={(e) => onChange(e.target.value)}
      >
        {fd.options?.map((o) => (
          <option key={o.value} value={o.value}>
            {o.label}
          </option>
        ))}
      </select>
    ) : (
      <Input
        className={`h-8 ${fd.width ?? "w-28"} ${fd.mono ? "font-mono" : ""}`}
        placeholder={fd.placeholder}
        value={String(value)}
        disabled={disabled}
        onChange={(e) => onChange(fd.trim === false ? e.target.value : e.target.value.trim())}
      />
    );
  return (
    <div className="space-y-1">
      <Label className="text-[10px] uppercase tracking-wide text-muted-foreground">{fd.label}</Label>
      {control}
    </div>
  );
}

// Per-row Edit + Delete (the core's editor+list pattern).
export function RowActions({ onEdit, onDelete, disabled }: { onEdit: () => void; onDelete: () => void; disabled?: boolean }) {
  return (
    <div className="flex items-center gap-0.5">
      <Button variant="ghost" size="sm" disabled={disabled} onClick={onEdit} title="Edit">
        <Pencil className="size-3.5" />
      </Button>
      <Button variant="ghost" size="sm" disabled={disabled} onClick={onDelete} title="Delete">
        <Trash2 className="size-3.5" />
      </Button>
    </div>
  );
}

// Form footer: "add X" when creating, "Save" + Cancel when editing.
export function SaveBtn({
  editing,
  pending,
  disabled,
  onSave,
  onCancel,
  addLabel,
}: {
  editing: boolean;
  pending: boolean;
  disabled?: boolean;
  onSave: () => void;
  onCancel: () => void;
  addLabel: string;
}) {
  return (
    <div className="flex items-center gap-2">
      <Button size="sm" disabled={disabled || pending} onClick={onSave}>
        {pending ? <Loader2 className="size-3.5 animate-spin" /> : <Plus className="size-3.5" />}
        {editing ? "Save" : addLabel}
      </Button>
      {editing ? (
        <Button variant="ghost" size="sm" onClick={onCancel} title="Cancel edit">
          <X className="size-3.5" /> cancel
        </Button>
      ) : null}
    </div>
  );
}
