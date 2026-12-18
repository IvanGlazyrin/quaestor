import { describe, it, expect } from "vitest";
import {
  Button,
  Input,
  Field,
  FieldLabel,
  FieldError,
  buttonVariants,
  cn,
  emptyListQuery,
  columnRendererRegistry,
  widgetRegistry,
} from "./index";

describe("@quaestor/ui public API", () => {
  it("exports the UI primitives custom widgets need", () => {
    expect(Button).toBeTypeOf("function");
    expect(Input).toBeTypeOf("function");
    expect(Field).toBeTypeOf("function");
    expect(FieldLabel).toBeTypeOf("function");
    expect(FieldError).toBeTypeOf("function");
    expect(buttonVariants).toBeTypeOf("function");
    // The falsy middle argument is the point: cn() must drop it.
    // eslint-disable-next-line no-constant-binary-expression -- intentional falsy input under test
    expect(cn("a", false && "b", "c")).toBe("a c");
  });

  it("exports registries and spec runtime helpers", () => {
    expect(columnRendererRegistry.list()).toEqual(expect.any(Array));
    expect(widgetRegistry.list()).toEqual(expect.any(Array));
    expect(emptyListQuery(10)).toEqual({ page: 1, perPage: 10, filters: {} });
  });
});
