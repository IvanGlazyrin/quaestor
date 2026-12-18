/** R27: search + pagination for the RelationManager UI (the adapter already accepts page/perPage/q). */
import { describe, expect, it, vi, afterEach } from "vitest";
import { act, fireEvent, render, renderHook, screen, waitFor, within } from "@testing-library/react";
import { RelationManager } from "./RelationManager";
import { useRelationActions } from "./useRelationActions";
import type { RelationManagerSchema, ResourceRecord, SelectOption } from "@quaestor/spec";

const schema: RelationManagerSchema = { kind: "belongsToMany", columns: [{ name: "name" }] };

function jsonResponse(data: unknown): Response {
  return { ok: true, status: 200, json: async () => data } as Response;
}

function options(count: number, offset = 0): SelectOption[] {
  return Array.from({ length: count }, (_, i) => ({ value: offset + i + 1, label: `Tag ${offset + i + 1}` }));
}

function records(count: number, offset = 0): ResourceRecord[] {
  return Array.from({ length: count }, (_, i) => ({ id: offset + i + 1, name: `Row ${offset + i + 1}` }));
}

function renderManager(overrides: Partial<React.ComponentProps<typeof RelationManager>> = {}) {
  return render(
    <RelationManager
      schema={schema}
      relation="tags"
      attached={[{ id: 1, name: "Tag" }]}
      available={[{ value: 2, label: "Other" }]}
      onAttach={vi.fn()}
      onDetach={vi.fn()}
      onDelete={vi.fn()}
      {...overrides}
    />,
  );
}

function open() {
  fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((r) => {
    resolve = r;
  });
  return { promise, resolve };
}

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  vi.useRealTimers();
});

describe("relation paging transport (useRelationActions)", () => {
  it("loads a page with page/perPage/q in the URL", async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ attached: [], available: [] }));
    vi.stubGlobal("fetch", fetchMock);
    const onData = vi.fn();
    const { result } = renderHook(() =>
      useRelationActions({ baseUrl: "/admin/todos", recordId: "7", relation: "tags", enabled: true, onData }),
    );

    await act(async () => {
      await result.current.onLoad!({ page: 2, perPage: 50, q: "tag" });
    });

    expect(fetchMock).toHaveBeenCalledWith(
      "/admin/todos/7/tags?page=2&perPage=50&q=tag",
      expect.objectContaining({ method: "GET" }),
    );
    expect(onData).toHaveBeenCalledWith({ attached: [], available: [] });
  });

  it("keeps mutations on the page and search currently shown", async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ attached: [], available: [] }));
    vi.stubGlobal("fetch", fetchMock);
    const { result } = renderHook(() =>
      useRelationActions({
        baseUrl: "/admin/todos",
        recordId: "7",
        relation: "tags",
        enabled: true,
        onData: vi.fn(),
      }),
    );

    await act(async () => {
      await result.current.onDetach!("2", { page: 3, perPage: 25, q: "a b" });
    });

    expect(fetchMock).toHaveBeenCalledWith(
      "/admin/todos/7/tags/2?page=3&perPage=25&q=a+b",
      expect.objectContaining({ method: "DELETE" }),
    );
  });

  it("drops a mutation response that resolves after a newer page load", async () => {
    const mutation = deferred<Response>();
    const pageLoad = deferred<Response>();
    const fetchMock = vi
      .fn()
      .mockImplementationOnce(() => mutation.promise)
      .mockImplementationOnce(() => pageLoad.promise);
    vi.stubGlobal("fetch", fetchMock);
    const onData = vi.fn();
    const { result } = renderHook(() =>
      useRelationActions({ baseUrl: "/admin/todos", recordId: "7", relation: "tags", enabled: true, onData }),
    );

    let mutationRequest!: Promise<unknown>;
    let loadRequest!: Promise<unknown>;
    act(() => {
      mutationRequest = result.current.onAttach!("2");
      loadRequest = result.current.onLoad!({ page: 2, perPage: 50 });
    });

    await act(async () => {
      pageLoad.resolve(jsonResponse({ attached: [{ id: 2 }], available: [] }));
      await loadRequest;
    });
    await act(async () => {
      mutation.resolve(jsonResponse({ attached: [{ id: 9 }], available: [] }));
      await mutationRequest;
    });

    // The newer load already refreshed the list; the older mutation must not overwrite it.
    expect(onData).toHaveBeenCalledTimes(1);
    expect(onData).toHaveBeenCalledWith({ attached: [{ id: 2 }], available: [] });
  });

  it("drops a stale page response that resolves after a newer one", async () => {
    const first = deferred<Response>();
    const second = deferred<Response>();
    const fetchMock = vi
      .fn()
      .mockImplementationOnce(() => first.promise)
      .mockImplementationOnce(() => second.promise);
    vi.stubGlobal("fetch", fetchMock);
    const onData = vi.fn();
    const { result } = renderHook(() =>
      useRelationActions({ baseUrl: "/admin/todos", recordId: "7", relation: "tags", enabled: true, onData }),
    );

    let firstRequest!: Promise<unknown>;
    let secondRequest!: Promise<unknown>;
    act(() => {
      firstRequest = result.current.onLoad!({ page: 1, perPage: 50 });
      secondRequest = result.current.onLoad!({ page: 2, perPage: 50 });
    });

    await act(async () => {
      second.resolve(jsonResponse({ attached: [{ id: 2 }], available: [] }));
      await secondRequest;
    });
    await act(async () => {
      first.resolve(jsonResponse({ attached: [{ id: 1 }], available: [] }));
      await firstRequest;
    });

    expect(onData).toHaveBeenCalledTimes(1);
    expect(onData).toHaveBeenCalledWith({ attached: [{ id: 2 }], available: [] });
  });
});

