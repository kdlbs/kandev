import { describe, expect, it } from "vitest";
import { assignUsageEntryColors } from "./usage-entry-colors";

describe("assignUsageEntryColors", () => {
  it("keeps existing entries in their original slots when order or filters change", () => {
    const initial = assignUsageEntryColors(["model-a", "model-b", "model-c"]);
    const filtered = assignUsageEntryColors(["model-c", "model-a"], initial);

    expect(filtered.get("model-a")).toBe(initial.get("model-a"));
    expect(filtered.get("model-c")).toBe(initial.get("model-c"));
    expect(filtered.get("model-b")).toBe(initial.get("model-b"));
  });

  it("assigns each available color once and gives every overflow entry the neutral slot", () => {
    const keys = Array.from({ length: 10 }, (_, index) => `model-${index}`);
    const colors = assignUsageEntryColors(keys);

    expect(keys.slice(0, 8).map((key) => colors.get(key))).toEqual([0, 1, 2, 3, 4, 5, 6, 7]);
    expect(colors.get("model-8")).toBe(8);
    expect(colors.get("model-9")).toBe(8);
    expect(assignUsageEntryColors(["model-9"], colors).get("model-9")).toBe(colors.get("model-9"));
  });
});
