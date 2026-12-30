import { describe, expect, it } from "vitest";
import { providerQuotaReset } from "./provider-quota-reset";

const now = new Date(2026, 11, 30, 10, 0, 0).getTime();
const at = (minutes: number) => new Date(now + minutes * 60_000).toISOString();

// @covers AC-AGENTS-CLAUDE-SESSION-LIMIT-001.14
describe("provider quota reset", () => {
  it.each([undefined, "", "not a date"])("treats %j as unknown", (value) => {
    expect(providerQuotaReset(value, now)).toEqual({ state: "unknown" });
  });

  it("reports a reset time that has been reached as passed", () => {
    expect(providerQuotaReset(at(0), now)).toEqual({ state: "passed" });
    expect(providerQuotaReset(at(-90), now)).toEqual({ state: "passed" });
  });

  it.each([
    [0.5, "1 min", true],
    [45, "45 min", true],
    [130, "2 hr 10 min", true],
    [180, "3 hr", true],
    [24 * 60 + 61, "1 day 1 hr", false],
    [3 * 24 * 60, "3 days", false],
  ])("describes a reset %s minutes away", (minutes, remaining, today) => {
    expect(providerQuotaReset(at(minutes), now)).toMatchObject({
      state: "upcoming",
      remaining,
      today,
    });
  });

  it("does not call a reset after midnight today", () => {
    expect(providerQuotaReset(at(15 * 60), now)).toMatchObject({ today: false });
  });
});
