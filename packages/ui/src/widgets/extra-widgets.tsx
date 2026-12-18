/** Additional October-CMS-style widgets (richtext, markdown, codeeditor, colorpicker, taglist). */
import { useEffect, useRef, useState, type ComponentType } from "react";
import { Input } from "@/components/ui/input";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { useT } from "@/lib/i18n";
import { Bold, Italic, Strikethrough, List, ListOrdered, Quote, Code, Undo2, Redo2 } from "lucide-react";
import { useEditor, EditorContent, type Editor } from "@tiptap/react";
import StarterKit from "@tiptap/starter-kit";
import CodeMirror from "@uiw/react-codemirror";
import { json } from "@codemirror/lang-json";
import { html } from "@codemirror/lang-html";
import { sql } from "@codemirror/lang-sql";
import { yaml } from "@codemirror/lang-yaml";
import { markdown } from "@codemirror/lang-markdown";
import type { Extension } from "@codemirror/state";
import type { WidgetProps } from "./widget-registry";

interface ToolbarItem {
  /** Name accepted in `props.toolbar`. */
  name: string;
  /** Translation key for the button label. */
  labelKey: string;
  Icon: ComponentType<{ className?: string }>;
  isActive?: (editor: Editor) => boolean;
  run: (editor: Editor) => void;
}

/** Default richtext toolbar, in render order. */
const RICHTEXT_TOOLBAR: ToolbarItem[] = [
  {
    name: "bold",
    labelKey: "editor.bold",
    Icon: Bold,
    isActive: (e) => e.isActive("bold"),
    run: (e) => e.chain().focus().toggleBold().run(),
  },
  {
    name: "italic",
    labelKey: "editor.italic",
    Icon: Italic,
    isActive: (e) => e.isActive("italic"),
    run: (e) => e.chain().focus().toggleItalic().run(),
  },
  {
    name: "strike",
    labelKey: "editor.strike",
    Icon: Strikethrough,
    isActive: (e) => e.isActive("strike"),
    run: (e) => e.chain().focus().toggleStrike().run(),
  },
  {
    name: "bulletList",
    labelKey: "editor.bulletList",
    Icon: List,
    isActive: (e) => e.isActive("bulletList"),
    run: (e) => e.chain().focus().toggleBulletList().run(),
  },
  {
    name: "orderedList",
    labelKey: "editor.orderedList",
    Icon: ListOrdered,
    isActive: (e) => e.isActive("orderedList"),
    run: (e) => e.chain().focus().toggleOrderedList().run(),
  },
  {
    name: "blockquote",
    labelKey: "editor.blockquote",
    Icon: Quote,
    isActive: (e) => e.isActive("blockquote"),
    run: (e) => e.chain().focus().toggleBlockquote().run(),
  },
  {
    name: "codeBlock",
    labelKey: "editor.codeBlock",
    Icon: Code,
    isActive: (e) => e.isActive("codeBlock"),
    run: (e) => e.chain().focus().toggleCodeBlock().run(),
  },
  { name: "undo", labelKey: "editor.undo", Icon: Undo2, run: (e) => e.chain().focus().undo().run() },
  { name: "redo", labelKey: "editor.redo", Icon: Redo2, run: (e) => e.chain().focus().redo().run() },
];

/**
 * Toolbar buttons requested through `props.toolbar` (array of names).
 * Absent or non-array props keep the full default toolbar; unknown names are
 * ignored and duplicates keep their first position.
 */
function toolbarItems(schema: WidgetProps["schema"]): ToolbarItem[] {
  const requested = schema.props?.toolbar;
  if (!Array.isArray(requested)) return RICHTEXT_TOOLBAR;
  const byName = new Map(RICHTEXT_TOOLBAR.map((item) => [item.name, item]));
  const seen = new Set<string>();
  const items: ToolbarItem[] = [];
  for (const name of requested) {
    if (typeof name !== "string" || seen.has(name)) continue;
    const item = byName.get(name);
    if (!item) continue;
    seen.add(name);
    items.push(item);
  }
  return items;
}

