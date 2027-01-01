import { describe, expect, it } from "vitest";
import { automaticHandoffTextKey, readAutomaticHandoff } from "./automatic-handoff";

const record = {
  outcome: "switched",
  failure_code: "quota_limited",
  from_name: "Claude",
  to_name: "Codex",
};

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.7
describe("automatic handoff record", () => {
  it("reads a complete record", () => {
    expect(readAutomaticHandoff({ automatic_handoff: record })).toEqual({
      outcome: "switched",
      failureCode: "quota_limited",
      from: "Claude",
      to: "Codex",
    });
  });

  it.each([
    undefined,
    null,
    {},
    { automatic_handoff: null },
    { automatic_handoff: "switched" },
    { automatic_handoff: { ...record, outcome: "stopped" } },
    { automatic_handoff: { ...record, from_name: " " } },
    { automatic_handoff: { ...record, to_name: 3 } },
    { automatic_handoff: { ...record, failure_code: undefined } },
  ])("rejects missing or invalid data: %j", (metadata) => {
    expect(readAutomaticHandoff(metadata)).toBeNull();
  });

  it.each([
    ["quota_limited", "switched", "chat:handoffQuotaSwitched"],
    ["quota_limited", "retried", "chat:handoffQuotaRetried"],
    ["rate_limited", "switched", "chat:handoffRateSwitched"],
    ["rate_limited", "retried", "chat:handoffRateRetried"],
    ["provider_overloaded", "switched", "chat:handoffUnavailableSwitched"],
    ["a_future_code", "retried", "chat:handoffUnavailableRetried"],
  ])("selects the sentence for %s and %s", (failureCode, outcome, key) => {
    const handoff = readAutomaticHandoff({
      automatic_handoff: { ...record, failure_code: failureCode, outcome },
    });
    expect(automaticHandoffTextKey(handoff!)).toBe(key);
  });
});
