import { describe, expect, it } from "vitest";
import { widgetRegistry } from "./widget-registry";
import "./register-builtins";

describe("October CMS widgets", () => {
  it("registers October aliases and added widgets", () => {
    const names = widgetRegistry.list();
    for (const name of [
      "dropdown",
      "section",
      "partial",
      "datepicker",
      "checkboxlist",
      "balloon-selector",
      "hint",
      "html",
      "button",
      "url",
      "attach",
      "attachOne",
      "attachMany",
      "media",
      "markup",
    ]) {
      expect(names).toContain(name);
    }
  });
});
