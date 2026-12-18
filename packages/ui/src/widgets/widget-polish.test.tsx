import { describe, it, expect, vi, afterEach } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { useForm, type Control } from "react-hook-form";
import { UrlWidget, withEmptyOption } from "./basic-widgets";
import { AttachWidget, ButtonWidget } from "./october-widgets";
import { FileUploadWidget } from "./fileupload-widget";
import { RepeaterWidget } from "./repeater-widget";
import { registerBuiltinWidgets } from "./register-builtins";

registerBuiltinWidgets();

describe("widget polish", () => {
  it("withEmptyOption prepends the empty option only when configured", () => {
    const opts = [{ value: "a", label: "A" }];
    expect(withEmptyOption(opts, "All")).toEqual([{ value: "", label: "All" }, ...opts]);
    expect(withEmptyOption(opts, "")).toEqual(opts);
  });

  it("url widget renders a url input", () => {
    render(<UrlWidget name="website" value="" onChange={() => {}} schema={{ type: "url" }} />);
    expect(screen.getByRole("textbox")).toHaveAttribute("type", "url");
  });

  it("button widget becomes a link when attributes.href is set", () => {
    render(
      <ButtonWidget
        name="go"
        value={undefined}
        onChange={() => {}}
        schema={{ type: "button", label: "Docs", attributes: { href: "/docs" } }}
      />,
    );
    expect(screen.getByRole("link", { name: "Docs" })).toHaveAttribute("href", "/docs");
  });

  it("fileupload image mode previews an existing file", () => {
    const { container } = render(
      <FileUploadWidget
        name="photo"
        value="/uploads/a.png"
        onChange={() => {}}
        schema={{ type: "fileupload", mode: "image" }}
      />,
    );
    expect(container.querySelector("img")).toHaveAttribute("src", "/uploads/a.png");
  });

  it("repeater forwards relation context to nested fields", () => {
    function Harness() {
      const rhf = useForm({ defaultValues: { items: [{ rel: "" }] } });
      return (
        <RepeaterWidget
          name="items"
          control={rhf.control as unknown as Control}
          value={[]}
          onChange={() => {}}
          schema={{
            type: "repeater",
            form: { rel: { type: "relation", relationManager: { kind: "hasMany" } } },
          }}
          renderRelationManager={() => <button type="button">Manage</button>}
        />
      );
    }
    render(<Harness />);
    expect(screen.getByRole("button", { name: "Manage" })).toBeInTheDocument();
  });
});

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

describe("AttachWidget uploads", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("uploads the chosen file and stores the returned path when an endpoint is available", async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => jsonResponse({ url: "/uploads/a.pdf" }));
    vi.stubGlobal("fetch", fetchMock);
    const onChange = vi.fn();

    const { container } = render(
      <AttachWidget
        name="attachment"
        value=""
        onChange={onChange}
        uploadUrl="/admin/upload"
        resourceName="todos"
        schema={{ type: "attach" }}
      />,
    );

    fireEvent.change(container.querySelector('input[type="file"]') as HTMLInputElement, {
      target: { files: [new File(["x"], "a.pdf", { type: "application/pdf" })] },
    });

    await waitFor(() => expect(onChange).toHaveBeenCalledWith("/uploads/a.pdf"));
    expect(fetchMock.mock.calls[0][0]).toBe("/admin/upload?resource=todos&field=attachment");
  });

  it("warns that the file is not uploaded when no endpoint is configured", () => {
    const onChange = vi.fn();
    const { container } = render(
      <AttachWidget name="attachment" value="" onChange={onChange} schema={{ type: "attach" }} />,
    );

    fireEvent.change(container.querySelector('input[type="file"]') as HTMLInputElement, {
      target: { files: [new File(["x"], "a.pdf")] },
    });

    expect(onChange).toHaveBeenCalledWith("a.pdf");
    expect(screen.getByText(/not uploaded/i)).toBeInTheDocument();
  });
});
