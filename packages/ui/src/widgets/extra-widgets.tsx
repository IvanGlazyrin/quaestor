/** Additional October-CMS-style widgets (richtext, markdown, codeeditor, colorpicker, taglist). */
import { useState } from "react";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import type { WidgetProps } from "./widget-registry";

/** Rich text (shadcn Textarea base; plug a real editor like TipTap for full). */
export function RichTextWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>) {
  return (
    <Textarea id={name} name={name} value={value ?? ""} placeholder={schema.placeholder} disabled={disabled}
      readOnly={readonly} onChange={(e) => onChange(e.target.value)} onBlur={onBlur} className="min-h-28" data-richtext />
  );
}

/** Markdown source editor. */
export function MarkdownWidget(props: WidgetProps<string>) {
  return <RichTextWidget {...props} />;
}

/** Code editor (monospace textarea; plug CodeMirror/Monaco for full). */
export function CodeEditorWidget({ value, onChange, onBlur, schema, disabled, readonly, name }: WidgetProps<string>) {
  return (
    <Textarea id={name} name={name} value={value ?? ""} placeholder={schema.placeholder} disabled={disabled}
      readOnly={readonly} onChange={(e) => onChange(e.target.value)} onBlur={onBlur}
      className="min-h-28 font-mono text-xs" spellCheck={false} data-codeeditor />
  );
}

/** Color picker. */
export function ColorPickerWidget({ value, onChange, onBlur, disabled, readonly, name }: WidgetProps<string>) {
  return <Input id={name} name={name} type="color" value={value || "#000000"} disabled={disabled}
    readOnly={readonly} onChange={(e) => onChange(e.target.value)} onBlur={onBlur} className="h-9 w-16 p-1" />;
}

/** Tag list: array of strings. */
export function TagListWidget({ value, onChange, disabled, readonly, name, schema }: WidgetProps<string[]>) {
  const tags = Array.isArray(value) ? value : value ? [String(value)] : [];
  const [draft, setDraft] = useState("");
  function add() {
    const t = draft.trim();
    if (!t || tags.includes(t)) return;
    onChange([...tags, t]);
    setDraft("");
  }
  return (
    <div className="space-y-2" data-name={name}>
      <div className="flex flex-wrap gap-1">
        {tags.map((t) => (
          <Badge key={t} variant="secondary" className="gap-1">
            {t}
            {!disabled && !readonly && <button type="button" onClick={() => onChange(tags.filter((x) => x !== t))} aria-label="Удалить">×</button>}
          </Badge>
        ))}
      </div>
      {!disabled && !readonly && (
        <div className="flex gap-1">
          <Input value={draft} placeholder={schema.placeholder ?? "Тег…"} onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => { if (e.key === "Enter") { e.preventDefault(); add(); } }} className="h-8" />
          <Button type="button" size="sm" variant="outline" onClick={add}>+</Button>
        </div>
      )}
    </div>
  );
}
