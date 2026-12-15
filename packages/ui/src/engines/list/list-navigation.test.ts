import { beforeEach, describe, expect, it, vi } from "vitest";

const { post, visit } = vi.hoisted(() => ({ post: vi.fn(), visit: vi.fn() }));
vi.mock("@inertiajs/react", () => ({ router: { post, visit } }));

import { bulkDeleteUrl, navigateTo } from "./list-navigation";

interface VisitOptions {
  preserveState?: boolean;
  onSuccess?: () => void;
  onError?: (errors: Record<string, string>) => void;
  onFinish?: () => void;
}

describe("bulkDeleteUrl", () => {
  beforeEach(() => {
    post.mockReset();
  });

  it("posts the selected ids and resolves when Inertia reports success", async () => {
    post.mockImplementation((_url: string, _data: unknown, options: VisitOptions) => options.onSuccess?.());

    await expect(bulkDeleteUrl("/admin/todos", [1, 2])).resolves.toBeUndefined();
    expect(post).toHaveBeenCalledWith(
      "/admin/todos/bulk-delete",
      { ids: [1, 2] },
      expect.objectContaining({ preserveState: true }),
    );
  });

  it("rejects with the server message when Inertia reports an error", async () => {
    post.mockImplementation((_url: string, _data: unknown, options: VisitOptions) =>
      options.onError?.({ ids: "Not allowed" }),
    );

    await expect(bulkDeleteUrl("/admin/todos", [1])).rejects.toThrow("Not allowed");
  });

  it("rejects when the visit finishes without success (network failure, cancel)", async () => {
    post.mockImplementation((_url: string, _data: unknown, options: VisitOptions) => options.onFinish?.());

    await expect(bulkDeleteUrl("/admin/todos", [1])).rejects.toThrow("Bulk delete failed");
  });

  it("resolves without a request in mock mode", async () => {
    await expect(bulkDeleteUrl("/admin/todos", [1], true)).resolves.toBeUndefined();
    expect(post).not.toHaveBeenCalled();
  });
});

describe("navigateTo", () => {
  beforeEach(() => {
    visit.mockReset();
  });

  it("routes real navigation through Inertia", () => {
    navigateTo("/admin/todos/create");
    expect(visit).toHaveBeenCalledWith("/admin/todos/create");
  });

  it("opens preview targets in a new tab so the host page (Builder) survives", () => {
    const open = vi.spyOn(window, "open").mockReturnValue(null);
    try {
      navigateTo("/admin/todos/create", true);
      expect(open).toHaveBeenCalledWith("/admin/todos/create", "_blank", "noopener,noreferrer");
      expect(visit).not.toHaveBeenCalled();
    } finally {
      open.mockRestore();
    }
  });

  it("prefers an explicit onNavigate over both transports", () => {
    const onNavigate = vi.fn();
    navigateTo("/admin/todos/create", true, onNavigate);
    expect(onNavigate).toHaveBeenCalledWith("/admin/todos/create");
    expect(visit).not.toHaveBeenCalled();
  });
});
