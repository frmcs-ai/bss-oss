"use client";

import * as React from "react";
import { useTranslations } from "next-intl";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { Check, X, Filter } from "lucide-react";
import type { Alarm } from "@/lib/mns/client";
import { SeverityBadge, type Severity } from "@/components/common/severity-badge";
import { Timestamp } from "@/components/common/timestamp";
import { EmptyState } from "@/components/common/empty-state";
import { ErrorBanner } from "@/components/common/error-banner";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";

const FILTERS = ["all", "critical", "major", "minor", "warning", "info", "cleared"] as const;

export function AlarmTable({ initialFilter = "all" }: { initialFilter?: (typeof FILTERS)[number] }) {
  const t = useTranslations("noc.alarms");
  const tc = useTranslations("common");
  const [filter, setFilter] = React.useState<(typeof FILTERS)[number]>(initialFilter);
  const qc = useQueryClient();
  const [stream, setStream] = React.useState<{ alarms: Alarm[]; error?: string } | null>(null);

  // Live feed via SSE. Falls back to polling via the GET route below
  // if the stream errors.
  React.useEffect(() => {
    const es = new EventSource("/api/alarms/stream");
    es.addEventListener("snapshot", (e) => {
      try {
        const data = JSON.parse((e as MessageEvent).data) as { alarms: Alarm[] };
        setStream({ alarms: data.alarms });
      } catch (err) {
        setStream({ alarms: [], error: (err as Error).message });
      }
    });
    es.addEventListener("error", () => {
      setStream((s) => s ?? { alarms: [], error: "stream disconnected" });
    });
    return () => es.close();
  }, []);

  const fallback = useQuery({
    queryKey: ["alarms-rest"],
    queryFn: async () => {
      const res = await fetch("/api/alarms");
      const json = (await res.json()) as { alarms: Alarm[]; error?: string };
      return json;
    },
    enabled: stream === null,
    refetchInterval: 10_000,
  });

  const source = stream ?? fallback.data ?? null;
  const alarms = source?.alarms ?? [];
  const errMsg = source?.error;

  const rows = React.useMemo(() => {
    let r = alarms.slice();
    if (filter !== "all") {
      r = r.filter((a) => {
        if (filter === "cleared") return a.notificationType === "notifyClearedAlarm";
        return a.perceivedSeverity === filter;
      });
    }
    r.sort(
      (a, b) =>
        severityWeight(b.perceivedSeverity) - severityWeight(a.perceivedSeverity) ||
        Date.parse(b.alarmRaisedTime) - Date.parse(a.alarmRaisedTime),
    );
    return r;
  }, [alarms, filter]);

  return (
    <div className="space-y-3">
      <div className="flex items-center gap-2">
        <Filter className="size-4 text-muted-foreground" aria-hidden />
        <Select value={filter} onValueChange={(v) => setFilter(v as (typeof FILTERS)[number])}>
          <SelectTrigger className="w-[200px]">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {FILTERS.map((f) => (
              <SelectItem key={f} value={f}>
                {t(`filters.${f}`)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <div className="ms-auto text-xs text-muted-foreground">
          {rows.length} / {alarms.length}
        </div>
      </div>

      {errMsg ? <ErrorBanner message={tc("error")} hint={errMsg} /> : null}

      {rows.length === 0 ? (
        <EmptyState title={tc("empty")} />
      ) : (
        <div className="rounded-lg border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-[110px]">{t("cols.severity")}</TableHead>
                <TableHead className="w-[160px]">{t("cols.raised")}</TableHead>
                <TableHead>{t("cols.source")}</TableHead>
                <TableHead>{t("cols.probableCause")}</TableHead>
                <TableHead>{t("cols.specificProblem")}</TableHead>
                <TableHead className="w-[80px]">{t("cols.ack")}</TableHead>
                <TableHead className="w-[160px] text-end">{t("cols.actions")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((a) => (
                <TableRow key={a.alarmId}>
                  <TableCell>
                    <SeverityBadge severity={a.perceivedSeverity as Severity} />
                  </TableCell>
                  <TableCell className="text-muted-foreground">
                    <Timestamp value={a.alarmRaisedTime} />
                  </TableCell>
                  <TableCell className="font-mono text-xs">{a.objectInstance}</TableCell>
                  <TableCell>{a.probableCause}</TableCell>
                  <TableCell className="text-muted-foreground">{a.specificProblem ?? "—"}</TableCell>
                  <TableCell>
                    {a.ackState === "acknowledged" ? (
                      <Check className="size-4 text-severity-cleared" aria-label="acked" />
                    ) : (
                      <X className="size-4 text-muted-foreground" aria-label="unacked" />
                    )}
                  </TableCell>
                  <TableCell className="text-end">
                    <div className="flex justify-end gap-1">
                      <AckButton alarm={a} onMutated={() => qc.invalidateQueries({ queryKey: ["alarms-rest"] })} />
                      <ClearButton alarm={a} onMutated={() => qc.invalidateQueries({ queryKey: ["alarms-rest"] })} />
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  );
}

function severityWeight(s: string) {
  return { critical: 5, major: 4, minor: 3, warning: 2, info: 1, indeterminate: 0, cleared: -1 }[
    s as Severity
  ] ?? 0;
}

function AckButton({ alarm, onMutated }: { alarm: Alarm; onMutated: () => void }) {
  const t = useTranslations("noc.alarms.ackDialog");
  const tc = useTranslations("common");
  const [open, setOpen] = React.useState(false);
  const [note, setNote] = React.useState("");
  const [busy, setBusy] = React.useState(false);

  async function submit() {
    setBusy(true);
    try {
      await fetch("/api/alarms", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ alarmId: alarm.alarmId, op: "ack", note }),
      });
      setOpen(false);
      onMutated();
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button size="sm" variant="outline" disabled={alarm.ackState === "acknowledged"}>
          {tc("ackThis")}
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{t("title")}</DialogTitle>
          <DialogDescription>{t("body")}</DialogDescription>
        </DialogHeader>
        <div className="space-y-2">
          <Label htmlFor="ack-note">{t("note")}</Label>
          <Input id="ack-note" value={note} onChange={(e) => setNote(e.target.value)} />
        </div>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="ghost">{tc("cancel")}</Button>
          </DialogClose>
          <Button onClick={submit} disabled={busy}>
            {t("confirm")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}

function ClearButton({ alarm, onMutated }: { alarm: Alarm; onMutated: () => void }) {
  const t = useTranslations("noc.alarms.clearDialog");
  const tc = useTranslations("common");
  const [open, setOpen] = React.useState(false);
  const [reason, setReason] = React.useState("");
  const [busy, setBusy] = React.useState(false);

  async function submit() {
    setBusy(true);
    try {
      await fetch("/api/alarms", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ alarmId: alarm.alarmId, op: "clear", note: reason }),
      });
      setOpen(false);
      onMutated();
    } finally {
      setBusy(false);
    }
  }

  return (
    <Dialog open={open} onOpenChange={setOpen}>
      <DialogTrigger asChild>
        <Button
          size="sm"
          variant="outline"
          disabled={alarm.notificationType === "notifyClearedAlarm"}
        >
          {tc("clearThis")}
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-md">
        <DialogHeader>
          <DialogTitle>{t("title")}</DialogTitle>
          <DialogDescription>{t("body")}</DialogDescription>
        </DialogHeader>
        <div className="space-y-2">
          <Label htmlFor="clear-reason">{t("reason")}</Label>
          <Input id="clear-reason" value={reason} onChange={(e) => setReason(e.target.value)} />
        </div>
        <DialogFooter>
          <DialogClose asChild>
            <Button variant="ghost">{tc("cancel")}</Button>
          </DialogClose>
          <Button variant="destructive" onClick={submit} disabled={busy}>
            {t("confirm")}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
