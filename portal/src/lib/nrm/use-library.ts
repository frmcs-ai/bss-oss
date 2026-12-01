import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { LibKind } from "./library";

/**
 * Shared building-block library hooks. One query key + fetch path for
 * every consumer (pickers, the Building Blocks page, the provisioning
 * forms) so a write in one place invalidates the others.
 */
export interface LibResp<T> {
  live: boolean;
  canWrite: boolean;
  items: T[];
  error?: string;
}

const libUrl = (kind: LibKind) => `/api/config/library/${kind}`;
export const libKey = (kind: LibKind) => ["config.library", kind] as const;

async function putBody(kind: LibKind, body: Record<string, unknown>): Promise<Response> {
  return fetch(libUrl(kind), {
    method: "PUT",
    headers: { "content-type": "application/json" },
    body: JSON.stringify(body),
  });
}

/** Read-only list of a library kind. */
export function useLibraryQuery<T>(kind: LibKind) {
  return useQuery({
    queryKey: libKey(kind),
    queryFn: async () => (await (await fetch(libUrl(kind))).json()) as LibResp<T>,
  });
}

/** Query + create/update (`put`) + delete (`del`) — the Building Blocks editor. */
export function useLibraryEditor<T>(kind: LibKind) {
  const qc = useQueryClient();
  const q = useLibraryQuery<T>(kind);
  const invalidate = () => qc.invalidateQueries({ queryKey: libKey(kind) });
  const put = useMutation({
    mutationFn: async (body: Record<string, unknown>) => {
      const res = await putBody(kind, body);
      if (!res.ok) throw new Error(((await res.json()) as { error?: string }).error ?? "failed");
    },
    onSettled: invalidate,
  });
  const del = useMutation({
    mutationFn: async (id: string) => {
      await fetch(`${libUrl(kind)}?id=${encodeURIComponent(id)}`, { method: "DELETE" });
    },
    onSettled: invalidate,
  });
  return { q, put, del };
}

/** Query + an inline `add` (for the attach-pickers that create on the fly). */
export function useLibraryAttach<T>(kind: LibKind) {
  const qc = useQueryClient();
  const q = useLibraryQuery<T>(kind);
  async function add(body: Record<string, unknown>) {
    const res = await putBody(kind, body);
    if (res.ok) qc.invalidateQueries({ queryKey: libKey(kind) });
    return res.ok;
  }
  return { ...q, add };
}
