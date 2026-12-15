import { describe, it, expect, vi } from "vitest";
import { act, fireEvent, render, screen } from "@testing-library/react";
import { ListEngine } from "./ListEngine";
import type { ResourceSchema } from "@quaestor/spec";

const resource: ResourceSchema = {
  resource: "todos",
  table: "todos",
  label: "Todos",
  list: {
    columns: [{ name: "id", label: "ID", type: "number" }],
    filters: [{ name: "q", label: "Поиск", type: "text" }],
  },
};

const records = {
  data: [{ id: 1 }],
  total: 1,
  perPage: 15,
  currentPage: 1,
  lastPage: 1,
  from: 1,
  to: 1,
};

describe("ListEngine filter navigation", () => {
  it("navigates once after the typed filter settles", () => {
    vi.useFakeTimers();
    try {
      const onNavigate = vi.fn();
      render(
        <ListEngine
          resource={resource}
          records={records}
          query={{ page: 1, perPage: 15, filters: {} }}
          baseUrl="/admin/todos"
          onNavigate={onNavigate}
        />,
      );
      const input = screen.getByRole("textbox");
      fireEvent.change(input, { target: { value: "a" } });
      fireEvent.change(input, { target: { value: "ab" } });
      fireEvent.change(input, { target: { value: "abc" } });
      expect(onNavigate).not.toHaveBeenCalled();

      act(() => vi.advanceTimersByTime(300));

      expect(onNavigate).toHaveBeenCalledTimes(1);
      expect(decodeURIComponent(onNavigate.mock.calls[0][0] as string)).toContain("filters[q]=abc");
    } finally {
      vi.useRealTimers();
    }
  });
});
