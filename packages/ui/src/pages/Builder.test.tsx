import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import Builder from "./Builder";
import type { TableInfo } from "@quaestor/spec";

const sampleTable: TableInfo = {
  name: "sensors",
  primaryKey: ["id"],
  columns: [
    { name: "id", dbType: "bigint", type: "number", nullable: false, primary: true, autoIncrement: true },
    { name: "serial", dbType: "varchar", type: "text", nullable: false },
    { name: "category_id", dbType: "bigint", type: "number", nullable: false },
    { name: "is_active", dbType: "boolean", type: "switch", nullable: false },
  ],
  foreignKeys: [{ column: "category_id", referencedTable: "categories", referencedColumn: "id" }],
};

describe("Builder page", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    for (const part of document.cookie.split(";")) {
      const name = part.split("=")[0]?.trim();
      if (name) document.cookie = `${name}=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/`;
    }
  });

  it("renders Database / Resource / Navigation tabs", () => {
    render(<Builder environment="local" tables={[]} />);
    expect(screen.getByText("Database")).toBeInTheDocument();
    expect(screen.getByText("Resource")).toBeInTheDocument();
    expect(screen.getByText(/Navigation & Permissions/)).toBeInTheDocument();
  });

  it("scaffolds resource from table and persists Navigation + Permissions with YAML", async () => {
    const fetchMock = vi.fn(async (url: string, _init?: RequestInit) => {
      if (url === "/admin/builder/resource") {
        return {
          ok: true,
          json: async () => ({ saved: true, path: "admin/resources/sensors.yaml", crudUrl: "/admin/sensors" }),
        } as Response;
      }
      if (url === "/admin/builder/permissions") {
        return {
          ok: true,
          json: async () => ({
            permissions: [
              { key: "sensors.view", label: "View", action: "view" },
              { key: "sensors.manage", label: "Manage", action: "manage" },
            ],
          }),
        } as Response;
      }
      return { ok: true, json: async () => ({}) } as Response;
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<Builder environment="local" tables={[sampleTable]} />);

    // Generate resource from selected table -> switches to Resource tab
    fireEvent.click(screen.getByRole("button", { name: "Создать ресурс из таблицы" }));
    await waitFor(() => {
      expect(screen.getAllByDisplayValue("sensors").length).toBeGreaterThanOrEqual(2);
    });

    // Add a new form field
    fireEvent.change(screen.getByPlaceholderText("Имя поля…"), { target: { value: "location" } });
    fireEvent.click(screen.getByRole("button", { name: "+ Поле" }));
    expect(screen.getByDisplayValue("location")).toBeInTheDocument();

    // Switch to Navigation & Permissions tab and set group
    fireEvent.mouseDown(screen.getByRole("tab", { name: /Navigation & Permissions/ }));
    fireEvent.click(screen.getByRole("tab", { name: /Navigation & Permissions/ }));
    const groupInput = await screen.findByPlaceholderText("Telemetry");
    fireEvent.change(groupInput, { target: { value: "IoT" } });

    // Save from Navigation tab and verify unified payload
    fireEvent.click(screen.getByRole("button", { name: "Сохранить YAML" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith("/admin/builder/resource", expect.objectContaining({ method: "POST" }));
    });

    const saveCall = fetchMock.mock.calls.find(([u]) => u === "/admin/builder/resource")!;
    const saved = JSON.parse(String(saveCall[1]?.body));
    expect(saved.resource).toBe("sensors");
    expect(saved.form.fields.location).toBeTruthy();
    expect(saved.form.fields.category_id.type).toBe("relation");
    expect(saved.navigation.group).toBe("IoT");
    expect(saved.permissions.view).toBe("sensors.view");

    // "Открыть CRUD" link appears after save
    expect(await screen.findByRole("link", { name: "Открыть CRUD" })).toHaveAttribute("href", "/admin/sensors");
  });

  it("sends the XSRF token with Builder mutations", async () => {
    document.cookie = "XSRF-TOKEN=token%3D1; path=/";
    const fetchMock = vi.fn(
      async (_url: string, _init?: RequestInit) => ({ ok: true, json: async () => ({}) }) as Response,
    );
    vi.stubGlobal("fetch", fetchMock);

    render(<Builder environment="local" tables={[]} />);
    fireEvent.mouseDown(screen.getByRole("tab", { name: /Navigation & Permissions/ }));
    fireEvent.click(screen.getByRole("tab", { name: /Navigation & Permissions/ }));
    fireEvent.click(screen.getByRole("button", { name: "Сохранить YAML" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/admin/builder/resource",
        expect.objectContaining({
          method: "POST",
          headers: expect.objectContaining({
            "Content-Type": "application/json",
            "X-Requested-With": "XMLHttpRequest",
            "X-XSRF-TOKEN": "token=1",
          }),
        }),
      );
    });
  });

  it("reads /builder/tables without XSRF/XHR headers", async () => {
    document.cookie = "XSRF-TOKEN=token%3D1; path=/";
    const fetchMock = vi.fn(
      async (_url: string, _init?: RequestInit) =>
        ({ ok: true, json: async () => ({ tables: [{ name: "sensors", columns: [] }] }) }) as Response,
    );
    vi.stubGlobal("fetch", fetchMock);

    render(<Builder environment="local" tables={[]} />);
    fireEvent.click(screen.getByRole("button", { name: "Обновить таблицы" }));

    expect(await screen.findByRole("button", { name: "sensors" })).toBeInTheDocument();
    const tablesCall = fetchMock.mock.calls.find(([url]) => url === "/admin/builder/tables");
    expect(tablesCall).toBeDefined();
    // A read-only GET carries no request init at all - hence no XSRF/XHR headers.
    expect(tablesCall).toHaveLength(1);
  });

  it("creates a new table via /admin/builder/table", async () => {
    const fetchMock = vi.fn(async (url: string) => {
      if (url === "/admin/builder/table") {
        return { ok: true, json: async () => ({ sql: 'CREATE TABLE "devices" (...)', applied: true }) } as Response;
      }
      if (url === "/admin/builder/tables") {
        return { ok: true, json: async () => ({ tables: [{ name: "devices", columns: [] }] }) } as Response;
      }
      if (url === "/admin/builder/introspect") {
        return {
          ok: true,
          json: async () => ({
            name: "devices",
            columns: [{ name: "id", dbType: "bigint", type: "number", nullable: false, primary: true }],
          }),
        } as Response;
      }
      return { ok: true, json: async () => ({}) } as Response;
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<Builder environment="local" tables={[]} />);
    fireEvent.click(screen.getByRole("button", { name: "+ Таблица" }));
    fireEvent.change(screen.getByDisplayValue("new_table"), { target: { value: "devices" } });
    fireEvent.click(screen.getByRole("button", { name: "Создать таблицу" }));

    await waitFor(() => {
      expect(fetchMock).toHaveBeenCalledWith(
        "/admin/builder/table",
        expect.objectContaining({
          method: "POST",
          body: expect.stringContaining('"apply":true'),
        }),
      );
    });
  });
});
