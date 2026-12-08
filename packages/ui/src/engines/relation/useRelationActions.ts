/** Transport for RelationManager actions (SOLID: UI emits intents, this hook talks HTTP). */
import { useCallback } from "react";
import { toast } from "sonner";
import { jsonHeaders } from "@/lib/http";
import type { RelationManagerData } from "@quaestor/spec";

export interface RelationActionsArgs {
  baseUrl: string;
  recordId: string;
  relation: string;
  enabled: boolean;
  onData: (data: RelationManagerData) => void;
}

export interface RelationActions {
  onAttach?: (id: string | number) => Promise<void>;
  onDetach?: (id: string | number) => Promise<void>;
  onCreate?: (values: Record<string, unknown>) => Promise<void>;
  onDelete?: (id: string | number) => Promise<void>;
}

export function useRelationActions({
  baseUrl, recordId, relation, enabled, onData,
}: RelationActionsArgs): RelationActions {
  const url = `${baseUrl}/${recordId}/${relation}`;

  const request = useCallback(async (method: string, suffix = "", body?: unknown) => {
    try {
      const res = await fetch(url + suffix, {
        method,
        headers: jsonHeaders,
        body: body === undefined ? undefined : JSON.stringify(body),
      });
      if (!res.ok) throw new Error(`relation ${method} failed (${res.status})`);
      onData((await res.json()) as RelationManagerData);
    } catch {
      // RelationManager does not await these callbacks — never leave a rejected promise behind.
      toast.error("Не удалось обновить связи");
    }
  }, [url, onData]);

  if (!enabled) return {};
  return {
    onAttach: (id) => request("POST", "", { attach: [String(id)] }),
    onDetach: (id) => request("DELETE", `/${id}`),
    onCreate: (values) => request("POST", "", { data: values }),
    onDelete: (id) => request("DELETE", `/${id}`),
  };
}
