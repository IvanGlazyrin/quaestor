/** Transport for RelationManager actions (SOLID: UI emits intents, this hook talks HTTP). */
import { useCallback } from "react";
import { toast } from "sonner";
import { jsonHeaders, xsrfHeaders } from "@/lib/http";
import { useT } from "@/lib/i18n";
import type { RelationManagerData } from "@quaestor/spec";

export interface RelationActionsArgs {
  baseUrl: string;
  recordId: string;
  relation: string;
  enabled: boolean;
  onData: (data: RelationManagerData) => void;
}

export interface RelationActions {
  onAttach?: (id: string | number, pivot?: Record<string, unknown>) => Promise<void>;
  onDetach?: (id: string | number) => Promise<void>;
  onUpdatePivot?: (id: string | number, pivot: Record<string, unknown>) => Promise<void>;
  onCreate?: (values: Record<string, unknown>) => Promise<void>;
  onDelete?: (id: string | number) => Promise<void>;
}

export function useRelationActions({
  baseUrl,
  recordId,
  relation,
  enabled,
  onData,
}: RelationActionsArgs): RelationActions {
  const url = `${baseUrl}/${recordId}/${relation}`;
  const t = useT();

  const request = useCallback(
    async (method: string, suffix = "", body?: unknown) => {
      try {
        const res = await fetch(url + suffix, {
          method,
          headers: { ...jsonHeaders, ...xsrfHeaders() },
          body: body === undefined ? undefined : JSON.stringify(body),
        });
        if (!res.ok) throw new Error(`relation ${method} failed (${res.status})`);
        onData((await res.json()) as RelationManagerData);
      } catch {
        // Surface failures as a toast: callers may fire-and-forget or await; never leave a rejected promise behind.
        toast.error(t("relation.failed"));
      }
    },
    [url, onData, t],
  );

  if (!enabled) return {};
  return {
    onAttach: (id, pivot) => request("POST", "", { attach: [String(id)], pivot: pivot ?? {} }),
    onDetach: (id) => request("DELETE", `/${id}`),
    onUpdatePivot: (id, pivot) => request("PUT", `/${id}`, { pivot }),
    onCreate: (values) => request("POST", "", { data: values }),
    onDelete: (id) => request("DELETE", `/${id}`),
  };
}
