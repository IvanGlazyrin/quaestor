import { describe, it, expect } from "vitest";
import { parseRules, validateValue, isRequired, hasRule } from "./rules";

describe("parseRules", () => {
  it("splits pipe-separated rules", () => {
    expect(parseRules("required|max:64")).toEqual([
      { name: "required", params: [] },
      { name: "max", params: ["64"] },
    ]);
  });

  it("keeps comma params inside quotes intact", () => {
    expect(parseRules('in:"a,b",c')).toEqual([{ name: "in", params: ["a,b", "c"] }]);
  });

  it("captures regex as a single param", () => {
    expect(parseRules("regex:/^a,b$/i")).toEqual([{ name: "regex", params: ["/^a,b$/i"] }]);
  });

  it("returns empty for undefined", () => {
    expect(parseRules(undefined)).toEqual([]);
  });
});

describe("validateValue", () => {
  it("flags required empty", () => {
    expect(validateValue("", "required", "Serial")).toMatch(/обязательно/);
    expect(validateValue(null, "required", "Serial")).toMatch(/обязательно/);
  });

  it("passes optional empty", () => {
    expect(validateValue("", "max:64")).toBeNull();
    expect(validateValue(null, "nullable|email")).toBeNull();
  });

  it("enforces max length", () => {
    expect(validateValue("a".repeat(65), "max:64")).toMatch(/64/);
    expect(validateValue("a".repeat(64), "max:64")).toBeNull();
  });

  it("enforces numeric + integer", () => {
    expect(validateValue("abc", "numeric")).not.toBeNull();
    expect(validateValue("1.5", "integer")).not.toBeNull();
    expect(validateValue("1.5", "numeric")).toBeNull();
    expect(validateValue(3, "integer")).toBeNull();
  });

  it("enforces email", () => {
    expect(validateValue("nope", "email")).not.toBeNull();
    expect(validateValue("a@b.co", "email")).toBeNull();
  });

  it("enforces in / not_in", () => {
    expect(validateValue("x", "in:a,b,c")).not.toBeNull();
    expect(validateValue("a", "in:a,b,c")).toBeNull();
    expect(validateValue("a", "not_in:a,b")).not.toBeNull();
  });

  it("enforces regex", () => {
    expect(validateValue("abc", "regex:/^[a-z]+$/")).toBeNull();
    expect(validateValue("ABC", "regex:/^[a-z]+$/")).not.toBeNull();
  });

  it("treats unique and exists as a server-only no-op", () => {
    expect(validateValue("taken@example.com", "unique:users,email")).toBeNull();
    expect(validateValue("42", "exists:users,id")).toBeNull();
  });

  it("combines rules and short-circuits required", () => {
    expect(validateValue("", "required|email")).toMatch(/обязательно/);
    expect(validateValue("x", "required|email")).not.toBeNull();
  });
});

describe("helpers", () => {
  it("isRequired / hasRule", () => {
    expect(isRequired("required|max:5")).toBe(true);
    expect(isRequired("max:5")).toBe(false);
    expect(hasRule("nullable|email", "nullable")).toBe(true);
  });
});
