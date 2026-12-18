import { describe, it, expect } from "vitest";
import { render } from "@testing-library/react";
import { FormEngine } from "@/engines/form/FormEngine";
import type { ResourceSchema } from "@quaestor/spec";

const res: ResourceSchema = {
  resource: "x",
  table: "x",
  label: "X",
  form: {
    fields: {
      leftF: { label: "Left", type: "text", span: "left" },
      rightF: { label: "Right", type: "text", span: "right" },
      fullF: { label: "Full", type: "text", span: "full" },
      defF: { label: "Default", type: "text" },
      sw: { label: "Switch", type: "switch" },
    },
  },
};

describe("layout probe", () => {
  it("grid + span classes + label htmlFor + id wiring", () => {
    const { container } = render(
      <FormEngine resource={res} mode="create" submitUrl="/x" baseUrl="/x" onSubmit={() => {}} />,
    );
    const html = container.innerHTML;
    // outer 2-col grid
    expect(container.querySelector(".grid.md\\:grid-cols-2")).toBeTruthy();
    // labels present
    expect(container.textContent).toContain("Left");
    expect(container.textContent).toContain("Right");
    // label htmlFor matches control id for text
    const leftInput = container.querySelector('input[name="leftF"]');
    expect(leftInput?.getAttribute("id")).toBe("leftF");
    expect(container.querySelector('label[for="leftF"]')).toBeTruthy();
    // switch has id
    expect(container.querySelector("#sw")).toBeTruthy();
    expect(container.querySelector('label[for="sw"]')).toBeTruthy();
    // span classes
    const leftField = leftInput?.closest("[data-slot='field']");
    expect(leftField?.className).toContain("md:col-span-1");
    const fullInput = container.querySelector('input[name="fullF"]');
    expect(fullInput?.closest("[data-slot='field']")?.className).toContain("md:col-span-2");
    // Field gap + label not nested wrongly; FieldError not shown when no error
    expect(html).not.toContain('data-slot="field-error"');
  });
});
