import { afterEach, describe, expect, it } from "vitest";
import { jsonHeaders, jsonMutationHeaders, xsrfHeaders } from "./http";

function clearCookies() {
  for (const part of document.cookie.split(";")) {
    const name = part.split("=")[0]?.trim();
    if (name) document.cookie = `${name}=; expires=Thu, 01 Jan 1970 00:00:00 GMT; path=/`;
  }
}

describe("xsrfHeaders", () => {
  afterEach(clearCookies);

  it("always marks raw fetch mutations as XMLHttpRequest", () => {
    expect(xsrfHeaders()).toEqual({ "X-Requested-With": "XMLHttpRequest" });
  });

  it("echoes a URL-decoded XSRF-TOKEN cookie", () => {
    document.cookie = "XSRF-TOKEN=abc%3D123; path=/";
    expect(xsrfHeaders()).toEqual({
      "X-Requested-With": "XMLHttpRequest",
      "X-XSRF-TOKEN": "abc=123",
    });
  });

  it("ignores unrelated cookies and reads the token at call time", () => {
    document.cookie = "session=secret; path=/";
    expect(xsrfHeaders()).not.toHaveProperty("X-XSRF-TOKEN");
    document.cookie = "XSRF-TOKEN=late; path=/";
    expect(xsrfHeaders()["X-XSRF-TOKEN"]).toBe("late");
  });

  it("keeps a malformed token usable instead of throwing", () => {
    document.cookie = "XSRF-TOKEN=%; path=/";
    expect(xsrfHeaders()["X-XSRF-TOKEN"]).toBe("%");
  });

  it("does not mutate the shared JSON headers", () => {
    document.cookie = "XSRF-TOKEN=token; path=/";
    xsrfHeaders();
    expect(jsonHeaders).toEqual({ "Content-Type": "application/json" });
  });
});

describe("jsonMutationHeaders", () => {
  afterEach(clearCookies);

  it("combines the JSON content type with the XSRF mutation headers", () => {
    document.cookie = "XSRF-TOKEN=t%3D1; path=/";
    expect(jsonMutationHeaders()).toEqual({
      "Content-Type": "application/json",
      "X-Requested-With": "XMLHttpRequest",
      "X-XSRF-TOKEN": "t=1",
    });
  });
});
