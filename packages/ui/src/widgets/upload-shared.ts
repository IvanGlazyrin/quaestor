/** Shared upload helpers for file-based widgets (fileupload, attach/media). */
import { xsrfHeaders } from "@/lib/http";

export const DEFAULT_UPLOAD_URL = "/admin/upload";

/** POST one file to the upload endpoint and return the stored path/URL. */
export async function uploadOne(url: string, file: File, disk?: string): Promise<string> {
  const form = new FormData();
  form.append("file", file);
  if (disk) form.append("disk", disk);
  const res = await fetch(url, { method: "POST", body: form, headers: xsrfHeaders() });
  if (!res.ok) throw new Error(String(res.status));
  const data = (await res.json().catch(() => ({}))) as Record<string, unknown>;
  const path = data.url ?? data.path ?? data.location ?? data.filename;
  if (typeof path === "string") return path;
  throw new Error("no-path");
}

/** Add ?resource= so the backend can enforce the resource's manage permission. */
export function withResource(url: string, resource?: string, field?: string): string {
  let next = url;
  if (resource && !/[?&]resource=/.test(next)) {
    next += `${next.includes("?") ? "&" : "?"}resource=${encodeURIComponent(resource)}`;
  }
  // The adapter resolves field-level accept/maxSize only for top-level form
  // fields; nested paths (repeater rows, pivot fields) are not resolvable and
  // would be rejected with 400, so they keep the global limits.
  const validField = field && /^[A-Za-z_][A-Za-z0-9_]*$/.test(field);
  if (validField && /[?&]resource=/.test(next) && !/[?&]field=/.test(next)) {
    next += `${next.includes("?") ? "&" : "?"}field=${encodeURIComponent(field)}`;
  }
  return next;
}
