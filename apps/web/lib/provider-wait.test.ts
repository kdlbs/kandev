import { describe, expect, it } from "vitest";
import { readProviderWait } from "./provider-wait";

const wait = { incarnation_id: "one", since: "2026-12-26T00:00:00Z", scope: "credential" };

describe("readProviderWait", () => {
  it.each([
    ["quota_limited", "2026-12-27T01:50:00Z", "quota"],
    ["rate_limited", "2026-12-27T01:50:00Z", "rate"],
    ["provider_overloaded", "2026-12-27T01:50:00Z", "unavailable"],
    ["account_blocked", undefined, "hold"],
  ])("maps %s", (code, reset_at, kind) => {
    const result = readProviderWait({
      fixed_profile_resource_wait: { ...wait, code, reset_at, provider_name: "Claude" },
    });
    expect(result).toMatchObject({ kind, providerName: "Claude" });
    expect(result?.resetAt?.toISOString()).toBe(reset_at?.replace("Z", ".000Z"));
  });

  it.each([
    ["no metadata", null],
    ["a cleared wait", { fixed_profile_resource_wait: null }],
    ["a record without a reason", { fixed_profile_resource_wait: wait }],
    [
      "an unreadable reset",
      { fixed_profile_resource_wait: { ...wait, code: "quota_limited", reset_at: "soon" } },
    ],
    [
      "a numeric reset",
      { fixed_profile_resource_wait: { ...wait, code: "quota_limited", reset_at: "0" } },
    ],
    [
      "an impossible reset date",
      {
        fixed_profile_resource_wait: {
          ...wait,
          code: "quota_limited",
          reset_at: "2026-02-30T00:00:00Z",
        },
      },
    ],
  ])("ignores %s", (_name, metadata) => {
    expect(readProviderWait(metadata)).toBeNull();
  });
});
