/**
 * Interactive widget preview used by the documentation site (iframe).
 * Renders the simple widgets standalone (no Inertia / RHF form context).
 */
import { useState, type ReactNode } from "react";
import { createRoot } from "react-dom/client";
import { useForm, Controller, type Control } from "react-hook-form";
import "../src/styles/globals.css";
import { registerBuiltinWidgets } from "../src/widgets/register-builtins";
import { RepeaterWidget } from "../src/widgets/repeater-widget";
import { NestedFormWidget } from "../src/widgets/nested-form-widget";

import {
  TextWidget,
  EmailWidget,
  PasswordWidget,
  TextareaWidget,
  NumberWidget,
  SwitchWidget,
  CheckboxWidget,
  SelectWidget,
  RadioWidget,
  HiddenWidget,
} from "../src/widgets/basic-widgets";
import { RelationWidget } from "../src/widgets/relation-widget";
import { widgetRegistry, type WidgetProps } from "../src/widgets/widget-registry";
import { DateWidget, DateTimeWidget, TimeWidget, DateRangeWidget } from "../src/widgets/date-widgets";
import {
  AutocompleteWidget,
  ProgressWidget,
  SliderWidget,
  OtpWidget,
  SegmentedWidget,
} from "../src/widgets/shadcn-widgets";
import {
  SectionWidget,
  CheckboxListWidget,
  BalloonSelectorWidget,
  HintWidget,
  HtmlWidget,
  ButtonWidget,
  PartialWidget,
  AttachWidget,
} from "../src/widgets/october-widgets";
import {
  RichTextWidget,
  MarkdownWidget,
  CodeEditorWidget,
  ColorPickerWidget,
  TagListWidget,
} from "../src/widgets/extra-widgets";
import type { SelectOption } from "@quaestor/spec";

// Nested widgets (repeater/nestedform) render their children through the registry.
registerBuiltinWidgets();

/** Example custom widget: registered by name, referenced from YAML as `widget: rating`. */
function RatingWidget({ value, onChange }: WidgetProps<number>) {
  const current = Number(value) || 0;
  return (
    <div className="flex gap-1" role="radiogroup" aria-label="Rating">
      {[1, 2, 3, 4, 5].map((n) => (
        <button
          key={n}
          type="button"
          role="radio"
          aria-checked={n === current}
          aria-label={`${n} star${n > 1 ? "s" : ""}`}
          className={n <= current ? "text-amber-500" : "text-muted-foreground"}
          onClick={() => onChange(n)}
        >
          ★
        </button>
      ))}
    </div>
  );
}

widgetRegistry.registerCustomWidget("rating", RatingWidget);

const options: SelectOption[] = [
  { value: "open", label: "Open" },
  { value: "done", label: "Done" },
];

const languageOptions: SelectOption[] = [
  { value: "ts", label: "TypeScript" },
  { value: "go", label: "Go" },
  { value: "rust", label: "Rust" },
  { value: "php", label: "PHP" },
  { value: "python", label: "Python" },
  { value: "sql", label: "SQL" },
];

const segmentOptions: SelectOption[] = [
  { value: "day", label: "Day" },
  { value: "week", label: "Week" },
  { value: "month", label: "Month" },
];

function Card({ title, value, children }: { title: string; value: unknown; children: ReactNode }) {
  return (
    <div className="rounded-xl border bg-card p-4 shadow-sm">
      <div className="mb-3 flex items-center justify-between gap-2">
        <span className="text-sm font-medium">{title}</span>
        <code className="truncate text-xs text-muted-foreground">{JSON.stringify(value)}</code>
      </div>
      {children}
    </div>
  );
}

