import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { NavigationBranding } from "./NavigationBranding";

describe("NavigationBranding", () => {
  it("renders title + custom logo + alt + href", () => {
    const { container } = render(
      <NavigationBranding
        title="Fallback"
        branding={{ title: "Acme", logoUrl: "/logo.svg", logoAlt: "Acme mark", href: "/home" }}
      />,
    );
    expect(screen.getByRole("link").getAttribute("href")).toBe("/home");
    expect(container.querySelector("img")).toHaveAttribute("src", "/logo.svg");
    expect(container.querySelector("img")).toHaveAttribute("alt", "Acme mark");
    expect(screen.getByText("Acme")).toBeInTheDocument();
    expect(screen.queryByText("Fallback")).not.toBeInTheDocument();
  });

  it("uses title + href + Lucide + safe fallbacks", () => {
    const { container, rerender } = render(<NavigationBranding title="Ops" branding={{ icon: "check-square" }} />);
    expect(screen.getByRole("link", { name: "Ops" })).toHaveAttribute("href", "/");
    expect(container.querySelector("svg")).not.toBeNull();

    rerender(<NavigationBranding title="Ops" branding={{ icon: "not-a-real-icon", logoUrl: "", href: "" }} />);
    expect(screen.getByRole("link", { name: "Ops" })).toHaveAttribute("href", "/");
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("svg")).toBeNull();
  });

  it("renders malformed + invalid href without throwing + uses safe fallback", () => {
    for (const invalid of [
      null,
      undefined,
      "",
      "   ",
      "http://[",
      "http://%",
      "https://exa mple.com",
      "javascript:alert(1)",
      1,
      {},
      [],
    ]) {
      const { unmount } = render(<NavigationBranding title="Acme" branding={{ href: invalid as string }} />);
      expect(screen.getByRole("link").getAttribute("href")).toBe("/");
      unmount();
    }
  });

  it("falls back for blank + invalid title + renders explicit title + preserves nonblank", () => {
    const { rerender } = render(<NavigationBranding title="" branding={{ title: "" }} />);
    expect(screen.getByText("Quaestor")).toBeInTheDocument(); // title fallback itself defaults inside component
    rerender(<NavigationBranding title="Ops" branding={{ title: "" }} />);
    expect(screen.getByText("Ops")).toBeInTheDocument();
    rerender(<NavigationBranding title="Ops" branding={{ title: "Acme" }} />);
    expect(screen.getByText("Acme")).toBeInTheDocument();
  });

  it("falls back for whitespace + invalid runtime title values + preserves nonblank content", () => {
    const invalidTitles = ["", " ", "\n\t", null, undefined, 0, 1, true, false, [], {}];
    for (const invalid of invalidTitles) {
      const { unmount } = render(<NavigationBranding title="Ops" branding={{ title: invalid as string }} />);
      expect(screen.getByText("Ops")).toBeInTheDocument();
      unmount();
    }
    const blankCaller = render(<NavigationBranding title={" " as string} />);
    expect(screen.getByText("Quaestor")).toBeInTheDocument();
    blankCaller.unmount();
    const preserve = render(<NavigationBranding title="Ops" branding={{ title: " Acme " }} />);
    expect(preserve.container.querySelector(".quaestor-brand-title")?.textContent).toBe(" Acme ");
    preserve.unmount();
  });

  it("rejects malformed logo markup and falls back to a valid icon", () => {
    const { container } = render(
      <NavigationBranding title="Quaestor" branding={{ logoUrl: "<svg onload=alert(1)>", icon: "check-square" }} />,
    );
    expect(screen.getByText("Quaestor")).toBeInTheDocument();
    expect(container.querySelector("svg[onload]")).toBeNull();
    expect(container.querySelector("img")).toBeNull();
    expect(container.querySelector("svg")).not.toBeNull();
  });

  it("uses a plain anchor for external brand URLs", () => {
    render(<NavigationBranding title="Acme" branding={{ href: "https://example.com" }} />);
    expect(screen.getByRole("link")).toHaveAttribute("rel", "noopener noreferrer");
  });
});
