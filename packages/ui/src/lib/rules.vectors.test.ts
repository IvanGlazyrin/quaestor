import { describe, expect, it } from "vitest";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { validateValue } from "./rules";

interface RuleVectorContext {
  label?: string;
}

interface RuleVector {
  id: string;
  rules: string;
  value: unknown;
  valid: boolean;
  context?: RuleVectorContext;
}

interface RuleVectorFile {
  version: number;
  vectors: RuleVector[];
}

// One shared source of truth: every stack reads spec/rule-vectors.json.
const vectorsFile = JSON.parse(
  readFileSync(resolve(process.cwd(), "../../spec/rule-vectors.json"), "utf8"),
) as RuleVectorFile;

describe("shared rule vectors (spec/rule-vectors.json)", () => {
  it("loads the shared vector file", () => {
    expect(vectorsFile.version).toBe(1);
    expect(vectorsFile.vectors.length).toBeGreaterThan(0);
  });

  for (const vector of vectorsFile.vectors) {
    it(vector.id, () => {
      const message = validateValue(vector.value, vector.rules, vector.context?.label ?? "Field");
      expect(message === null, `${vector.rules} => ${message ?? "valid"}`).toBe(vector.valid);
    });
  }
});
