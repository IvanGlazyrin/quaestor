import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, renderHook, act, within } from "@testing-library/react";
import { toast } from "sonner";
import { FormEngine } from "@/engines/form/FormEngine";
import { useRelationActions } from "@/engines/relation/useRelationActions";
import type { RelationManagerData, ResourceSchema } from "@quaestor/spec";

const resource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      name: { label: "Name", type: "text" },
      tags: {
        label: "Tags",
        type: "relation",
        relationManager: {
          kind: "belongsToMany",
          relatedTable: "tags",
          labelField: "name",
          pivotTable: "todo_tag",
          pivotForeignKey: "todo_id",
          pivotRelatedKey: "tag_id",
        },
      },
    },
  },
};

function jsonResponse(data: unknown): Response {
  return { ok: true, status: 200, json: async () => data } as Response;
}

describe("RelationManager wiring", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("creates inline through the relation endpoint and renders the response", async () => {
    const fetchMock = vi.fn(async (url: string, init?: RequestInit) => {
      if (url.startsWith("/admin/todos/7/tags") && init?.method === "POST") {
        return jsonResponse({ attached: [{ id: 2, name: "New tag" }], available: [] });
      }
      if (url.startsWith("/admin/todos/7/tags") && (!init?.method || init.method === "GET")) {
        return jsonResponse({ attached: [], available: [] });
      }
      throw new Error("unexpected " + url);
    });
    vi.stubGlobal("fetch", fetchMock);

    render(
      <FormEngine
        resource={resource}
        record={{ id: 7, name: "Todo" }}
        mode="edit"
        submitUrl="/admin/todos/7"
        baseUrl="/admin/todos"
        relationManagers={{ tags: { attached: [], available: [] } }}
        onSubmit={() => {}}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.change(screen.getByPlaceholderText("Название"), { target: { value: "New tag" } });
    fireEvent.click(screen.getByRole("button", { name: /Создать/ }));

    await waitFor(() =>
      expect(fetchMock).toHaveBeenCalledWith(
        "/admin/todos/7/tags?page=1&perPage=50",
        expect.objectContaining({
          method: "POST",
          headers: expect.objectContaining({ "Content-Type": "application/json" }),
          body: JSON.stringify({ data: { name: "New tag" } }),
        }),
      ),
    );
    expect(await screen.findByText("New tag")).toBeInTheDocument();
  });

  it("shows an error toast instead of an unhandled rejection when a relation request fails", async () => {
    const errorSpy = vi.spyOn(toast, "error");
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => ({ ok: false, status: 500 }) as Response);
    vi.stubGlobal("fetch", fetchMock);

    render(
      <FormEngine
        resource={resource}
        record={{ id: 7, name: "Todo" }}
        mode="edit"
        submitUrl="/admin/todos/7"
        baseUrl="/admin/todos"
        relationManagers={{ tags: { attached: [], available: [] } }}
        onSubmit={() => {}}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.change(screen.getByPlaceholderText("Название"), { target: { value: "Broken tag" } });
    fireEvent.click(screen.getByRole("button", { name: /Создать/ }));

    // A rejection here would be reported by Vitest as an unhandled error and fail the file.
    await waitFor(() => expect(errorSpy).toHaveBeenCalledWith("Не удалось обновить связи"));
  });

  it("sends attach and detach/delete intents to the correct relation URLs", async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => jsonResponse({ attached: [], available: [] }));
    vi.stubGlobal("fetch", fetchMock);
    const onData = vi.fn();

    const { result } = renderHook(() =>
      useRelationActions({
        baseUrl: "/admin/todos",
        recordId: "7",
        relation: "tags",
        enabled: true,
        onData,
      }),
    );

    await act(async () => {
      await result.current.onAttach!("2");
    });
    expect(fetchMock).toHaveBeenCalledWith(
      "/admin/todos/7/tags",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ attach: ["2"], pivot: {} }),
      }),
    );

    await act(async () => {
      await result.current.onAttach!("4", { role: "lead" });
    });
    expect(fetchMock).toHaveBeenCalledWith(
      "/admin/todos/7/tags",
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ attach: ["4"], pivot: { role: "lead" } }),
      }),
    );

    await act(async () => {
      await result.current.onUpdatePivot!("2", { role: "lead" });
    });
    expect(fetchMock).toHaveBeenCalledWith(
      "/admin/todos/7/tags/2",
      expect.objectContaining({
        method: "PUT",
        body: JSON.stringify({ pivot: { role: "lead" } }),
      }),
    );

    await act(async () => {
      await result.current.onDetach!("2");
    });
    expect(fetchMock).toHaveBeenCalledWith("/admin/todos/7/tags/2", expect.objectContaining({ method: "DELETE" }));

    await act(async () => {
      await result.current.onDelete!(3);
    });
    expect(fetchMock).toHaveBeenCalledWith("/admin/todos/7/tags/3", expect.objectContaining({ method: "DELETE" }));
    expect(onData).toHaveBeenCalledTimes(5);
  });

  it("sends the XSRF + XHR headers on relation mutations when the cookie exists", async () => {
    document.cookie = "XSRF-TOKEN=relation%2Btoken; path=/";
    try {
      const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) =>
        jsonResponse({ attached: [], available: [] }),
      );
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
        await result.current.onAttach!("2");
      });

      const init = fetchMock.mock.calls[0][1] as RequestInit;
      expect(init.headers).toMatchObject({
        "Content-Type": "application/json",
        "X-Requested-With": "XMLHttpRequest",
        "X-XSRF-TOKEN": "relation+token",
      });
    } finally {
      document.cookie = "XSRF-TOKEN=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/";
    }
  });

  it("returns no actions when relation management is disabled", () => {
    const { result } = renderHook(() =>
      useRelationActions({
        baseUrl: "/admin/todos",
        recordId: "",
        relation: "tags",
        enabled: false,
        onData: vi.fn(),
      }),
    );
    expect(result.current).toEqual({});
  });

  it("re-seeds relation data when relationManagers changes on a partial reload", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => jsonResponse({ attached: [], available: [] })),
    );
    const formProps = (data: RelationManagerData) => ({
      resource,
      record: { id: 7, name: "Todo" },
      mode: "edit" as const,
      submitUrl: "/admin/todos/7",
      baseUrl: "/admin/todos",
      relationManagers: { tags: data },
      onSubmit: () => {},
    });

    const { rerender } = render(<FormEngine {...formProps({ attached: [], available: [] })} />);
    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    expect(screen.getByText("Пусто.")).toBeInTheDocument();

    rerender(<FormEngine {...formProps({ attached: [{ id: 3, name: "Reloaded tag" }], available: [] })} />);
    expect(await screen.findByText("Reloaded tag")).toBeInTheDocument();
  });

  it("keeps locally updated relation data on an unrelated parent re-render", async () => {
    const fetchMock = vi.fn(async () => jsonResponse({ attached: [{ id: 2, name: "New tag" }], available: [] }));
    vi.stubGlobal("fetch", fetchMock);
    const formProps = () => ({
      resource,
      record: { id: 7, name: "Todo" },
      mode: "edit" as const,
      submitUrl: "/admin/todos/7",
      baseUrl: "/admin/todos",
      relationManagers: { tags: { attached: [], available: [] } },
      onSubmit: () => {},
    });

    const { rerender } = render(<FormEngine {...formProps()} />);
    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.change(screen.getByPlaceholderText("Название"), { target: { value: "New tag" } });
    fireEvent.click(screen.getByRole("button", { name: /Создать/ }));
    expect(await screen.findByText("New tag")).toBeInTheDocument();

    // Same prop content, fresh object identity: the local action result must survive.
    rerender(<FormEngine {...formProps()} />);
    expect(screen.getByText("New tag")).toBeInTheDocument();
  });

  it("keeps the page label and rows in sync after close and reopen", async () => {
    const firstPage = Array.from({ length: 50 }, (_, i) => ({ id: i + 1, name: `Row ${i + 1}` }));
    const fetchMock = vi.fn(async (url: string) =>
      url.includes("page=2")
        ? jsonResponse({ attached: [{ id: 101, name: "Second page row" }], available: [] })
        : jsonResponse({ attached: firstPage, available: [] }),
    );
    vi.stubGlobal("fetch", fetchMock);

    render(
      <FormEngine
        resource={resource}
        record={{ id: 7, name: "Todo" }}
        mode="edit"
        submitUrl="/admin/todos/7"
        baseUrl="/admin/todos"
        relationManagers={{ tags: { attached: firstPage, available: [] } }}
        onSubmit={() => {}}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.click(screen.getByRole("button", { name: "Следующая страница: Привязанные" }));
    expect(await screen.findByText("Second page row")).toBeInTheDocument();
    expect(screen.getAllByText("Страница 2").length).toBeGreaterThan(0);

    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).not.toBeInTheDocument());
    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));

    // The rows kept by FormEngine belong to page 2: the label and pager must say so.
    expect(screen.getByText("Second page row")).toBeInTheDocument();
    expect(screen.getAllByText("Страница 2").length).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: "Предыдущая страница: Привязанные" })).toBeEnabled();
  });

  it("does not render the relation manager in create mode when no relation actions exist", () => {
    render(
      <FormEngine
        resource={resource}
        mode="create"
        submitUrl="/admin/todos"
        baseUrl="/admin/todos"
        onSubmit={() => {}}
      />,
    );

    expect(screen.queryByRole("button", { name: /Управлять/ })).not.toBeInTheDocument();
  });

  it("does not render the relation manager in preview mode (read-only)", () => {
    render(
      <FormEngine
        resource={resource}
        record={{ id: 7, name: "Todo" }}
        mode="preview"
        submitUrl="/admin/todos/7"
        baseUrl="/admin/todos"
        onSubmit={() => {}}
      />,
    );

    expect(screen.queryByRole("button", { name: /Управлять/ })).not.toBeInTheDocument();
  });

  it("keeps the relation manager in create mode when the page provides callbacks", () => {
    render(
      <FormEngine
        resource={resource}
        mode="create"
        submitUrl="/admin/todos"
        baseUrl="/admin/todos"
        onRelationCreate={() => {}}
        onSubmit={() => {}}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    const dialog = screen.getByRole("dialog");
    expect(within(dialog).getByRole("button", { name: /Создать/ })).toBeInTheDocument();
    expect(within(dialog).queryByRole("button", { name: "Привязать" })).not.toBeInTheDocument();
  });
});
