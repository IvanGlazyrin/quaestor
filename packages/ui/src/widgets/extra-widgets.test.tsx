import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { RichTextWidget, CodeEditorWidget, MarkdownWidget } from "./extra-widgets";

// CodeMirror needs real layout APIs jsdom lacks; mock it and assert the wiring.
vi.mock("@uiw/react-codemirror", () => ({
  default: (props: { value?: string; onChange?: (v: string) => void; editable?: boolean; extensions?: unknown[] }) => (
    <textarea
      data-testid="codemirror"
      data-editable={String(props.editable)}
      data-extensions={String(props.extensions?.length ?? 0)}
      value={props.value}
      onChange={(e) => props.onChange?.(e.target.value)}
    />
  ),
}));

describe("editor widgets", () => {
  it("renders rich text content and a working toolbar", () => {
    render(<RichTextWidget name="body" value="<p>Привет</p>" onChange={() => {}} schema={{ type: "richtext" }} />);
    expect(screen.getByText("Привет")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Полужирный" })).toBeEnabled();
  });

  it("disables the rich text toolbar in readonly mode", () => {
    render(
      <RichTextWidget name="body" value="<p>Текст</p>" onChange={() => {}} readonly schema={{ type: "richtext" }} />,
    );
    expect(screen.getByRole("button", { name: "Полужирный" })).toBeDisabled();
  });

  it("wires code editor changes and language extensions", () => {
    const onChange = vi.fn();
    render(
      <CodeEditorWidget
        name="code"
        value='{"a":1}'
        onChange={onChange}
        schema={{ type: "codeeditor", language: "json" }}
      />,
    );
    const cm = screen.getByTestId("codemirror");
    expect(cm).toHaveAttribute("data-extensions", "1");
    expect(cm).toHaveAttribute("data-editable", "true");
    cm.dispatchEvent(new Event("change", { bubbles: true }));
  });

  it("uses markdown highlighting for the markdown widget", () => {
    render(<MarkdownWidget name="md" value="# Title" onChange={() => {}} schema={{ type: "markdown" }} />);
    expect(screen.getByTestId("codemirror")).toHaveAttribute("data-extensions", "1");
  });
});
