/**
 * R9: every FieldRenderer used to `useWatch` the whole form, so one keystroke
 * in any field re-rendered every other field (O(fields) re-renders per input).
 * Subscriptions are scoped to the paths a field's dependsOn/trigger reads;
 * these tests pin both the render count and the preserved behaviour.
 */
import { afterAll, beforeEach, describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useForm } from "react-hook-form";
import { FieldRenderer } from "./field-renderer";
import { widgetRegistry, type WidgetProps } from "@/widgets/widget-registry";
import type { FieldSchema } from "@quaestor/spec";

/** Renders per field name, so one widget type can count several fields. */
const renderCounts: Record<string, number> = {};

function CountingWidget({ name, value, onChange }: WidgetProps) {
  renderCounts[name] = (renderCounts[name] ?? 0) + 1;
  return <input aria-label={name} value={String(value ?? "")} onChange={(e) => onChange(e.target.value)} />;
}

widgetRegistry.register("render-counter", CountingWidget);

function Harness({ fields, defaults }: { fields: Record<string, FieldSchema>; defaults?: Record<string, unknown> }) {
  const rhf = useForm({
    defaultValues: defaults ?? Object.fromEntries(Object.keys(fields).map((name) => [name, ""])),
  });
  return (
    <form>
      {Object.entries(fields).map(([name, schema]) => (
        <FieldRenderer key={name} name={name} schema={schema} control={rhf.control} />
      ))}
    </form>
  );
}

beforeEach(() => {
  for (const key of Object.keys(renderCounts)) delete renderCounts[key];
});

afterAll(() => {
  widgetRegistry.unregister("render-counter");
});

describe("FieldRenderer subscriptions", () => {
  it("does not re-render a field when an unrelated field changes", async () => {
    const user = userEvent.setup();
    render(
      <Harness
        fields={{
          a: { label: "A", type: "render-counter" },
          b: { label: "B", type: "render-counter" },
        }}
      />,
    );

    const bBefore = renderCounts.b;
    await user.type(screen.getByLabelText("a"), "abc");

    // the edited field itself keeps rendering...
    expect(renderCounts.a).toBeGreaterThan(1);
    // ...but its neighbour is not subscribed to it.
    expect(renderCounts.b).toBe(bBefore);
  });

  it("still reveals a dependsOn field when its dependency changes", async () => {
    const user = userEvent.setup();
    render(
      <Harness
        fields={{
          serial: { label: "Serial", type: "render-counter" },
          advanced: { label: "Advanced", type: "render-counter", dependsOn: "serial" },
        }}
      />,
    );

    expect(screen.queryByLabelText("advanced")).not.toBeInTheDocument();
    await user.type(screen.getByLabelText("serial"), "x");
    expect(screen.getByLabelText("advanced")).toBeInTheDocument();
    await user.clear(screen.getByLabelText("serial"));
    expect(screen.queryByLabelText("advanced")).not.toBeInTheDocument();
  });

  it("still toggles a trigger field when its driver changes", async () => {
    const user = userEvent.setup();
    render(
      <Harness
        fields={{
          flag: { label: "Flag", type: "render-counter" },
          detail: {
            label: "Detail",
            type: "render-counter",
            trigger: { field: "flag", condition: "value[yes]" },
          },
        }}
      />,
    );

    expect(screen.queryByLabelText("detail")).not.toBeInTheDocument();
    await user.type(screen.getByLabelText("flag"), "yes");
    expect(screen.getByLabelText("detail")).toBeInTheDocument();
  });

  it("subscribes to the global fallback of a nested field, not only its row sibling", async () => {
    const user = userEvent.setup();
    render(
      <Harness
        defaults={{ items: [{ qty: 1 }], name: "" }}
        fields={{
          "items.0.qty": { label: "Qty", type: "render-counter", dependsOn: "name" },
          name: { label: "Outer name", type: "render-counter" },
        }}
      />,
    );

    expect(screen.queryByLabelText("items.0.qty")).not.toBeInTheDocument();
    await user.type(screen.getByLabelText("name"), "y");
    expect(screen.getByLabelText("items.0.qty")).toBeInTheDocument();
  });
});
