/** fileupload widget: uploads to POST /admin/upload, stores returned URL/path. */
import { useRef, useState } from "react";
import { Upload, X, FileIcon } from "lucide-react";
import { Button } from "@/components/ui/button";
import { toast } from "sonner";
import type { WidgetProps } from "./widget-registry";

const DEFAULT_UPLOAD_URL = "/admin/upload";

export function FileUploadWidget(props: WidgetProps) {
  const { schema, value, onChange, disabled, readonly, uploadUrl } = props;
  const multiple = schema.mode === "multiple";
  const isImage = schema.mode === "image";
  const [uploading, setUploading] = useState(false);
  const inputRef = useRef<HTMLInputElement>(null);

  const current: string[] = multiple
    ? Array.isArray(value)
      ? value.map(String)
      : value
        ? [String(value)]
        : []
    : value
      ? [String(value)]
      : [];

  async function handleFiles(files: FileList | null) {
    if (!files || files.length === 0) return;
    const list = Array.from(files);
    if (schema.maxSize) {
      for (const f of list) {
        if (f.size / 1024 > schema.maxSize) {
          toast.error(`${f.name}: превышает ${schema.maxSize} КБ`);
          return;
        }
      }
    }
    setUploading(true);
    try {
      const url = schema.uploadUrl ?? uploadUrl ?? DEFAULT_UPLOAD_URL;
      const uploaded: string[] = [];
      for (const file of list) {
        const path = await uploadOne(url, file, schema.disk);
        uploaded.push(path);
      }
      if (multiple) {
        onChange([...current, ...uploaded]);
      } else {
        onChange(uploaded[uploaded.length - 1] ?? "");
      }
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "Ошибка загрузки");
    } finally {
      setUploading(false);
      if (inputRef.current) inputRef.current.value = "";
    }
  }

  function remove(path: string) {
    if (multiple) onChange(current.filter((p) => p !== path));
    else onChange("");
  }

  return (
    <div className="space-y-2">
      <input
        ref={inputRef}
        type="file"
        className="hidden"
        multiple={multiple}
        accept={schema.accept ?? (isImage ? "image/*" : undefined)}
        disabled={disabled || readonly || uploading}
        onChange={(e) => handleFiles(e.target.files)}
      />
      <Button
        type="button"
        variant="outline"
        disabled={disabled || readonly || uploading}
        onClick={() => inputRef.current?.click()}
      >
        <Upload className="mr-2 size-4" />
        {uploading ? "Загрузка…" : "Выбрать файл"}
      </Button>

      {current.length > 0 && (
        <ul className="space-y-1">
          {current.map((p) => (
            <li key={p} className="flex items-center justify-between gap-2 rounded border px-2 py-1 text-sm">
              <span className="flex min-w-0 items-center gap-2 truncate">
                {isImage ? (
                  <img src={p} alt="" className="size-6 shrink-0 rounded object-cover" />
                ) : (
                  <FileIcon className="size-4 shrink-0" />
                )}
                <span className="truncate">{p}</span>
              </span>
              {!disabled && !readonly && (
                <button type="button" onClick={() => remove(p)} aria-label="Удалить">
                  <X className="size-4" />
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

async function uploadOne(url: string, file: File, disk?: string): Promise<string> {
  const form = new FormData();
  form.append("file", file);
  if (disk) form.append("disk", disk);
  const res = await fetch(url, { method: "POST", body: form, headers: { "X-Requested-With": "XMLHttpRequest" } });
  if (!res.ok) throw new Error(`Ошибка загрузки (${res.status})`);
  const data = (await res.json().catch(() => ({}))) as Record<string, unknown>;
  const path = data.url ?? data.path ?? data.location ?? data.filename;
  if (typeof path === "string") return path;
  throw new Error("Сервер не вернул путь к файлу");
}
