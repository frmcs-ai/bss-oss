import { env } from "@/lib/env";

export interface AuditEvent {
  actor: string;
  action: string;
  target: string;
  outcome: "success" | "failure";
  detail?: Record<string, unknown>;
}

/**
 * Emits a TMF688 event to the configured event-management endpoint.
 * Fails open — the portal must not block on audit, but logs the
 * failure so it shows up in the operator's log stream.
 */
export async function audit(evt: AuditEvent) {
  if (!env.TMF_EVENT_MGMT_URL) return;
  try {
    const body = {
      eventType: "PortalAudit",
      eventTime: new Date().toISOString(),
      domain: "portal",
      priority: "Normal",
      event: {
        actor: { id: evt.actor },
        action: evt.action,
        target: { id: evt.target },
        outcome: evt.outcome,
        detail: evt.detail ?? {},
      },
    };
    await fetch(env.TMF_EVENT_MGMT_URL + "/event", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(body),
      cache: "no-store",
    });
  } catch (err) {
    // eslint-disable-next-line no-console
    console.warn("audit emit failed", err);
  }
}
