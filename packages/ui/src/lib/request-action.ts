/**
 * October-style `data-request` actions for buttons: derive the backend action
 * URL from the current record page, parse `data-request-data` and POST it.
 *
 * The Go adapter serves `POST {BaseURL}/{resource}/{id}/actions/{handler}`
 * (see adapters/laravel-go/action.go); the UI knows the current page URL, so
 * `{resource}/{id}` comes from `window.location` instead of extra widget props.
 */
import { jsonMutationHeaders } from "@/lib/http";

/** JSON envelope returned by the action endpoint. */
export interface ActionResponse {
  ok?: boolean;
  handler?: string;
  /** Result data of the handler, returned as-is (the UI does not merge it into props). */
  data?: Record<string, unknown>;
  /** Navigate here after the action. */
  redirect?: string;
  flash?: { type?: string; message?: string };
  error?: string;
}

/** Non-2xx action response (or `ok: false`) with the HTTP status attached. */
export class ActionRequestError extends Error {
  readonly status: number;

  constructor(message: string, status: number) {
    super(message);
    this.name = "ActionRequestError";
    this.status = status;
  }
}

/**
 * Map the current record page to its action endpoint:
 * `/admin/todos/7/edit` + `onSave` -> `/admin/todos/7/actions/onSave`.
 * Returns null outside an edit page (there is no editable record to act on;
 * the preview form renders every field disabled).
 */
export function actionUrlFor(pathname: string, handler: string): string | null {
  const name = handler.trim();
  if (!name) return null;
  const parts = pathname.split("/").filter(Boolean);
  const page = parts[parts.length - 1];
  if (page !== "edit") return null;
  parts.pop();
  if (parts.length === 0) return null;
  return "/" + [...parts, "actions", encodeURIComponent(name)].join("/");
}

/**
 * Parse `data-request-data`: an object (YAML map), a JSON object string, or
 * October's `key: value, key2: value2` pairs. JSON-looking input is parsed as
 * JSON only: a broken JSON string is inert instead of leaking garbage keys
 * (`{"ids": [1` must not become a `{"ids"` key).
 */
export function parseRequestData(input: unknown): Record<string, unknown> {
  if (input == null) return {};
  if (typeof input === "object" && !Array.isArray(input)) return { ...(input as Record<string, unknown>) };
  if (typeof input !== "string") return {};
  const text = input.trim();
  if (!text) return {};
  if (text.startsWith("{") || text.startsWith("[")) {
    try {
      const parsed: unknown = JSON.parse(text);
      if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
        return parsed as Record<string, unknown>;
      }
    } catch {
      // Broken JSON: inert, never the pair parser.
    }
    return {};
  }
  const out: Record<string, unknown> = {};
  for (const pair of text.split(",")) {
    const colon = pair.indexOf(":");
    if (colon < 0) continue;
    const key = pair.slice(0, colon).trim();
    if (!key) continue;
    out[key] = coerceValue(pair.slice(colon + 1).trim());
  }
  return out;
}

function coerceValue(raw: string): unknown {
  if (raw === "true") return true;
  if (raw === "false") return false;
  if (raw === "null") return null;
  if ((raw.startsWith('"') && raw.endsWith('"')) || (raw.startsWith("'") && raw.endsWith("'"))) {
    return raw.slice(1, -1);
  }
  if (raw !== "" && !Number.isNaN(Number(raw))) return Number(raw);
  return raw;
}

/** POST one action and decode its envelope; throws ActionRequestError on failure. */
export async function postAction(url: string, data: Record<string, unknown>): Promise<ActionResponse> {
  const res = await fetch(url, {
    method: "POST",
    headers: jsonMutationHeaders(),
    body: JSON.stringify(data),
  });
  let body: ActionResponse = {};
  try {
    body = (await res.json()) as ActionResponse;
  } catch {
    // Empty or non-JSON body: the status still decides.
  }
  if (!res.ok || body.ok === false) {
    throw new ActionRequestError(body.error || `action failed (${res.status})`, res.status);
  }
  return body;
}
