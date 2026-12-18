/** R16: validation messages must follow the active locale, not always Russian. */
import { describe, expect, it } from "vitest";
import { validateValue } from "./rules";
import { translate, type TranslationParams } from "./i18n";

const en = (key: string, params?: TranslationParams) => translate(key, params, undefined, "en");
const CYRILLIC = /[А-Яа-яЁё]/;

describe("validateValue i18n", () => {
  it("renders English messages without Cyrillic in the en locale", () => {
    const cases: Array<[unknown, string, RegExp]> = [
      ["", "required", /^Serial is required\.$/],
      [42, "email", /^Serial must be a valid email address\.$/],
      ["x".repeat(65), "max:64", /^Serial must not exceed 64\.$/],
      ["ab", "min:3", /^Serial must be at least 3\.$/],
      ["ab", "between:3,5", /^Serial must be between 3 and 5\.$/],
      ["ab", "size:3", /^Serial must be exactly 3\.$/],
      ["x", "in:a,b", /^Serial contains an invalid value\.$/],
      ["a", "not_in:a,b", /^Serial contains an invalid value\.$/],
      ["abc", "regex:/^\\d+$/", /^Serial has an invalid format\.$/],
      [123, "string", /^Serial must be a string\.$/],
      ["abc", "numeric", /^Serial must be a number\.$/],
      ["1.5", "integer", /^Serial must be an integer\.$/],
      ["maybe", "boolean", /^Serial must be a boolean\.$/],
      ["x", "array", /^Serial must be an array\.$/],
      ["nope", "url", /^Serial must be a valid URL\.$/],
      ["nope", "date", /^Serial must be a valid date\.$/],
    ];
    for (const [value, rules, expected] of cases) {
      const message = validateValue(value, rules, "Serial", en);
      expect(message, `${rules} -> ${message}`).toMatch(expected);
      expect(message, `${rules} leaked Cyrillic`).not.toMatch(CYRILLIC);
    }
  });

  it("keeps the Russian default and accepts overrides by canonical Russian source text", () => {
    expect(validateValue("", "required", "Serial")).toBe("Serial обязательно.");
    // The canonical template is the Russian source text: overrides keyed by it
    // keep working across locales.
    const t = (key: string, params?: TranslationParams) =>
      translate(key, params, { "{label} обязательно.": "{label} обязательно!" }, "en");
    expect(validateValue("", "required", "Serial", t)).toBe("Serial обязательно!");
  });
});
