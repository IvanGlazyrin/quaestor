/**
 * Interactive widget playground used by the documentation site (iframe).
 * One widget per page (`?type=<widget>`), previewed through the real
 * FieldRenderer + WidgetRegistry inside a minimal RHF form.
 */
import { useEffect, useMemo, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { useForm } from "react-hook-form";
import { stringify } from "yaml";
import { Check, Copy, RotateCcw } from "lucide-react";
import "../src/styles/globals.css";
import { registerBuiltinWidgets } from "../src/widgets/register-builtins";
import { FieldRenderer } from "../src/engines/form/field-renderer";
import { validateValue } from "../src/lib/rules";
import { Input } from "../src/components/ui/input";
import { Textarea } from "../src/components/ui/textarea";
import { Switch } from "../src/components/ui/switch";
import { Label } from "../src/components/ui/label";
import { Button } from "../src/components/ui/button";
import { Toaster } from "../src/components/ui/sonner";
import {
  SPECIAL_PATHS,
  WIDGET_TYPES,
  buildSchema,
  controlsFor,
  initialControlValues,
  isPlaygroundWidgetType,
  startingValue,
  type ControlDef,
  type ControlValues,
  type PlaygroundWidgetType,
} from "./playground-controls";

registerBuiltinWidgets();

/* ------------------------------------------------------------------ */
/* Mock upload endpoint                                                */
/* ------------------------------------------------------------------ */

const SAMPLE_IMAGE =
  "data:image/svg+xml," +
  encodeURIComponent(
    "<svg xmlns='http://www.w3.org/2000/svg' width='64' height='64'><rect width='64' height='64' rx='8' fill='#6366f1'/><circle cx='32' cy='26' r='10' fill='#e0e7ff'/><path d='M12 56c4-12 12-18 20-18s16 6 20 18z' fill='#e0e7ff'/></svg>",
  );

/** Configured from the controls; read by the fetch interceptor below. */
const uploadMock = { path: "/uploads/mock-file.pdf", imageMode: false };

// Intercept uploads so fileupload works without a backend (the demo has none).
const nativeFetch = window.fetch.bind(window);
window.fetch = async (input: RequestInfo | URL, init?: RequestInit) => {
  const url = typeof input === "string" ? input : input instanceof URL ? input.href : input.url;
  if (url.startsWith("/admin/upload")) {
    await new Promise((resolve) => setTimeout(resolve, 300));
    const path = uploadMock.imageMode && !uploadMock.path.startsWith("data:") ? SAMPLE_IMAGE : uploadMock.path;
    return new Response(JSON.stringify({ path, url: path }), {
      status: 200,
      headers: { "Content-Type": "application/json" },
    });
  }
  return nativeFetch(input, init);
};

/* ------------------------------------------------------------------ */
/* Playground                                                          */
/* ------------------------------------------------------------------ */

function normalizeType(raw: string | null): PlaygroundWidgetType {
  return raw && isPlaygroundWidgetType(raw) ? raw : "text";
}

function Playground() {
  const [type, setType] = useState<PlaygroundWidgetType>(() =>
    normalizeType(new URLSearchParams(window.location.search).get("type")),
  );
  const [values, setValues] = useState<ControlValues>(() => initialControlValues(type));
  const [validationError, setValidationError] = useState<string | undefined>();
  const [copied, setCopied] = useState(false);

  const schema = useMemo(() => buildSchema(type, values), [type, values]);
  const schemaKey = useMemo(() => JSON.stringify(schema), [schema]);
  const snippet = useMemo(
    () => stringify({ form: { fields: { sample: schema } } }, { lineWidth: 0 }),
    [schema],
  );

  const rhf = useForm<Record<string, unknown>>({ defaultValues: { sample: startingValue(schema) } });
  const currentValue = rhf.watch("sample");

  // Re-initialize only when the schema actually changes: typing in the preview
  // updates RHF values, not the schema, so it must not clobber the input.
  const restore = useRef({ schema, reset: rhf.reset });
  restore.current = { schema, reset: rhf.reset };
  useEffect(() => {
    const { schema: current, reset } = restore.current;
    reset({ sample: startingValue(current) });
    setValidationError(undefined);
  }, [schemaKey]);

  // The upload mock reads these at request time.
  useEffect(() => {
    uploadMock.path = String(values[SPECIAL_PATHS.mockUpload] ?? uploadMock.path);
    uploadMock.imageMode = values.mode === "image";
  }, [values]);

  function changeType(next: PlaygroundWidgetType) {
    setType(next);
    setValues(initialControlValues(next));
    const url = new URL(window.location.href);
    url.searchParams.set("type", next);
    window.history.replaceState(null, "", url);
  }

  function setControl(path: string, value: unknown) {
    setValues((prev) => ({ ...prev, [path]: value }));
  }

  function validate() {
    setValidationError(validateValue(rhf.getValues("sample"), schema.rules, schema.label ?? "Sample") ?? undefined);
  }

  async function copySnippet() {
    try {
      await navigator.clipboard.writeText(snippet);
    } catch {
      const area = document.createElement("textarea");
      area.value = snippet;
      document.body.appendChild(area);
      area.select();
      document.execCommand("copy");
      area.remove();
    }
    setCopied(true);
    window.setTimeout(() => setCopied(false), 1500);
  }

  const forcedError = String(values[SPECIAL_PATHS.error] ?? "");
  const error = validationError || forcedError || undefined;

  return (
    <div className="mx-auto max-w-5xl space-y-4 p-4 sm:p-6">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <div className="space-y-1">
          <h1 className="text-xl font-semibold tracking-tight">Widget playground</h1>
          <p className="text-sm text-muted-foreground">
            Rendered through the real <code>FieldRenderer</code> + <code>WidgetRegistry</code>.
          </p>
        </div>
        <label className="flex items-center gap-2 text-sm">
          <span className="text-muted-foreground">Widget</span>
          <select
            aria-label="Widget type"
            value={type}
            onChange={(e) => changeType(e.target.value as PlaygroundWidgetType)}
            className="h-9 rounded-md border border-input bg-background px-2 text-sm"
          >
            {WIDGET_TYPES.map((widget) => (
              <option key={widget} value={widget}>
                {widget}
              </option>
            ))}
          </select>
        </label>
      </header>

      <div className="grid grid-cols-1 items-start gap-4 sm:grid-cols-[minmax(0,290px)_minmax(0,1fr)]">
        <aside className="space-y-4 rounded-xl border bg-card p-4">
          <div className="flex items-center justify-between">
            <span className="text-sm font-medium">Controls</span>
            <Button variant="ghost" size="sm" onClick={() => setValues(initialControlValues(type))}>
              <RotateCcw className="mr-1 size-3.5" />
              Reset
            </Button>
          </div>
          {controlsFor(type).map((def) => (
            <ControlField key={def.path} def={def} value={values[def.path]} onChange={(v) => setControl(def.path, v)} />
          ))}
        </aside>

        <main className="space-y-4">
          <section className="space-y-3 rounded-xl border bg-card p-4">
            <div className="flex items-center justify-between gap-2">
              <span className="text-sm font-medium">{type} preview</span>
              <code className="text-xs text-muted-foreground">sample</code>
            </div>
            <FieldRenderer
              name="sample"
              schema={schema}
              control={rhf.control}
              error={error}
              uploadUrl="/admin/upload"
              resourceName="demo"
            />
            <div className="flex items-center gap-2">
              <Button size="sm" variant="outline" onClick={validate}>
                Validate
              </Button>
              {error && <span className="text-xs text-destructive">{error}</span>}
            </div>
          </section>

          <section className="space-y-2 rounded-xl border bg-card p-4">
            <span className="text-sm font-medium">Value</span>
            <pre className="overflow-auto rounded-md bg-muted p-2 text-xs">
              {JSON.stringify(currentValue ?? null, null, 2)}
            </pre>
          </section>

          <section className="space-y-2 rounded-xl border bg-card p-4">
            <div className="flex items-center justify-between gap-2">
              <span className="text-sm font-medium">YAML</span>
              <Button size="sm" variant="outline" onClick={copySnippet}>
                {copied ? <Check className="mr-1 size-3.5" /> : <Copy className="mr-1 size-3.5" />}
                {copied ? "Copied" : "Copy"}
              </Button>
            </div>
            <pre className="overflow-auto rounded-md bg-muted p-2 text-xs">{snippet}</pre>
          </section>
        </main>
      </div>
      <Toaster />
    </div>
  );
}

/* ------------------------------------------------------------------ */
/* Generic control renderer                                            */
/* ------------------------------------------------------------------ */

function ControlField({
  def,
  value,
  onChange,
}: {
  def: ControlDef;
  value: unknown;
  onChange: (value: unknown) => void;
}) {
  if (def.kind === "note") {
    return (
      <div className="space-y-1 rounded-md border border-dashed p-2">
        <span className="text-xs font-medium">{def.label}</span>
        <p className="text-[11px] text-muted-foreground">{def.hint}</p>
      </div>
    );
  }

  return (
    <div className="space-y-1.5">
      <Label className="text-xs" htmlFor={`control-${def.path}`}>
        {def.label}
      </Label>
      <ControlInput def={def} value={value} onChange={onChange} />
      {def.hint && <p className="text-[11px] text-muted-foreground">{def.hint}</p>}
    </div>
  );
}

function ControlInput({
  def,
  value,
  onChange,
}: {
  def: ControlDef;
  value: unknown;
  onChange: (value: unknown) => void;
}) {
  const id = `control-${def.path}`;

  switch (def.kind) {
    case "boolean":
      return (
        <div className="flex items-center gap-2">
          <Switch id={id} checked={Boolean(value)} onCheckedChange={onChange} />
          <span className="text-xs text-muted-foreground">{value ? "true" : "false"}</span>
        </div>
      );
    case "number":
      return (
        <Input
          id={id}
          type="number"
          value={String(value ?? "")}
          placeholder={def.placeholder}
          onChange={(e) => onChange(e.target.value)}
        />
      );
    case "select":
      return (
        <select
          id={id}
          value={String(value ?? "")}
          onChange={(e) => onChange(e.target.value)}
          className="h-9 w-full rounded-md border border-input bg-background px-2 text-sm"
        >
          {def.choices?.map((choice) => (
            <option key={choice.value} value={choice.value}>
              {choice.label}
            </option>
          ))}
        </select>
      );
    case "textarea":
    case "options":
    case "fields":
      return (
        <Textarea
          id={id}
          rows={def.kind === "textarea" ? 3 : 4}
          value={String(value ?? "")}
          placeholder={def.placeholder}
          onChange={(e) => onChange(e.target.value)}
        />
      );
    case "rules":
      return (
        <div className="space-y-1.5">
          <Input
            id={id}
            value={String(value ?? "")}
            placeholder="required|max:64"
            onChange={(e) => onChange(e.target.value)}
          />
          <div className="flex flex-wrap gap-1">
            {def.presets?.map((preset) => (
              <button
                key={preset || "none"}
                type="button"
                onClick={() => onChange(preset)}
                className="rounded border px-1.5 py-0.5 text-[11px] hover:bg-muted"
              >
                {preset || "none"}
              </button>
            ))}
          </div>
        </div>
      );
    default:
      return (
        <Input
          id={id}
          value={String(value ?? "")}
          placeholder={def.placeholder}
          onChange={(e) => onChange(e.target.value)}
        />
      );
  }
}

createRoot(document.getElementById("root")!).render(<Playground />);
