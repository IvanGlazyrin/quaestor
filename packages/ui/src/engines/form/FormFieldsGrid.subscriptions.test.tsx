/**
 * N3 (W15.1-B): a CollapsibleSection used to watch the whole form (only to
 * evaluate its own dependsOn/trigger), so typing anywhere re-rendered the
 * section and every field inside it. It now subscribes through
 * `useFieldValues` to just its own dependency paths.
 */
import { afterAll, beforeEach, describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useForm } from "react-hook-form";
import { FormFieldsGrid } from "./FormFieldsGrid";
import { widgetRegistry, type WidgetProps } from "@/widgets/widget-registry";
import type { FormFields } from "@quaestor/spec";

const renderCounts: Record<string, number> = {};

function CountingWidget({ name, value, onChange }: WidgetProps) {
  renderCounts[name] = (renderCounts[name] ?? 0) + 1;
  return <input aria-label={name} value={String(value ?? "")} onChange={(e) => onChange(e.target.value)} />;
}

widgetRegistry.register("grid-render-counter", CountingWidget);

/** Renders once: nothing here subscribes to form values, so the section is the only re-render source. */
function Harness({ fields }: { fields: FormFields }) {
  const rhf = useForm({
    defaultValues: Object.fromEntries(Object.keys(fields).map((name) => [name, ""])) as Record<string, unknown>,
  });
  return <FormFieldsGrid fields={fields} fieldProps={() => ({ control: rhf.control })} />;
}

beforeEach(() => {
  for (const key of Object.keys(renderCounts)) delete renderCounts[key];
});

afterAll(() => {
  widgetRegistry.unregister("grid-render-counter");
});

describe("FormFieldsGrid subscriptions", () => {
  it("does not re-render a section without dependencies while typing in an unrelated field", async () => {
    const user = userEvent.setup();
    render(
      <Harness
        fields={{
          intro: { label: "Intro", type: "grid-render-counter" },
          section: { label: "Section", type: "section", collapsible: true },
          inside: { label: "Inside", type: "grid-render-counter" },
        }}
      />,
    );

    const intro = screen.getByLabelText("intro");
    await user.type(intro, "a");
    const insideAfterFirstKey = renderCounts.inside;
    await user.type(intro, "bc");

    expect(renderCounts.intro).toBeGreaterThan(3);
    expect(renderCounts.inside).toBe(insideAfterFirstKey);
  });
});
