import { afterEach, describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { renderCell } from "./render-cell";
import type { ColumnSchema } from "@quaestor/spec";

const link: ColumnSchema = { name: "site", type: "link" };
const badgeCol: ColumnSchema = { name: "status", type: "badge" };
const avatarCol: ColumnSchema = { name: "photo", type: "avatar" };

afterEach(() => {
  vi.unstubAllGlobals();
});

/** jsdom never loads images; pretend the image loaded so Radix renders AvatarImage. */
class LoadedImage {
  complete = true;
  naturalWidth = 64;
  crossOrigin: string | null = null;
  referrerPolicy = "";
  src = "";
  addEventListener() {}
  removeEventListener() {}
}

describe("renderCell badge", () => {
  it("renders the value inside a badge", () => {
    render(<>{renderCell("open", badgeCol, {})}</>);
    expect(screen.getByText("open")).toHaveAttribute("data-slot", "badge");
  });

  it("renders an em dash for empty values", () => {
    render(<>{renderCell("", badgeCol, {})}</>);
    expect(screen.getByText("—")).toBeInTheDocument();
  });
});

describe("renderCell avatar", () => {
  it("renders a circular image for a string URL", () => {
    vi.stubGlobal("Image", LoadedImage);
    const { container } = render(
      <>{renderCell("https://cdn.example.com/jane.png", avatarCol, { name: "Jane Doe" })}</>,
    );

    const img = container.querySelector("img");
    expect(img).toHaveAttribute("src", "https://cdn.example.com/jane.png");
    expect(img?.closest("[data-slot=avatar]")).toHaveClass("rounded-full");
  });

  it("falls back to initials when there is no image", () => {
    render(<>{renderCell("", avatarCol, { name: "Jane Doe" })}</>);
    expect(screen.getByText("JD")).toBeInTheDocument();
  });

  it("treats a non-URL string as a name for the initials", () => {
    render(<>{renderCell("Ada Lovelace", avatarCol, {})}</>);
    expect(screen.getByText("AL")).toBeInTheDocument();
  });

  it("falls back to the column name when a narrow select omits the name fields", () => {
    render(<>{renderCell("", avatarCol, {})}</>);
    const fallback = screen.getByText("PH");
    expect(fallback).toHaveAttribute("aria-label", "photo");
  });
});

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
      "file:///etc/passwd",
      "blob:https://example.com/x",
    ];
    for (const value of evil) {
      const { unmount } = render(<>{renderCell(value, link, {})}</>);
      expect(screen.queryByRole("link"), value).not.toBeInTheDocument();
      unmount();
    }
  });
});
