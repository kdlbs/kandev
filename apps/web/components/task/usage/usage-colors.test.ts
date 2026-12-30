import { describe, expect, it } from "vitest";
import { NEUTRAL_USAGE_COLOR, stepColors, USAGE_COLORS } from "./usage-colors";

describe("step colors", () => {
  it("gives every slot once, then neutral, and keeps shared-label steps neutral", () => {
    const steps = Array.from({ length: USAGE_COLORS.length + 2 }, (_, index) => ({
      key: `step-${index}`,
      other: index === 1,
    }));
    const colors = [...stepColors(steps).values()];

    expect(colors[0]).toBe(USAGE_COLORS[0]);
    expect(colors[1]).toBe(NEUTRAL_USAGE_COLOR);
    expect(colors.slice(-2)).toEqual([NEUTRAL_USAGE_COLOR, NEUTRAL_USAGE_COLOR]);
    const slots = colors.filter((color) => color !== NEUTRAL_USAGE_COLOR);
    expect(new Set(slots).size).toBe(slots.length);
  });
});