describe("RelationManager search and pagination", () => {
  it("debounces the available search and sends q on page 1", () => {
    vi.useFakeTimers();
    const onLoad = vi.fn();
    renderManager({ onLoad });
    open();

    const search = screen.getByLabelText("Поиск по доступным");
    fireEvent.change(search, { target: { value: "ta" } });
    fireEvent.change(search, { target: { value: "tag" } });
    expect(onLoad).not.toHaveBeenCalled();

    act(() => vi.advanceTimersByTime(299));
    expect(onLoad).not.toHaveBeenCalled();
    act(() => vi.advanceTimersByTime(1));
    expect(onLoad).toHaveBeenCalledTimes(1);
    expect(onLoad).toHaveBeenCalledWith({ page: 1, perPage: 50, q: "tag" });

    fireEvent.change(search, { target: { value: "" } });
    act(() => vi.advanceTimersByTime(300));
    expect(onLoad).toHaveBeenLastCalledWith({ page: 1, perPage: 50 });
  });

  it("offers the next available page only when the current one is full", async () => {
    const onLoad = vi.fn();
    renderManager({ onLoad, available: options(50) });
    open();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Доступные" }));
    });
    expect(onLoad).toHaveBeenLastCalledWith({ page: 2, perPage: 50 });
  });

  it("hides the next available page on a short page", () => {
    renderManager({ onLoad: vi.fn(), available: options(3) });
    open();

    // One short page: no successor and nothing to go back to, so no pager at all.
    expect(screen.queryByRole("button", { name: "Следующая страница: Доступные" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Предыдущая страница: Доступные" })).not.toBeInTheDocument();
  });

  it("pages the attached list with the perPage prop", async () => {
    const onLoad = vi.fn();
    renderManager({ onLoad, attached: records(3), available: [], perPage: 3 });
    open();

    fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Привязанные" }));
    await waitFor(() => expect(onLoad).toHaveBeenLastCalledWith({ page: 2, perPage: 3 }));

    // onLoad resolves inside the request, but `busy` clears a tick later: the
    // prev button can still be disabled here, and a click on a disabled button
    // is lost. Wait for the pager to commit page 2 before navigating back.
    const prev = screen.getByRole("button", { name: "Предыдущая страница: Привязанные" });
    await waitFor(() => expect(prev).toBeEnabled());
    expect(screen.getAllByText("Страница 2").length).toBeGreaterThan(0);

    fireEvent.click(prev);
    await waitFor(() => expect(onLoad).toHaveBeenLastCalledWith({ page: 1, perPage: 3 }));
  });

  it("resets to page 1 when the search changes", async () => {
    vi.useFakeTimers();
    const onLoad = vi.fn();
    renderManager({ onLoad, available: options(50) });
    open();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Доступные" }));
    });
    expect(onLoad).toHaveBeenLastCalledWith({ page: 2, perPage: 50 });

    fireEvent.change(screen.getByLabelText("Поиск по доступным"), { target: { value: "tag" } });
    await act(async () => vi.advanceTimersByTime(300));
    expect(onLoad).toHaveBeenLastCalledWith({ page: 1, perPage: 50, q: "tag" });
  });

  it("sends the current page and search with attach", async () => {
    const onAttach = vi.fn();
    const onLoad = vi.fn();
    renderManager({ onAttach, onLoad, attached: [], available: options(50) });
    open();

    fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Доступные" }));
    fireEvent.keyDown(screen.getByRole("combobox"), { key: "ArrowDown" });
    fireEvent.click(await screen.findByRole("option", { name: "Tag 1" }));
    fireEvent.click(screen.getByRole("button", { name: "Привязать" }));

    await waitFor(() => expect(onAttach).toHaveBeenCalledWith("1", {}, { page: 2, perPage: 50 }));
  });

  it("sends the search term with attach", async () => {
    const onAttach = vi.fn();
    const onLoad = vi.fn();
    renderManager({ onAttach, onLoad, attached: [], available: options(50) });
    open();

    fireEvent.change(screen.getByLabelText("Поиск по доступным"), { target: { value: "tag" } });
    await waitFor(() => expect(onLoad).toHaveBeenCalledWith({ page: 1, perPage: 50, q: "tag" }));

    fireEvent.keyDown(screen.getByRole("combobox"), { key: "ArrowDown" });
    fireEvent.click(await screen.findByRole("option", { name: "Tag 1" }));
    fireEvent.click(screen.getByRole("button", { name: "Привязать" }));

    await waitFor(() => expect(onAttach).toHaveBeenCalledWith("1", {}, { page: 1, perPage: 50, q: "tag" }));
  });

  it("blocks the attach button until the request settles", async () => {
    const pending = deferred<void>();
    const onAttach = vi.fn(() => pending.promise);
    renderManager({ onAttach, attached: [], available: options(2) });
    open();

    fireEvent.keyDown(screen.getByRole("combobox"), { key: "ArrowDown" });
    fireEvent.click(await screen.findByRole("option", { name: "Tag 1" }));
    const attach = screen.getByRole("button", { name: "Привязать" });
    fireEvent.click(attach);

    expect(attach).toBeDisabled();
    expect(attach).toHaveAttribute("aria-busy", "true");

    await act(async () => pending.resolve());
    await waitFor(() => expect(attach).not.toHaveAttribute("aria-busy"));
  });

  it("pages once per click while the request is pending", async () => {
    const pending = deferred<void>();
    const onLoad = vi.fn(() => pending.promise);
    renderManager({ onLoad, attached: records(50), available: options(50) });
    open();

    const next = screen.getByRole("button", { name: "Следующая страница: Привязанные" });
    fireEvent.click(next);
    fireEvent.click(next);

    expect(onLoad).toHaveBeenCalledTimes(1);
    expect(onLoad).toHaveBeenLastCalledWith({ page: 2, perPage: 50 });

    await act(async () => pending.resolve());
  });

  it("reloads page 1 when perPage changes", () => {
    const onLoad = vi.fn();
    const { rerender } = renderManager({ onLoad, available: options(50) });
    open();
    expect(onLoad).not.toHaveBeenCalled();

    rerender(
      <RelationManager
        schema={schema}
        relation="tags"
        attached={[{ id: 1, name: "Tag" }]}
        available={options(50)}
        onAttach={vi.fn()}
        onLoad={onLoad}
        perPage={25}
      />,
    );

    expect(onLoad).toHaveBeenCalledTimes(1);
    expect(onLoad).toHaveBeenCalledWith({ page: 1, perPage: 25 });
  });

  it("returns to page 1 when detaching empties the current page", async () => {
    const onLoad = vi.fn();
    const onDetach = vi.fn(async () => ({ attached: [], available: [] }));
    renderManager({ onLoad, onDetach, attached: records(50), available: [] });
    open();

    fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Привязанные" }));
    expect(onLoad).toHaveBeenLastCalledWith({ page: 2, perPage: 50 });

    fireEvent.click(screen.getAllByRole("button", { name: "Отвязать" })[0]);
    fireEvent.click(within(screen.getByRole("alertdialog")).getByRole("button", { name: "Отвязать" }));

    await waitFor(() => expect(onDetach).toHaveBeenCalledWith(1, { page: 2, perPage: 50 }));
    await waitFor(() => expect(onLoad).toHaveBeenLastCalledWith({ page: 1, perPage: 50 }));
  });

  it("does not reload again when the detach response still has rows", async () => {
    const onLoad = vi.fn();
    const onDetach = vi.fn(async () => ({ attached: records(1), available: [] }));
    renderManager({ onLoad, onDetach, attached: records(50), available: [] });
    open();

    fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Привязанные" }));
    expect(onLoad).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getAllByRole("button", { name: "Отвязать" })[0]);
    fireEvent.click(within(screen.getByRole("alertdialog")).getByRole("button", { name: "Отвязать" }));

    await waitFor(() => expect(onDetach).toHaveBeenCalled());
    expect(onLoad).toHaveBeenCalledTimes(1);
  });

  it("returns to page 1 when a pivot save empties the current page", async () => {
    const onLoad = vi.fn();
    const onUpdatePivot = vi.fn(async () => ({ attached: [], available: [] }));
    renderManager({
      onLoad,
      onUpdatePivot,
      attached: records(50),
      available: [],
      schema: { ...schema, pivotFields: [{ name: "role", type: "text", label: "Role" }] },
    });
    open();

    fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Привязанные" }));
    expect(onLoad).toHaveBeenLastCalledWith({ page: 2, perPage: 50 });

    fireEvent.click(screen.getAllByRole("button", { name: "Изменить pivot-поля" })[0]);
    fireEvent.click(screen.getByRole("button", { name: "Сохранить" }));

    await waitFor(() => expect(onUpdatePivot).toHaveBeenCalledWith(1, {}, { page: 2, perPage: 50 }));
    await waitFor(() => expect(onLoad).toHaveBeenLastCalledWith({ page: 1, perPage: 50 }));
  });

  it("keeps the legacy controls when no paging transport is provided", () => {
    renderManager();
    open();

    expect(screen.queryByLabelText("Поиск по доступным")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: /Следующая страница/ })).not.toBeInTheDocument();
  });
});