function Gallery() {
  const [text, setText] = useState("Hello Quaestor");
  const [email, setEmail] = useState("admin@example.com");
  const [password, setPassword] = useState("secret");
  const [bio, setBio] = useState("Schema-driven admin panel.");
  const [count, setCount] = useState(3);
  const [enabled, setEnabled] = useState(true);
  const [accept, setAccept] = useState(false);
  const [status, setStatus] = useState("open");
  const [priority, setPriority] = useState("normal");
  const [roles, setRoles] = useState<string[]>(["admin"]);
  const [balloons, setBalloons] = useState<string[]>(["low"]);
  const [tags, setTags] = useState<string[]>(["go", "react"]);
  const [date, setDate] = useState("2026-12-08");
  const [datetime, setDatetime] = useState("2026-12-08 12:30");
  const [time, setTime] = useState("12:30");
  const [dateRange, setDateRange] = useState("2026-12-01|2026-12-15");
  const [autocomplete, setAutocomplete] = useState("ts");
  const [slider, setSlider] = useState(40);
  const [progress, setProgress] = useState(65);
  const [otp, setOtp] = useState("");
  const [segment, setSegment] = useState("week");
  const [color, setColor] = useState("#4f46e5");
  const [notes, setNotes] = useState("## Notes\n- markdown source");
  const [code, setCode] = useState("resource: todos");
  const [rich, setRich] = useState("Rich text");
  const [checked, setChecked] = useState<string[]>(["one"]);
  const [owner, setOwner] = useState("1");
  const [rating, setRating] = useState(3);
  const [attachedFile, setAttachedFile] = useState("");
  const [token] = useState("hidden-value");
  const rhf = useForm({
    defaultValues: {
      items: [{ name: "First item", qty: 1 }],
      address: { city: "Rome", zip: "00100" },
    },
  });
  const items = rhf.watch("items");
  const address = rhf.watch("address");

  return (
    <div className="mx-auto max-w-5xl space-y-6 p-6">
      <header className="space-y-1">
        <h1 className="text-2xl font-semibold tracking-tight">Widget preview</h1>
        <p className="text-sm text-muted-foreground">
          Live rendering of the built-in widgets. Every control is interactive.
        </p>
      </header>

      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <Card title="text" value={text}>
          <TextWidget
            name="text"
            value={text}
            onChange={setText}
            schema={{ type: "text", placeholder: "Type something" }}
          />
        </Card>
        <Card title="email" value={email}>
          <EmailWidget name="email" value={email} onChange={setEmail} schema={{ type: "email" }} />
        </Card>
        <Card title="password" value={password}>
          <PasswordWidget name="password" value={password} onChange={setPassword} schema={{ type: "password" }} />
        </Card>
        <Card title="textarea" value={bio}>
          <TextareaWidget name="bio" value={bio} onChange={setBio} schema={{ type: "textarea" }} />
        </Card>
        <Card title="number" value={count}>
          <NumberWidget
            name="count"
            value={count}
            onChange={(v) => setCount(Number(v))}
            schema={{ type: "number", min: 0, max: 10, step: 1 }}
          />
        </Card>
        <Card title="switch" value={enabled}>
          <SwitchWidget name="enabled" value={enabled} onChange={setEnabled} schema={{ type: "switch" }} />
        </Card>
        <Card title="checkbox" value={accept}>
          <CheckboxWidget name="accept" value={accept} onChange={setAccept} schema={{ type: "checkbox" }} />
        </Card>
        <Card title="select" value={status}>
          <SelectWidget
            name="status"
            value={status}
            onChange={(v) => setStatus(String(v))}
            schema={{ type: "select" }}
            options={options}
          />
        </Card>
        <Card title="radio" value={priority}>
          <RadioWidget
            name="priority"
            value={priority}
            onChange={(v) => setPriority(String(v))}
            schema={{ type: "radio" }}
            options={options}
          />
        </Card>
        <Card title="checkboxlist" value={roles}>
          <CheckboxListWidget
            name="roles"
            value={roles}
            onChange={setRoles}
            schema={{ type: "checkboxlist" }}
            options={options}
          />
        </Card>
        <Card title="balloon-selector" value={balloons}>
          <BalloonSelectorWidget
            name="balloons"
            value={balloons}
            onChange={setBalloons}
            schema={{ type: "balloon-selector" }}
            options={options}
          />
        </Card>
        <Card title="taglist" value={tags}>
          <TagListWidget
            name="tags"
            value={tags}
            onChange={setTags}
            schema={{ type: "taglist", placeholder: "Add a tag" }}
          />
        </Card>
        <Card title="date" value={date}>
          <DateWidget name="date" value={date} onChange={setDate} schema={{ type: "date" }} />
        </Card>
        <Card title="datetime" value={datetime}>
          <DateTimeWidget name="datetime" value={datetime} onChange={setDatetime} schema={{ type: "datetime" }} />
        </Card>
        <Card title="time" value={time}>
          <TimeWidget name="time" value={time} onChange={setTime} schema={{ type: "time" }} />
        </Card>
        <Card title="daterange" value={dateRange}>
          <DateRangeWidget
            name="dateRange"
            value={dateRange}
            onChange={(v) => setDateRange(String(v ?? ""))}
            schema={{ type: "daterange" }}
          />
        </Card>
        <Card title="autocomplete" value={autocomplete}>
          <AutocompleteWidget
            name="autocomplete"
            value={autocomplete}
            onChange={(v) => setAutocomplete(String(v))}
            schema={{ type: "autocomplete", placeholder: "Pick a language" }}
            options={languageOptions}
          />
        </Card>
        <Card title="slider" value={slider}>
          <SliderWidget
            name="slider"
            value={slider}
            onChange={(v) => setSlider(Number(v))}
            schema={{ type: "slider", min: 0, max: 100, step: 5 }}
          />
        </Card>
        <Card title="progress" value={progress}>
          <ProgressWidget
            name="progress"
            value={progress}
            onChange={(v) => setProgress(Number(v))}
            schema={{ type: "progress", label: "Completion" }}
          />
        </Card>
        <Card title="otp" value={otp}>
          <OtpWidget name="otp" value={otp} onChange={setOtp} schema={{ type: "otp", props: { length: 6 } }} />
        </Card>
        <Card title="segmented" value={segment}>
          <SegmentedWidget
            name="segment"
            value={segment}
            onChange={(v) => setSegment(String(v))}
            schema={{ type: "segmented" }}
            options={segmentOptions}
          />
        </Card>
        <Card title="colorpicker" value={color}>
          <ColorPickerWidget name="color" value={color} onChange={setColor} schema={{ type: "colorpicker" }} />
        </Card>
        <Card title="richtext" value={rich}>
          <RichTextWidget name="rich" value={rich} onChange={setRich} schema={{ type: "richtext" }} />
        </Card>
        <Card title="markdown" value={notes}>
          <MarkdownWidget name="notes" value={notes} onChange={setNotes} schema={{ type: "markdown" }} />
        </Card>
        <Card title="codeeditor" value={code}>
          <CodeEditorWidget
            name="code"
            value={code}
            onChange={setCode}
            schema={{ type: "codeeditor", language: "yaml" }}
          />
        </Card>
        <Card title="checkboxlist (disabled)" value={checked}>
          <CheckboxListWidget
            name="checked"
            value={checked}
            onChange={setChecked}
            disabled
            schema={{ type: "checkboxlist" }}
            options={options}
          />
        </Card>
        <Card title="text (readonly + error)" value={text}>
          <TextWidget
            name="ro"
            value="read only"
            onChange={() => {}}
            readonly
            error="This field has an error"
            schema={{ type: "text" }}
          />
        </Card>
        <Card title="button" value="click me">
          <ButtonWidget
            name="btn"
            value={undefined}
            onChange={() => {}}
            schema={{ type: "button", label: "Click me" }}
          />
        </Card>
        <Card title="repeater" value={items}>
          <Controller
            control={rhf.control as unknown as Control}
            name="items"
            render={({ field }) => (
              <RepeaterWidget
                name="items"
                control={rhf.control as unknown as Control}
                value={field.value}
                onChange={field.onChange}
                schema={{
                  type: "repeater",
                  prompt: "Add item",
                  form: {
                    name: { type: "text", label: "Name" },
                    qty: { type: "number", label: "Qty" },
                  },
                }}
              />
            )}
          />
        </Card>
        <Card title="relation" value={owner}>
          <RelationWidget
            name="owner"
            value={owner}
            onChange={(v) => setOwner(String(v ?? ""))}
            schema={{ type: "relation", labelField: "name" }}
            options={[
              { value: 1, label: "Alice" },
              { value: 2, label: "Bob" },
            ]}
          />
        </Card>
        <Card title="custom -> rating" value={rating}>
          <RatingWidget
            name="rating"
            value={rating}
            onChange={setRating}
            schema={{ type: "custom", widget: "rating" }}
          />
        </Card>
        <Card title="attach" value={attachedFile}>
          <AttachWidget
            name="attachment"
            value={attachedFile}
            onChange={(v) => setAttachedFile(String(v ?? ""))}
            schema={{ type: "attach", accept: ".pdf,.png" }}
          />
        </Card>
        <Card title="partial" value="$/acme/_docs.htm">
          <PartialWidget
            name="docs"
            value=""
            onChange={() => {}}
            schema={{ type: "partial", path: "$/acme/_docs.htm" }}
          />
        </Card>
        <Card title="markup" value="html alias, shown as text">
          <HtmlWidget
            name="legal"
            value={undefined}
            onChange={() => {}}
            schema={{ type: "markup", html: "<em>Markup block</em>" }}
          />
        </Card>
        <Card title="hidden (no UI, value only)" value={token}>
          <HiddenWidget name="token" value={token} onChange={() => {}} schema={{ type: "hidden" }} />
        </Card>
        <Card title="nestedform" value={address}>
          <Controller
            control={rhf.control as unknown as Control}
            name="address"
            render={({ field }) => (
              <NestedFormWidget
                name="address"
                control={rhf.control as unknown as Control}
                value={field.value}
                onChange={field.onChange}
                schema={{
                  type: "nestedform",
                  form: { city: { type: "text", label: "City" }, zip: { type: "text", label: "ZIP" } },
                }}
              />
            )}
          />
        </Card>
      </div>

      <div className="space-y-4">
        <SectionWidget
          name="section"
          value={undefined}
          onChange={() => {}}
          schema={{ type: "section", label: "Section heading", comment: "A non-data field" }}
        />
        <HintWidget
          name="hint"
          value={undefined}
          onChange={() => {}}
          schema={{ type: "hint", hint: "A hint widget renders read-only help text." }}
        />
        <HtmlWidget
          name="html"
          value={undefined}
          onChange={() => {}}
          schema={{
            type: "html",
            html: "<strong>HTML as text</strong>: the html widget escapes its value for safety, it is never rendered.",
          }}
        />
      </div>
    </div>
  );
}

createRoot(document.getElementById("root")!).render(<Gallery />);
