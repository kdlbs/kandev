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

  it("assigns each available color once and leaves overflow for Other", () => {
    const keys = Array.from({ length: 10 }, (_, index) => `model-${index}`);
    const colors = assignUsageEntryColors(keys);

    expect(new Set(colors.values()).size).toBe(8);
    expect(colors.get("model-7")).toBe(7);
    expect(colors.has("model-8")).toBe(true);
    expect(colors.has("model-9")).toBe(true);
    expect(assignUsageEntryColors(["model-9"], colors).get("model-9")).toBe(colors.get("model-9"));
  });
});
