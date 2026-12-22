import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { toast } from "sonner";
import { ButtonWidget } from "./october-widgets";
import type { FieldSchema } from "@quaestor/spec";

const { visit, reload } = vi.hoisted(() => ({ visit: vi.fn(), reload: vi.fn() }));
vi.mock("@inertiajs/react", () => ({ router: { visit, reload } }));

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

function buttonSchema(attributes: Record<string, unknown>, extra: Partial<FieldSchema> = {}): FieldSchema {
  return { type: "button", label: "Run", attributes, ...extra };
}

function renderButton(schema: FieldSchema, disabled = false) {
  return render(<ButtonWidget name="run" value={undefined} onChange={vi.fn()} schema={schema} disabled={disabled} />);
}

describe("ButtonWidget October actions", () => {
  beforeEach(() => {
    window.history.replaceState({}, "", "/admin/todos/7/edit");
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    visit.mockReset();
    reload.mockReset();
    window.history.replaceState({}, "", "/");
  });

  it("posts the handler and data-request-data to the record action endpoint", async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    renderButton(buttonSchema({ "data-request": "onSave", "data-request-data": "serial: SN-1, force: true" }));

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    const [url, init] = fetchMock.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe("/admin/todos/7/actions/onSave");
    expect(init.method).toBe("POST");
    expect(JSON.parse(String(init.body))).toEqual({ serial: "SN-1", force: true });
  });

  it("does nothing when the confirm dialog is cancelled", () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    const confirmSpy = vi.spyOn(window, "confirm").mockReturnValue(false);
    renderButton(buttonSchema({ "data-request": "onSave", "data-request-confirm": "Sure?" }));

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    expect(confirmSpy).toHaveBeenCalledWith("Sure?");
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("runs the request when the confirm dialog is accepted", async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    vi.spyOn(window, "confirm").mockReturnValue(true);
    renderButton(buttonSchema({ "data-request": "onSave", "data-request-confirm": "Sure?" }));

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
  });

  it("disables the button while the request is pending", async () => {
    let resolve!: (value: Response) => void;
    const fetchMock = vi.fn(() => new Promise<Response>((r) => (resolve = r)));
    vi.stubGlobal("fetch", fetchMock);
    renderButton(buttonSchema({ "data-request": "onSave" }));
    const button = screen.getByRole("button", { name: "Run" }) as HTMLButtonElement;

    fireEvent.click(button);
    await waitFor(() => expect(button).toBeDisabled());

    resolve(jsonResponse({ ok: true }));
    await waitFor(() => expect(button).toBeEnabled());
  });

  it("shows an error toast when the action fails", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse({ ok: false, error: "device offline" }, 500)),
    );
    const errorSpy = vi.spyOn(toast, "error");
    renderButton(buttonSchema({ "data-request": "onSave" }));

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    await waitFor(() => expect(errorSpy).toHaveBeenCalledTimes(1));
  });

  it("shows the response flash as a toast", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse({ ok: true, flash: { type: "success", message: "Saved" } })),
    );
    const successSpy = vi.spyOn(toast, "success");
    renderButton(buttonSchema({ "data-request": "onSave" }));

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    await waitFor(() => expect(successSpy).toHaveBeenCalledWith("Saved"));
  });

  it("shows an unknown flash type as info, not success", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse({ ok: true, flash: { type: "mystery", message: "Hmm" } })),
    );
    const infoSpy = vi.spyOn(toast, "info");
    const successSpy = vi.spyOn(toast, "success");
    renderButton(buttonSchema({ "data-request": "onSave" }));

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    await waitFor(() => expect(infoSpy).toHaveBeenCalledWith("Hmm"));
    expect(successSpy).not.toHaveBeenCalled();
  });

  it("shows an error toast when fetch itself rejects", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        throw new TypeError("network down");
      }),
    );
    const errorSpy = vi.spyOn(toast, "error");
    renderButton(buttonSchema({ "data-request": "onSave" }));

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    await waitFor(() => expect(errorSpy).toHaveBeenCalledTimes(1));
  });

  it("sends one request when clicked twice before the pending render", async () => {
    let resolve!: (value: Response) => void;
    const fetchMock = vi.fn(() => new Promise<Response>((r) => (resolve = r)));
    vi.stubGlobal("fetch", fetchMock);
    renderButton(buttonSchema({ "data-request": "onSave" }));
    const button = screen.getByRole("button", { name: "Run" }) as HTMLButtonElement;

    // Both clicks in one batch: the second handler still sees pending=false.
    act(() => {
      button.dispatchEvent(new MouseEvent("click", { bubbles: true }));
      button.dispatchEvent(new MouseEvent("click", { bubbles: true }));
    });

    expect(fetchMock).toHaveBeenCalledTimes(1);
    resolve(jsonResponse({ ok: true }));
    await waitFor(() => expect(button).toBeEnabled());
  });

  it("reloads the current props for data-request-update", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse({ ok: true, data: { serial: "SN-2" } })),
    );
    renderButton(buttonSchema({ "data-request": "onSave", "data-request-update": "form: #form" }));

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
  });

  it("follows a redirect returned by the action", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse({ ok: true, redirect: "/admin/todos" })),
    );
    renderButton(buttonSchema({ "data-request": "onSave" }));

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    await waitFor(() => expect(visit).toHaveBeenCalledWith("/admin/todos"));
  });

  it("keeps the plain button inert without data-request", () => {
    const fetchMock = vi.fn();
    vi.stubGlobal("fetch", fetchMock);
    renderButton({ type: "button", label: "Plain" });

    fireEvent.click(screen.getByRole("button", { name: "Plain" }));

    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("does not submit the surrounding form", async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    const onSubmit = vi.fn((e: { preventDefault: () => void }) => e.preventDefault());
    render(
      <form onSubmit={onSubmit}>
        <ButtonWidget
          name="run"
          value={undefined}
          onChange={vi.fn()}
          schema={buttonSchema({ "data-request": "onSave" })}
        />
      </form>,
    );

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    expect(onSubmit).not.toHaveBeenCalled();
  });

  it("still renders an href button as a link", () => {
    renderButton(buttonSchema({ href: "/admin/todos" }));
    expect(screen.getByRole("link", { name: "Run" })).toHaveAttribute("href", "/admin/todos");
  });

  it("disables an action button that has no record page to post to", () => {
    window.history.replaceState({}, "", "/admin/todos/create");
    renderButton(buttonSchema({ "data-request": "onSave" }));
    expect(screen.getByRole("button", { name: "Run" })).toBeDisabled();
  });

  it("honours an explicit data-request-url override", async () => {
    window.history.replaceState({}, "", "/admin/todos");
    const fetchMock = vi.fn(async () => jsonResponse({ ok: true }));
    vi.stubGlobal("fetch", fetchMock);
    renderButton(buttonSchema({ "data-request": "onImport", "data-request-url": "/admin/todos/9/actions/onImport" }));

    fireEvent.click(screen.getByRole("button", { name: "Run" }));

    await waitFor(() => expect(fetchMock).toHaveBeenCalledTimes(1));
    expect((fetchMock.mock.calls[0] as unknown as [string])[0]).toBe("/admin/todos/9/actions/onImport");
  });
});
