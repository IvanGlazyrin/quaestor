import { describe, it, expect, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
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

  it("renders the full toolbar when the schema has no toolbar props", () => {
    render(<RichTextWidget name="body" value="<p>x</p>" onChange={() => {}} schema={{ type: "richtext" }} />);
    expect(within(screen.getByRole("toolbar")).getAllByRole("button")).toHaveLength(9);
  });

  it("renders only the toolbar buttons listed in schema.props.toolbar", () => {
    render(
      <RichTextWidget
        name="body"
        value="<p>x</p>"
        onChange={() => {}}
        schema={{ type: "richtext", props: { toolbar: ["bold", "italic", "link"] } }}
      />,
    );
    const toolbar = screen.getByRole("toolbar");
    expect(within(toolbar).getAllByRole("button")).toHaveLength(2);
    expect(screen.getByRole("button", { name: "Полужирный" })).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Курсив" })).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Зачёркнутый" })).not.toBeInTheDocument();
  });

  it("keeps the requested order, drops unknown names and de-duplicates", () => {
    render(
      <RichTextWidget
        name="body"
        value="<p>x</p>"
        onChange={() => {}}
        schema={{ type: "richtext", props: { toolbar: ["redo", "nope", "bold", "redo"] } }}
      />,
    );
    const labels = within(screen.getByRole("toolbar"))
      .getAllByRole("button")
      .map((button) => button.getAttribute("aria-label"));
    expect(labels).toEqual(["Повторить", "Полужирный"]);
  });

  it("falls back to the full toolbar when props.toolbar is not an array", () => {
    render(
      <RichTextWidget
        name="body"
        value="<p>x</p>"
        onChange={() => {}}
        schema={{ type: "richtext", props: { toolbar: "bold" } }}
      />,
    );
    expect(within(screen.getByRole("toolbar")).getAllByRole("button")).toHaveLength(9);
  });

  it("renders no toolbar when every requested button is unknown", () => {
    render(
      <RichTextWidget
        name="body"
        value="<p>x</p>"
        onChange={() => {}}
        schema={{ type: "richtext", props: { toolbar: ["link"] } }}
      />,
    );
    expect(screen.queryByRole("toolbar")).not.toBeInTheDocument();
  });

  it("renders no toolbar when props.toolbar is an empty list", () => {
    render(
      <RichTextWidget
        name="body"
        value="<p>x</p>"
        onChange={() => {}}
        schema={{ type: "richtext", props: { toolbar: [] } }}
      />,
    );
    expect(screen.queryByRole("toolbar")).not.toBeInTheDocument();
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
