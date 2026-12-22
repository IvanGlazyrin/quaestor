import { describe, expect, it } from "vitest";
import { actionUrlFor, parseRequestData } from "./request-action";

describe("actionUrlFor", () => {
  it("maps an edit page to the record action endpoint", () => {
    expect(actionUrlFor("/admin/todos/7/edit", "onSave")).toBe("/admin/todos/7/actions/onSave");
  });

  it("works with a custom admin base", () => {
    expect(actionUrlFor("/backend/farm-devices/42/edit/", "onCheckDevice")).toBe(
      "/backend/farm-devices/42/actions/onCheckDevice",
    );
  });

  it("has no endpoint on a preview page (its form is read-only)", () => {
    expect(actionUrlFor("/backend/farm-devices/42/preview", "onCheckDevice")).toBeNull();
  });

  it("encodes the handler name", () => {
    expect(actionUrlFor("/admin/todos/7/edit", "on save")).toBe("/admin/todos/7/actions/on%20save");
  });

  it("has no endpoint outside a record page", () => {
    expect(actionUrlFor("/admin/todos", "onSave")).toBeNull();
    expect(actionUrlFor("/admin/todos/create", "onSave")).toBeNull();
    expect(actionUrlFor("/admin/todos/7", "onSave")).toBeNull();
    expect(actionUrlFor("/admin/todos/7/actions/onSave", "onSave")).toBeNull();
    expect(actionUrlFor("/", "onSave")).toBeNull();
  });
});

describe("parseRequestData", () => {
  it("returns an empty object for missing data", () => {
    expect(parseRequestData(undefined)).toEqual({});
    expect(parseRequestData("")).toEqual({});
  });

  it("passes an object through", () => {
    expect(parseRequestData({ id: 1, force: true })).toEqual({ id: 1, force: true });
  });

  it("parses October's key: value pairs with primitive coercion", () => {
    expect(parseRequestData("serial: SN-1, count: 3, force: true, empty: x")).toEqual({
      serial: "SN-1",
      count: 3,
      force: true,
      empty: "x",
    });
  });

  it("parses a JSON object string", () => {
    expect(parseRequestData('{"ids":[1,2],"mode":"fast"}')).toEqual({ ids: [1, 2], mode: "fast" });
  });

  it("keeps non-object input inert", () => {
    expect(parseRequestData("[1,2]")).toEqual({});
    expect(parseRequestData(42)).toEqual({});
  });

  it("keeps broken JSON inert instead of leaking garbage keys", () => {
    // The pair parser used to turn this into {"ids": "[1,2"}.
    expect(parseRequestData('{"ids": [1,2]')).toEqual({});
    expect(parseRequestData("{broken")).toEqual({});
    expect(parseRequestData("[1,2")).toEqual({});
  });
});
