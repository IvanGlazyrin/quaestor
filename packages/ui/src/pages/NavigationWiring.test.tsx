import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { ResourceSchema } from "@quaestor/spec";
import Builder from "./Builder";
import ResourceForm from "./ResourceForm";
import ResourceIndex from "./ResourceIndex";

const resource: ResourceSchema = { resource: "todos", table: "todos", label: "Todos" };
const shared = {
  navigation: [],
  navigationConfig: { layout: "top", side: "right", style: "modern", tree: false, collapsible: false } as const,
  branding: { title: "Acme", logoUrl: "/logo.svg", logoAlt: "Acme", href: "/home" },
};

function expectConfiguredShell() {
  const shell = document.querySelector(".quaestor-shell");
  expect(shell).toHaveAttribute("data-navigation-layout", "top");
  expect(shell).toHaveAttribute("data-navigation-side", "right");
  expect(shell).toHaveAttribute("data-navigation-style", "modern");
  expect(shell).toHaveAttribute("data-navigation-tree", "false");
  expect(shell).toHaveAttribute("data-navigation-collapsible", "false");
  expect(document.querySelector(".quaestor-brand-logo")).toHaveAttribute("src", "/logo.svg");
  expect(screen.getAllByText("Acme").length).toBeGreaterThan(0);
}

describe("page-level navigation + branding prop wiring", () => {
  it("ResourceIndex forwards shared navigation props", () => {
    render(
      <ResourceIndex
        {...shared}
        resource={resource}
        records={{ data: [], total: 0, perPage: 15, currentPage: 1, lastPage: 1, from: 0, to: 0 }}
        query={{ page: 1, perPage: 15, filters: {} }}
        baseUrl="/admin/todos"
      />,
    );
    expectConfiguredShell();
  });

  it("ResourceForm forwards shared navigation props", () => {
    render(
      <ResourceForm
        {...shared}
        resource={resource}
        mode="create"
        submitUrl="/admin/todos"
        method="post"
        baseUrl="/admin/todos"
      />,
    );
    expectConfiguredShell();
  });

  it("Builder forwards shared navigation props", () => {
    render(<Builder {...shared} environment="local" />);
    expectConfiguredShell();
  });
});