/** Rich text editor (TipTap + StarterKit) storing HTML. */
export function RichTextWidget({ value, onChange, onBlur, disabled, readonly, name, schema }: WidgetProps<string>) {
  const t = useT();
  const onChangeRef = useRef(onChange);
  onChangeRef.current = onChange;
  const onBlurRef = useRef(onBlur);
  onBlurRef.current = onBlur;
  const lastEmitted = useRef(value ?? "");

  const editor = useEditor({
    extensions: [StarterKit],
    content: value ?? "",
    editable: !disabled && !readonly,
    onUpdate: ({ editor: e }) => {
      const html = e.getHTML();
      lastEmitted.current = html;
      onChangeRef.current(html);
    },
    onBlur: () => onBlurRef.current?.(),
    editorProps: {
      attributes: { id: name, "data-richtext": "true" },
    },
  });

  // Accept external resets (form reset, server errors) without clobbering typing.
  // Compare against the last emitted HTML, not live editor state, so a parent
  // that normalizes values does not reset the cursor mid-typing.
  useEffect(() => {
    if (!editor) return;
    const next = value ?? "";
    const empty = (v: string) => v === "" || v === "<p></p>";
    if (next !== lastEmitted.current && !(empty(next) && empty(lastEmitted.current))) {
      editor.commands.setContent(next, { emitUpdate: false });
      lastEmitted.current = next;
    }
  }, [editor, value]);

  useEffect(() => {
    editor?.setEditable(!disabled && !readonly);
  }, [editor, disabled, readonly]);

  if (!editor) return null;
  const toolbar = toolbarItems(schema);
  return (
    <div className="space-y-1" data-name={name}>
      {toolbar.length > 0 && (
        <div className="flex flex-wrap gap-0.5 rounded-md border p-1" role="toolbar">
          {toolbar.map((item) => {
            const Icon = item.Icon;
            return (
              <ToolButton
                key={item.name}
                editor={editor}
                label={t(item.labelKey)}
                active={item.isActive?.(editor)}
                run={item.run}
              >
                <Icon className="size-4" />
              </ToolButton>
            );
          })}
        </div>
      )}
      <EditorContent
        editor={editor}
        className="min-h-28 rounded-md border p-3 text-sm [&_.ProseMirror]:min-h-28 [&_.ProseMirror]:outline-none"
      />
    </div>
  );
}

function ToolButton({
  editor,
  label,
  active,
  run,
  children,
}: {
  editor: Editor;
  label: string;
  active?: boolean;
  run: (editor: Editor) => void;
  children: React.ReactNode;
}) {
  // Keep the editor selection while clicking toolbar controls.
  return (
    <Button
      type="button"
      size="sm"
      variant={active ? "secondary" : "ghost"}
      className="h-7 px-2"
      aria-label={label}
      aria-pressed={active}
      title={label}
      disabled={!editor.isEditable}
      onMouseDown={(e) => e.preventDefault()}
      onClick={() => run(editor)}
    >
      {children}
    </Button>
  );
}

/** Markdown source editor (CodeMirror with markdown highlighting). */
export function MarkdownWidget(props: WidgetProps<string>) {
  return <CodeEditorBase {...props} language="markdown" />;
}

/** Code editor (CodeMirror 6) with language highlighting. */
export function CodeEditorWidget(props: WidgetProps<string>) {
  return <CodeEditorBase {...props} language={props.schema.language} />;
}

function CodeEditorBase({
  value,
  onChange,
  onBlur,
  schema,
  disabled,
  readonly,
  name,
  language,
}: WidgetProps<string> & { language?: string }) {
  return (
    <div className="overflow-hidden rounded-md border text-xs" data-name={name} data-codeeditor="true" onBlur={onBlur}>
      <CodeMirror
        value={value ?? ""}
        height="220px"
        editable={!disabled && !readonly}
        placeholder={schema.placeholder}
        extensions={languageExtensions(language)}
        basicSetup={{ lineNumbers: true, foldGutter: true, highlightActiveLine: true }}
        onChange={(v) => onChange(v)}
      />
    </div>
  );
}

function languageExtensions(language?: string): Extension[] {
  switch ((language ?? "").toLowerCase()) {
    case "json":
      return [json()];
    case "html":
      return [html()];
    case "sql":
      return [sql()];
    case "yaml":
    case "yml":
      return [yaml()];
    case "markdown":
    case "md":
      return [markdown()];
    default:
      return [];
  }
}

/** Color picker. */
export function ColorPickerWidget({ value, onChange, onBlur, disabled, readonly, name }: WidgetProps<string>) {
  return (
    <Input
      id={name}
      name={name}
      type="color"
      value={value || "#000000"}
      disabled={disabled}
      readOnly={readonly}
      onChange={(e) => onChange(e.target.value)}
      onBlur={onBlur}
      className="h-9 w-16 p-1"
    />
  );
}

/** Tag list: array of strings. */
export function TagListWidget({ value, onChange, disabled, readonly, name, schema }: WidgetProps<string[]>) {
  const tags = Array.isArray(value) ? value : value ? [String(value)] : [];
  const [draft, setDraft] = useState("");
  const t = useT();
  function add() {
    const tag = draft.trim();
    if (!tag || tags.includes(tag)) return;
    onChange([...tags, tag]);
    setDraft("");
  }
  return (
    <div className="space-y-2" data-name={name}>
      <div className="flex flex-wrap gap-1">
        {tags.map((tag) => (
          <Badge key={tag} variant="secondary" className="gap-1">
            {tag}
            {!disabled && !readonly && (
              <button
                type="button"
                onClick={() => onChange(tags.filter((x) => x !== tag))}
                aria-label={t("common.remove")}
              >
                ×
              </button>
            )}
          </Badge>
        ))}
      </div>
      {!disabled && !readonly && (
        <div className="flex gap-1">
          <Input
            value={draft}
            placeholder={schema.placeholder ?? t("common.tagPlaceholder")}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter") {
                e.preventDefault();
                add();
              }
            }}
            className="h-8"
          />
          <Button type="button" size="sm" variant="outline" onClick={add}>
            +
          </Button>
        </div>
      )}
    </div>
  );
}
