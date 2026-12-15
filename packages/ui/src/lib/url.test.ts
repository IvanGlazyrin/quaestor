import { describe, expect, it } from "vitest";
import { sanitizeUrl, WEB_LINK_SCHEMES, type UrlPolicy } from "./url";

const contentPolicy: UrlPolicy = { allow: WEB_LINK_SCHEMES, rejectProtocolRelative: true };
const navigationPolicy: UrlPolicy = {
  allow: WEB_LINK_SCHEMES,
  rejectProtocolRelative: true,
  rejectControlChars: true,
  requireParsable: true,
  base: "http://quaestor.local",
};

describe("sanitizeUrl", () => {
  it("returns null for non-strings and blank values", () => {
    for (const value of [null, undefined, 0, false, {}, [], "", "   "]) {
      expect(sanitizeUrl(value, contentPolicy), String(value)).toBeNull();
    }
  });

  it("keeps relative app paths and schemes allowed by the policy", () => {
    for (const value of [
      "/admin/todos",
      "admin/todos?x=1#y",
      "?page=2",
      "#section",
      "https://example.com/a",
      "HTTP://example.com/A",
      "mailto:a@b.c",
      "tel:+123",
    ]) {
      expect(sanitizeUrl(value, contentPolicy), value).toBe(value);
    }
  });

  it("rejects every scheme outside the policy allow-list", () => {
    for (const value of [
      "javascript:alert(1)",
      "data:text/html,<svg onload=alert(1)>",
      "vbscript:msgbox(1)",
      "file:///etc/passwd",
      "blob:https://example.com/uuid",
      "custom-app://open",
    ]) {
      expect(sanitizeUrl(value, contentPolicy), value).toBeNull();
    }
  });

  it("detects schemes obfuscated with control + whitespace characters", () => {
    for (const value of [
      "java\tscript:alert(1)",
      "java\nscript:alert(1)",
      "\x01javascript:alert(1)",
      "JaVaScRiPt:alert(1)",
      "java\u0085script:alert(1)",
    ]) {
      expect(sanitizeUrl(value, contentPolicy), JSON.stringify(value)).toBeNull();
    }
  });

  it("rejects protocol-relative and backslash variants only when the policy asks", () => {
    for (const value of ["//evil.example/x", "\\\\evil.example/x", "/\\evil.example/x"]) {
      expect(sanitizeUrl(value, contentPolicy), value).toBeNull();
      expect(sanitizeUrl(value, { allow: WEB_LINK_SCHEMES }), value).toBe(value);
    }
  });

  it("rejects raw control characters only when the policy asks", () => {
    const withNewline = "https://example.com/a\nb";
    expect(sanitizeUrl(withNewline, contentPolicy)).toBe(withNewline);
    expect(sanitizeUrl(withNewline, navigationPolicy)).toBeNull();
  });

  it("validates URL syntax only when the policy asks", () => {
    for (const value of ["http://[", "http://%", "https://exa mple.com"]) {
      // Scheme policy alone does not parse; the navigation policy does.
      expect(sanitizeUrl(value, contentPolicy), value).toBe(value);
      expect(sanitizeUrl(value, navigationPolicy), value).toBeNull();
    }
    expect(sanitizeUrl("/admin/todos?x=1#y", navigationPolicy)).toBe("/admin/todos?x=1#y");
  });

  it("treats an empty allow-list as 'relative URLs only'", () => {
    expect(sanitizeUrl("/admin/todos", { allow: [] })).toBe("/admin/todos");
    expect(sanitizeUrl("https://example.com", { allow: [] })).toBeNull();
  });
});
