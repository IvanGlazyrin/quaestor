import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor, renderHook, act } from "@testing-library/react";
import { FormEngine } from "@/engines/form/FormEngine";
import { useRelationActions } from "@/engines/relation/useRelationActions";
import type { ResourceSchema } from "@quaestor/spec";

const resource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  form: {
    fields: {
      name: { label: "Name", type: "text" },
      sheds: {
        label: "Sheds",
        type: "relation",
        relationManager: {
          kind: "belongsToMany", relatedTable: "sheds", labelField: "name",
          pivotTable: "todo_shed", pivotForeignKey: "todo_id", pivotRelatedKey: "shed_id",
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
      if (url === "/admin/todos/7/sheds" && init?.method === "POST") {
        return jsonResponse({ attached: [{ id: 2, name: "New shed" }], available: [] });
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
        relationManagers={{ sheds: { attached: [], available: [] } }}
        onSubmit={() => {}}
      />,
    );

    fireEvent.click(screen.getByRole("button", { name: /Управлять/ }));
    fireEvent.change(screen.getByPlaceholderText("Название"), { target: { value: "New shed" } });
    fireEvent.click(screen.getByRole("button", { name: /Создать/ }));

    await waitFor(() => expect(fetchMock).toHaveBeenCalledWith("/admin/todos/7/sheds", expect.objectContaining({
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ data: { name: "New shed" } }),
    })));
    expect(await screen.findByText("New shed")).toBeInTheDocument();
  });

  it("sends attach and detach/delete intents to the correct relation URLs", async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => jsonResponse({ attached: [], available: [] }));
    vi.stubGlobal("fetch", fetchMock);
    const onData = vi.fn();

    const { result } = renderHook(() => useRelationActions({
      baseUrl: "/admin/todos", recordId: "7", relation: "sheds", enabled: true, onData,
    }));

    await act(async () => { await result.current.onAttach!("2"); });
    expect(fetchMock).toHaveBeenCalledWith("/admin/todos/7/sheds", expect.objectContaining({
      method: "POST", body: JSON.stringify({ attach: ["2"] }),
    }));

    await act(async () => { await result.current.onDetach!("2"); });
    expect(fetchMock).toHaveBeenCalledWith("/admin/todos/7/sheds/2", expect.objectContaining({ method: "DELETE" }));

    await act(async () => { await result.current.onDelete!(3); });
    expect(fetchMock).toHaveBeenCalledWith("/admin/todos/7/sheds/3", expect.objectContaining({ method: "DELETE" }));
    expect(onData).toHaveBeenCalledTimes(3);
  });

  it("returns no actions when relation management is disabled", () => {
    const { result } = renderHook(() => useRelationActions({
      baseUrl: "/admin/todos", recordId: "", relation: "sheds", enabled: false, onData: vi.fn(),
    }));
    expect(result.current).toEqual({});
  });
});
