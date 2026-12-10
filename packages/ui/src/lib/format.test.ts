import { describe, it, expect } from "vitest";
import { formatCellValue } from "./format";

describe("formatCellValue locale", () => {
  it("localizes booleans", () => {
    expect(formatCellValue(true, "boolean")).toBe("Да");
    expect(formatCellValue(false, "boolean", undefined, undefined, "ru")).toBe("Нет");
    expect(formatCellValue(true, "boolean", undefined, undefined, "en")).toBe("Yes");
    expect(formatCellValue(false, "switch", undefined, undefined, "en-US")).toBe("No");
  });

  it("localizes month names in PHP-style formats", () => {
    expect(formatCellValue("2024-12-10", "date", "j F Y", undefined, "ru")).toBe("10 декабря 2024");
    expect(formatCellValue("2024-12-10", "date", "j F Y", undefined, "en")).toBe("10 December 2024");
  });

  it("localizes relative time", () => {
    const fiveMinutesAgo = new Date(Date.now() - 5 * 60 * 1000);
    expect(formatCellValue(fiveMinutesAgo, "timetense", undefined, undefined, "ru")).toContain("назад");
    expect(formatCellValue(fiveMinutesAgo, "timetense", undefined, undefined, "en")).toContain("ago");
  });

  it("keeps the existing fallback for empty values", () => {
    expect(formatCellValue(null)).toBe("—");
    expect(formatCellValue("", "text")).toBe("—");
  });
});