/** R29: the page/search state must not outlive the rows it was applied to. */
describe("RelationManager view sync", () => {
  it("resets to page 1 when relation data is re-seeded from outside", async () => {
    const onLoad = vi.fn();
    const { rerender } = renderManager({ onLoad, attached: records(50), available: [] });
    open();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Привязанные" }));
    });
    expect(onLoad).toHaveBeenLastCalledWith({ page: 2, perPage: 50 });
    expect(screen.getAllByText("Страница 2").length).toBeGreaterThan(0);

    // Inertia partial reload with preserveState: fresh rows arrive while the shell still says page 2.
    rerender(
      <RelationManager
        schema={schema}
        relation="tags"
        attached={records(3, 100)}
        available={[]}
        onAttach={vi.fn()}
        onLoad={onLoad}
      />,
    );

    expect(screen.getByText("Row 101")).toBeInTheDocument();
    expect(screen.queryByText("Страница 2")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Предыдущая страница: Привязанные" })).not.toBeInTheDocument();
  });

  it("resets the search when relation data is re-seeded from outside", async () => {
    vi.useFakeTimers();
    const onLoad = vi.fn();
    const { rerender } = renderManager({ onLoad, attached: records(50), available: options(50) });
    open();

    fireEvent.change(screen.getByLabelText("Поиск по доступным"), { target: { value: "tag" } });
    await act(async () => vi.advanceTimersByTime(300));
    expect(onLoad).toHaveBeenLastCalledWith({ page: 1, perPage: 50, q: "tag" });

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Доступные" }));
    });
    expect(onLoad).toHaveBeenLastCalledWith({ page: 2, perPage: 50, q: "tag" });

    rerender(
      <RelationManager
        schema={schema}
        relation="tags"
        attached={records(3, 100)}
        available={options(3, 100)}
        onAttach={vi.fn()}
        onLoad={onLoad}
      />,
    );

    expect(screen.getByLabelText("Поиск по доступным")).toHaveValue("");
    expect(screen.queryByText("Страница 2")).not.toBeInTheDocument();

    // The cleared search debounces into a page-1 reload of the re-seeded data.
    await act(async () => vi.advanceTimersByTime(300));
    expect(onLoad).toHaveBeenLastCalledWith({ page: 1, perPage: 50 });
  });

  it("keeps the page when its own load result is applied", async () => {
    const pageTwo = { attached: records(10, 50), available: [] as SelectOption[] };
    const onLoad = vi.fn(async () => pageTwo);
    const { rerender } = renderManager({ onLoad, attached: records(50), available: [] });
    open();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Привязанные" }));
    });
    expect(onLoad).toHaveBeenLastCalledWith({ page: 2, perPage: 50 });

    // The parent applies the load result (FormEngine does this through onData).
    rerender(
      <RelationManager
        schema={schema}
        relation="tags"
        attached={pageTwo.attached}
        available={pageTwo.available}
        onAttach={vi.fn()}
        onLoad={onLoad}
      />,
    );

    expect(screen.getByText("Row 51")).toBeInTheDocument();
    expect(screen.getAllByText("Страница 2").length).toBeGreaterThan(0);
  });

  it("keeps the page when a mutation response is applied", async () => {
    const mutationData = { attached: records(50, 50), available: options(2, 100) };
    const onLoad = vi.fn();
    const onAttach = vi.fn(async () => mutationData);
    const { rerender } = renderManager({ onLoad, onAttach, attached: records(50), available: options(2, 50) });
    open();

    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Привязанные" }));
    });
    expect(onLoad).toHaveBeenLastCalledWith({ page: 2, perPage: 50 });

    fireEvent.keyDown(screen.getByRole("combobox"), { key: "ArrowDown" });
    fireEvent.click(await screen.findByRole("option", { name: "Tag 51" }));
    fireEvent.click(screen.getByRole("button", { name: "Привязать" }));
    await waitFor(() => expect(onAttach).toHaveBeenCalledTimes(1));

    rerender(
      <RelationManager
        schema={schema}
        relation="tags"
        attached={mutationData.attached}
        available={mutationData.available}
        onAttach={onAttach}
        onLoad={onLoad}
      />,
    );

    expect(screen.getByText("Row 51")).toBeInTheDocument();
    expect(screen.getAllByText("Страница 2").length).toBeGreaterThan(0);
  });
});
