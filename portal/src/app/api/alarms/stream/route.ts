import { auth } from "@/lib/auth";
import { listAlarms } from "@/lib/mns/client";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

/**
 * SSE stream of the alarm list. Polls mns-northbound every 5s and
 * pushes a snapshot. Real production swap-in is a WebSocket to a
 * fault MnS subscription, but operator UIs typically tolerate 5s
 * polling latency and this avoids a separate notification listener.
 */
export async function GET() {
  const session = await auth();
  if (!session) return new Response("unauthorized", { status: 401 });

  // Shared across start()/cancel(). The Web Streams runtime calls cancel()
  // on client disconnect (there is no controller.onCancel hook) — that is the
  // only reliable place to stop the timers, otherwise they keep firing
  // enqueue() on a closed controller ("Invalid state: Controller is already
  // closed"). Every enqueue is also guarded so a race can't slip through.
  let alive = true;
  let interval: ReturnType<typeof setInterval> | undefined;
  let keepalive: ReturnType<typeof setInterval> | undefined;
  const stop = () => {
    alive = false;
    if (interval) clearInterval(interval);
    if (keepalive) clearInterval(keepalive);
  };

  const stream = new ReadableStream({
    async start(controller) {
      const encoder = new TextEncoder();
      const enqueue = (chunk: string) => {
        if (!alive) return;
        try {
          controller.enqueue(encoder.encode(chunk));
        } catch {
          stop(); // controller closed underneath us — stop the timers
        }
      };
      const send = (event: string, data: unknown) =>
        enqueue(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`);

      const tick = async () => {
        if (!alive) return;
        try {
          const alarms = await listAlarms();
          send("snapshot", { ts: new Date().toISOString(), alarms });
        } catch (err) {
          send("error", { ts: new Date().toISOString(), message: (err as Error).message });
        }
      };

      await tick();
      interval = setInterval(tick, 5000);
      // Keep-alive ping so middleboxes don't kill the connection.
      keepalive = setInterval(() => enqueue(`: keepalive ${Date.now()}\n\n`), 20_000);
    },
    cancel() {
      stop(); // runtime calls this on disconnect — the real cleanup hook
    },
  });

  return new Response(stream, {
    headers: {
      "content-type": "text/event-stream",
      "cache-control": "no-cache, no-transform",
      connection: "keep-alive",
      "x-accel-buffering": "no",
    },
  });
}
