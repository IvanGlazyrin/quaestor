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
export function withResource(url: string, resource?: string): string {
  if (!resource || /[?&]resource=/.test(url)) return url;
  return `${url}${url.includes("?") ? "&" : "?"}resource=${encodeURIComponent(resource)}`;
}
