import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import { renderCell } from "./render-cell";
import type { ColumnSchema } from "@quaestor/spec";

const link: ColumnSchema = { name: "site", type: "link" };

describe("renderCell link safety", () => {
  it("renders http(s), mailto and relative links", () => {
    const { rerender } = render(<>{renderCell("https://example.com/a", link, {})}</>);
    expect(screen.getByRole("link")).toHaveAttribute("href", "https://example.com/a");

    rerender(<>{renderCell("mailto:a@b.c", link, {})}</>);
    expect(screen.getByRole("link")).toHaveAttribute("href", "mailto:a@b.c");

    rerender(<>{renderCell("/admin/todos/1/edit", link, {})}</>);
    expect(screen.getByRole("link")).toHaveAttribute("href", "/admin/todos/1/edit");
  });

  it("does not create anchors for javascript: or data: URLs", () => {
    const { rerender } = render(<>{renderCell("javascript:alert(1)", link, {})}</>);
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(screen.getByText("javascript:alert(1)")).toBeInTheDocument();

    rerender(<>{renderCell("data:text/html,<script>alert(1)</script>", link, {})}</>);
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
  });

  it("renders object links with label and sanitized url", () => {
    const { rerender } = render(<>{renderCell({ url: "https://example.com", label: "Сайт" }, link, {})}</>);
    expect(screen.getByRole("link", { name: "Сайт" })).toHaveAttribute("href", "https://example.com");

    rerender(<>{renderCell({ url: "javascript:alert(1)", label: "Опасная" }, link, {})}</>);
    expect(screen.queryByRole("link")).not.toBeInTheDocument();
    expect(screen.getByText("Опасная")).toBeInTheDocument();
  });

  it("blocks obfuscated schemes and protocol-relative URLs", () => {
    const evil = [
      "java\tscript:alert(1)",
      "java\nscript:alert(1)",
      "\x01javascript:alert(1)",
      "//evil.example/x",
      "\\\\evil.example/x",
      "data:text/html,<script>alert(1)</script>",
      "vbscript:msgbox(1)",
    ];
    for (const value of evil) {
      const { unmount } = render(<>{renderCell(value, link, {})}</>);
      expect(screen.queryByRole("link"), value).not.toBeInTheDocument();
      unmount();
    }
  });
});
