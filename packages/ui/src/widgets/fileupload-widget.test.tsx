import { describe, it, expect, vi, afterEach } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { FileUploadWidget } from "./fileupload-widget";

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

describe("FileUploadWidget upload endpoint", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("posts to uploadUrl with the resource permission scope", async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => jsonResponse({ url: "/uploads/a.txt" }));
    vi.stubGlobal("fetch", fetchMock);
    const onChange = vi.fn();

    const { container } = render(
      <FileUploadWidget
        name="attachment"
        value={undefined}
        onChange={onChange}
        uploadUrl="/admin/upload"
        resourceName="todos"
        schema={{ type: "fileupload" }}
      />,
    );

    const input = container.querySelector('input[type="file"]') as HTMLInputElement;
    const file = new File(["hello"], "a.txt", { type: "text/plain" });
    fireEvent.change(input, { target: { files: [file] } });

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    expect(fetchMock.mock.calls[0][0]).toBe("/admin/upload?resource=todos&field=attachment");
    await waitFor(() => expect(onChange).toHaveBeenCalledWith("/uploads/a.txt"));
  });

  it("uses schema.uploadUrl and does not duplicate resource", async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => jsonResponse({ path: "stored.txt" }));
    vi.stubGlobal("fetch", fetchMock);
    const onChange = vi.fn();

    const { container } = render(
      <FileUploadWidget
        name="attachment"
        value={undefined}
        onChange={onChange}
        uploadUrl="/ignored"
        resourceName="todos"
        schema={{ type: "fileupload", uploadUrl: "/custom/upload?resource=other", disk: "s3" }}
      />,
    );

    const input = container.querySelector('input[type="file"]') as HTMLInputElement;
    fireEvent.change(input, { target: { files: [new File(["x"], "b.bin")] } });

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    expect(fetchMock.mock.calls[0][0]).toBe("/custom/upload?resource=other&field=attachment");
    const init = fetchMock.mock.calls[0][1] as RequestInit;
    expect((init.body as FormData).get("disk")).toBe("s3");
    await waitFor(() => expect(onChange).toHaveBeenCalledWith("stored.txt"));
  });

  it("sends the XSRF header alongside the upload when the cookie exists", async () => {
    document.cookie = "XSRF-TOKEN=upload%2Btoken; path=/";
    try {
      const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => jsonResponse({ path: "stored.txt" }));
      vi.stubGlobal("fetch", fetchMock);
      const { container } = render(
        <FileUploadWidget name="attachment" value={undefined} onChange={vi.fn()} schema={{ type: "fileupload" }} />,
      );

      fireEvent.change(container.querySelector('input[type="file"]') as HTMLInputElement, {
        target: { files: [new File(["x"], "d.txt")] },
      });

      await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
      const init = fetchMock.mock.calls[0][1] as RequestInit;
      expect(init.headers).toMatchObject({
        "X-Requested-With": "XMLHttpRequest",
        "X-XSRF-TOKEN": "upload+token",
      });
    } finally {
      document.cookie = "XSRF-TOKEN=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/";
    }
  });

  it("shows an error when the server rejects the upload", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse({ error: "no" }, 403)),
    );
    const onChange = vi.fn();
    const { container } = render(
      <FileUploadWidget name="attachment" value={undefined} onChange={onChange} schema={{ type: "fileupload" }} />,
    );
    fireEvent.change(container.querySelector('input[type="file"]') as HTMLInputElement, {
      target: { files: [new File(["x"], "c.txt")] },
    });
    await waitFor(() => expect(screen.getByText("Выбрать файл")).toBeInTheDocument());
    expect(onChange).not.toHaveBeenCalled();
  });
});
