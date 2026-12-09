/**
 * Interactive validation preview used by the docs (iframe).
 * Uses the same `validateValue` as the admin form engine.
 */
import { useState, type FormEvent } from "react";
import { createRoot } from "react-dom/client";
import "../src/styles/globals.css";
import { Input } from "../src/components/ui/input";
import { Button } from "../src/components/ui/button";
import { Field, FieldLabel, FieldError } from "../src/components/ui/field";
import { validateValue } from "../src/lib/rules";

interface DemoField {
  name: string;
  label: string;
  rules: string;
  placeholder?: string;
  inputType?: string;
}

const fields: DemoField[] = [
  { name: "email", label: "Email", rules: "required|email|max:255", placeholder: "admin@example.com" },
  { name: "age", label: "Age", rules: "nullable|integer|between:0,150", placeholder: "42", inputType: "number" },
  { name: "code", label: "Code", rules: "required|in:alpha,beta", placeholder: "alpha or beta" },
  { name: "handle", label: "Handle", rules: "required|regex:/^[a-z0-9_]+$/", placeholder: "lower_snake" },
  { name: "website", label: "Website", rules: "nullable|url", placeholder: "https://example.com" },
  { name: "title", label: "Title", rules: "required|min:3|max:20", placeholder: "3-20 characters" },
];

function ValidationDemo() {
  const [values, setValues] = useState<Record<string, string>>({});
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [submitted, setSubmitted] = useState(false);

  function setValue(name: string, value: string) {
    setValues((v) => ({ ...v, [name]: value }));
    if (errors[name]) setErrors((e) => ({ ...e, [name]: "" }));
  }

  function submit(e: FormEvent) {
    e.preventDefault();
    const next: Record<string, string> = {};
    for (const f of fields) {
      const msg = validateValue(values[f.name] ?? "", f.rules, f.label);
      if (msg) next[f.name] = msg;
    }
    setErrors(next);
    setSubmitted(true);
  }

  const errorCount = Object.values(errors).filter(Boolean).length;
  const valid = submitted && errorCount === 0;

  return (
    <form onSubmit={submit} noValidate className="mx-auto max-w-2xl space-y-4 p-6">
      <header className="space-y-1">
        <h1 className="text-xl font-semibold tracking-tight">Validation preview</h1>
        <p className="text-sm text-muted-foreground">
          Same <code>validateValue</code> the admin uses. Submit empty, then fix the fields one by one.
        </p>
      </header>

      {fields.map((f) => (
        <Field key={f.name} data-invalid={Boolean(errors[f.name])}>
          <FieldLabel htmlFor={f.name} className="flex flex-wrap items-baseline gap-2">
            {f.label}
            <code className="rounded bg-muted px-1.5 py-0.5 text-[11px] text-muted-foreground">{f.rules}</code>
          </FieldLabel>
          <Input
            id={f.name}
            type={f.inputType ?? "text"}
            value={values[f.name] ?? ""}
            placeholder={f.placeholder}
            aria-invalid={Boolean(errors[f.name])}
            onChange={(e) => setValue(f.name, e.target.value)}
          />
          {errors[f.name] && <FieldError>{errors[f.name]}</FieldError>}
        </Field>
      ))}

      <div className="flex items-center gap-3 pt-1">
        <Button type="submit">Validate</Button>
        {valid && <span className="text-sm text-green-600">Valid ✓</span>}
        {submitted && errorCount > 0 && (
          <span className="text-sm text-destructive">{errorCount} error(s)</span>
        )}
      </div>
    </form>
  );
}

createRoot(document.getElementById("root")!).render(<ValidationDemo />);
