/** Transport for RelationManager actions (SOLID: UI emits intents, this hook talks HTTP). */
import { useCallback, useRef } from "react";
import { toast } from "sonner";
import { jsonHeaders, xsrfHeaders } from "@/lib/http";
import { useT } from "@/lib/i18n";
import type { RelationManagerData } from "@quaestor/spec";
import { relationQueryUrl, type RelationQuery } from "./relation-query";

export interface RelationActionsArgs {
  baseUrl: string;
  recordId: string;
  relation: string;
  enabled: boolean;
  onData: (data: RelationManagerData) => void;
}

export interface RelationActions {
  /** Attach an existing record; the query keeps the response on the shown page. */
  onAttach?: (
    id: string | number,
    pivot?: Record<string, unknown>,
    query?: RelationQuery,
  ) => Promise<RelationManagerData | undefined>;
  onDetach?: (id: string | number, query?: RelationQuery) => Promise<RelationManagerData | undefined>;
  onUpdatePivot?: (
    id: string | number,
    pivot: Record<string, unknown>,
    query?: RelationQuery,
  ) => Promise<RelationManagerData | undefined>;
  onCreate?: (values: Record<string, unknown>, query?: RelationQuery) => Promise<RelationManagerData | undefined>;
  onDelete?: (id: string | number, query?: RelationQuery) => Promise<RelationManagerData | undefined>;
  /** Load one page (GET) and hand it to `onData`. */
  onLoad?: (query: RelationQuery) => Promise<RelationManagerData | undefined>;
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
  // Latest request wins: a slow page response must not overwrite a newer one.
  const loadSeq = useRef(0);

  const request = useCallback(
    async (
      method: string,
      suffix = "",
      body?: unknown,
      query?: RelationQuery,
    ): Promise<RelationManagerData | undefined> => {
      // A mutation makes any in-flight page load stale...
      const seq = ++loadSeq.current;
      try {
        const res = await fetch(relationQueryUrl(url + suffix, query), {
          method,
          headers: { ...jsonHeaders, ...xsrfHeaders() },
          body: body === undefined ? undefined : JSON.stringify(body),
        });
        if (!res.ok) throw new Error(`relation ${method} failed (${res.status})`);
        const data = (await res.json()) as RelationManagerData;
        // ...and a page load started after it makes its response stale too:
        // applying it would overwrite the newer page with an older one.
        if (seq !== loadSeq.current) return undefined;
        onData(data);
        return data;
      } catch {
        // Surface failures as a toast: callers may fire-and-forget or await; never leave a rejected promise behind.
        toast.error(t("relation.failed"));
        return undefined;
      }
    },
    [url, onData, t],
  );

  const load = useCallback(
    async (query: RelationQuery): Promise<RelationManagerData | undefined> => {
      const seq = ++loadSeq.current;
      try {
        const res = await fetch(relationQueryUrl(url, query), { method: "GET" });
        if (!res.ok) throw new Error(`relation GET failed (${res.status})`);
        const data = (await res.json()) as RelationManagerData;
        if (seq !== loadSeq.current) return undefined; // superseded by a newer request
        onData(data);
        return data;
      } catch {
        toast.error(t("relation.failed"));
        return undefined;
      }
    },
    [url, onData, t],
  );

  if (!enabled) return {};
  return {
    onLoad: load,
    onAttach: (id, pivot, query) => request("POST", "", { attach: [String(id)], pivot: pivot ?? {} }, query),
    onDetach: (id, query) => request("DELETE", `/${id}`, undefined, query),
    onUpdatePivot: (id, pivot, query) => request("PUT", `/${id}`, { pivot }, query),
    onCreate: (values, query) => request("POST", "", { data: values }, query),
    onDelete: (id, query) => request("DELETE", `/${id}`, undefined, query),
  };
}
