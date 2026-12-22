import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { PartialWidget } from "./october-widgets";

describe("PartialWidget", () => {
  it("renders server-rendered partial html as markup", () => {
    const { container } = render(
      <PartialWidget
        name="graph"
        value={undefined}
        onChange={() => {}}
        schema={{ type: "partial", path: "$/partials/graph.htm", html: "<p data-probe>Hello</p>" }}
      />,
    );
    const probe = container.querySelector("[data-partial-html] p[data-probe]");
    expect(probe?.textContent).toBe("Hello");
  });

  it("falls back to the path placeholder without html", () => {
    const { getByText } = render(
      <PartialWidget
        name="graph"
        value={undefined}
        onChange={() => {}}
        schema={{ type: "partial", path: "$/partials/graph.htm" }}
      />,
    );
    expect(getByText(/Partial: \$\/partials\/graph\.htm/)).toBeTruthy();
  });
});
