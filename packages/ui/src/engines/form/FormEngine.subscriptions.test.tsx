/**
 * N1 (W15.1-B): `useSchemaForm` used to `useWatch` the whole form to decide
 * which fields are rendered, so every keystroke re-rendered FormEngine - and
 * with it every FieldRenderer, because `fieldProps` is a fresh object per
 * render. The subscription is now limited to the paths that some field's
 * dependsOn/trigger actually reads (`fieldDependencyPaths`).
 *
 * The tests count widget renders in the real FormEngine: an unrelated field
 * must not re-render while typing, a dependent one still must.
 */
import { afterAll, beforeEach, describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { FormEngine } from "./FormEngine";
import { widgetRegistry, type WidgetProps } from "@/widgets/widget-registry";
import type { FormFields, ResourceSchema } from "@quaestor/spec";

/** Renders per field name, so one widget type can count several fields. */
const renderCounts: Record<string, number> = {};

function CountingWidget({ name, value, onChange }: WidgetProps) {
  renderCounts[name] = (renderCounts[name] ?? 0) + 1;
  return <input aria-label={name} value={String(value ?? "")} onChange={(e) => onChange(e.target.value)} />;
}

widgetRegistry.register("engine-render-counter", CountingWidget);

function resourceWith(fields: FormFields): ResourceSchema {
  return { resource: "todos", table: "todos", label: "Todos", form: { fields } };
}

function renderForm(fields: FormFields) {
  return render(
    <FormEngine resource={resourceWith(fields)} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={() => {}} />,
  );
}

beforeEach(() => {
  for (const key of Object.keys(renderCounts)) delete renderCounts[key];
});

afterAll(() => {
  widgetRegistry.unregister("engine-render-counter");
});

describe("FormEngine value subscriptions", () => {
  it("does not re-render a field without dependencies while typing in another", async () => {
    const user = userEvent.setup();
    renderForm({
      a: { label: "A", type: "engine-render-counter" },
      b: { label: "B", type: "engine-render-counter" },
    });

    const inputA = screen.getByLabelText("a");
    await user.type(inputA, "a");
    // The first keystroke may flip isDirty (a one-time form-state change);
    // every keystroke after it must not reach the unrelated field at all.
    const bAfterFirstKey = renderCounts.b;
    await user.type(inputA, "bc");

    expect(renderCounts.a).toBeGreaterThan(3);
    expect(renderCounts.b).toBe(bAfterFirstKey);
  });

  it("still re-renders and reveals a dependsOn field when its dependency changes", async () => {
    const user = userEvent.setup();
    renderForm({
      serial: { label: "Serial", type: "engine-render-counter" },
      advanced: { label: "Advanced", type: "engine-render-counter", dependsOn: "serial" },
    });

    expect(screen.queryByLabelText("advanced")).not.toBeInTheDocument();
    await user.type(screen.getByLabelText("serial"), "x");
    expect(screen.getByLabelText("advanced")).toBeInTheDocument();
  });
});
