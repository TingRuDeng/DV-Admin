import { describe, expect, it } from "vitest";
import { hasFilterValue } from "@/utils/filter-value";

describe("hasFilterValue", () => {
  it("treats numeric zero and boolean false as selected values", () => {
    expect(hasFilterValue(0)).toBe(true);
    expect(hasFilterValue(false)).toBe(true);
  });

  it("treats non-empty values as selected values", () => {
    expect(hasFilterValue(1)).toBe(true);
    expect(hasFilterValue("正常")).toBe(true);
    expect(hasFilterValue([])).toBe(true);
  });

  it("treats undefined, null and empty string as unselected values", () => {
    expect(hasFilterValue(undefined)).toBe(false);
    expect(hasFilterValue(null)).toBe(false);
    expect(hasFilterValue("")).toBe(false);
  });
});
