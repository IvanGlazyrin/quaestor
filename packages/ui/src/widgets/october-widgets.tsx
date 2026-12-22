/** October CMS-compatible widgets not covered by basic/extra widgets. */
import { useState } from "react";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";
import { useT } from "@/lib/i18n";
import { DEFAULT_UPLOAD_URL, uploadOne, withResource } from "./upload-shared";
import type { WidgetProps } from "./widget-registry";
import { schemaOptions } from "@/lib/options";

export function SectionWidget({ schema, name }: WidgetProps) {
  return (
    <section data-field={name} className="md:col-span-2 border-t pt-3">
      {schema.label && <h3 className="text-sm font-semibold">{schema.label}</h3>}
      {schema.comment && <p className="text-sm text-muted-foreground">{schema.comment}</p>}
    </section>
  );
}

export function PartialWidget({ value, name, schema }: WidgetProps) {
  const registered = typeof schema.html === "string" ? schema.html : "";
  return (
    <div data-partial={stringValue(schema.path)} data-name={name} className="rounded border p-3 text-sm">
      {registered ? (
        // The server rendered this partial (Go html/template escapes record
        // values) and the YAML author already controls the admin, so the markup
        // is trusted like October's server-rendered partials.
        <div data-partial-html dangerouslySetInnerHTML={{ __html: registered }} />
      ) : (
        <span className="text-muted-foreground">Partial: {stringValue(schema.path) || schema.widget || name}</span>
      )}
      <input type="hidden" name={name} value={value == null ? "" : String(value)} readOnly />
    </div>
  );
}

export function CheckboxListWidget({
  value,
  onChange,
  schema,
  disabled,
  readonly,
  name,
  options,
}: WidgetProps<string[]>) {
  const selected = Array.isArray(value) ? value.map(String) : value ? [String(value)] : [];
  const opts = options ?? schemaOptions(schema);
  return (
    <div className="space-y-2" data-name={name}>
      {opts.map((o) => {
        const v = String(o.value);
        return (
          <label key={v} className="flex items-center gap-2 text-sm">
            <Checkbox
              checked={selected.includes(v)}
              disabled={disabled || readonly}
              onCheckedChange={(checked) => {
                if (checked === true) onChange([...selected, v]);
                else onChange(selected.filter((x) => x !== v));
              }}
            />
            {o.label}
          </label>
        );
      })}
    </div>
  );
}

export function BalloonSelectorWidget(props: WidgetProps<string[]>) {
  return <CheckboxListWidget {...props} />;
}

export function HintWidget({ schema }: WidgetProps) {
  return (
    <div className="rounded border p-3 text-sm text-muted-foreground">
      {schema.hint ?? schema.comment ?? schema.label}
    </div>
  );
}

export function HtmlWidget({ value, schema }: WidgetProps) {
  return <div data-html>{String(value ?? schema.html ?? "")}</div>;
}

export function ButtonWidget({ schema, disabled }: WidgetProps) {
  const label = schema.label ?? schema.prompt ?? "Button";
  const href = typeof schema.attributes?.href === "string" ? schema.attributes.href : "";
  if (href) {
    return (
      <Button asChild variant="outline">
        <a href={href}>{label}</a>
      </Button>
    );
  }
  return (
    <Button type="button" disabled={disabled}>
      {label}
    </Button>
  );
}

export function AttachWidget({
  value,
  onChange,
  schema,
  disabled,
  readonly,
  name,
  uploadUrl,
  resourceName,
}: WidgetProps) {
  const [pending, setPending] = useState<File | null>(null);
  const [uploading, setUploading] = useState(false);
  const [error, setError] = useState("");
  const t = useT();
  const endpoint = schema.uploadUrl ?? uploadUrl;
  const canUpload = Boolean(endpoint || resourceName);

  async function handleFile(file: File | null) {
    setPending(file);
    setError("");
    if (!file) return;
    if (!canUpload) {
      // No endpoint to send the bytes to: keep the legacy contract (the file
      // name lands in form state) and say clearly that nothing was uploaded.
      onChange(file.name);
      return;
    }
    setUploading(true);
    try {
      const url = withResource(endpoint ?? DEFAULT_UPLOAD_URL, resourceName, name);
      onChange(await uploadOne(url, file, schema.disk));
    } catch (e) {
      const message = e instanceof Error ? e.message : "";
      setError(message === "no-path" ? t("upload.noPath") : t("upload.error"));
    } finally {
      setUploading(false);
    }
  }

  return (
    <div className="space-y-2" data-attach={stringValue(schema.relation ?? schema.name)}>
      <Input
        name={name}
        type="file"
        accept={schema.accept}
        disabled={disabled || readonly || uploading}
        onChange={(e) => void handleFile(e.target.files?.[0] ?? null)}
      />
      {uploading && <span className="text-sm text-muted-foreground">{t("common.uploading")}</span>}
      {pending && !uploading && (
        <span className="text-sm text-muted-foreground">
          {pending.name}
          {!canUpload && " (not uploaded: no upload endpoint)"}
        </span>
      )}
      {error && <span className="text-sm text-destructive">{error}</span>}
      <input type="hidden" name={`${name}_existing`} value={value == null ? "" : String(value)} readOnly />
    </div>
  );
}

function stringValue(input: unknown): string {
  return typeof input === "string" ? input : input == null ? "" : String(input);
}
