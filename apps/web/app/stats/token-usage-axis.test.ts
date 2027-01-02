import { describe, expect, it } from "vitest";
import { formatUsageAxisTick, usageAxisTicks } from "./token-usage-axis";

describe("usageAxisTicks", () => {
  it.each([
    ["309700", ["0", "200000", "400000"]],
    ["3", ["0", "1", "2", "3"]],
    ["0", ["0"]],
    ["9007199254740993", ["0", "5000000000000000", "10000000000000000"]],
  ])("covers %s with round steps", (max, ticks) => {
    expect(usageAxisTicks(BigInt(max)).map(String)).toEqual(ticks);
  });

  it("labels whole, fractional and large costs", () => {
    expect(formatUsageAxisTick(BigInt(200_000), "cost", "USD")).toBe("$20");
    expect(formatUsageAxisTick(BigInt(5), "cost", "USD")).toBe("$0.0005");
    expect(formatUsageAxisTick(BigInt(200_000_000), "cost", "USD")).toBe("$20K");
  });
});
