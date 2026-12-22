import { describe, expect, it } from "vitest";
import type { DynamicAgentCandidate, DynamicAgentSelection } from "@/lib/types/agent-profile";
import { agentProfileId } from "@/lib/types/ids";
import {
  moveTierCandidate,
  removeTierCandidate,
  tierNumbers,
  toggleTierJoin,
} from "./ordered-dynamic-tiers";

function makeCandidate(
  id: string,
  position: number,
  selection?: DynamicAgentSelection,
): DynamicAgentCandidate {
  return {
    position,
    executionProfileId: agentProfileId(id),
    enabled: true,
    policies: {
      version: 1,
      selection,
      transient: {
        retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 5 },
        waitForReset: { enabled: false, maxWaitSeconds: 60 },
        onExhausted: "skip",
      },
      hard: {
        retry: { enabled: false, maxRetries: 0, initialIntervalSeconds: 5 },
        waitForReset: { enabled: false, maxWaitSeconds: 60 },
        onExhausted: "skip",
      },
      unclassified: { enabled: false, consecutiveFailureThreshold: 3 },
    },
  };
}

describe("ordered-dynamic-tiers", () => {
  it("computes tier numbers from adjacent join_previous flags", () => {
    const rows = [
      makeCandidate("a", 0, { tier: { mode: "round_robin", on_failure: "same_tier_next" } }),
      makeCandidate("b", 1, { join_previous: true }),
      makeCandidate("c", 2, { tier: { mode: "pace", on_failure: "next_tier" } }),
      makeCandidate("d", 3, { join_previous: true }),
    ];

    expect(tierNumbers(rows)).toEqual([1, 1, 2, 2]);
  });

  it("keeps distinct rows and tier policies when a profile ID occurs more than once", () => {
    const rows = [
      makeCandidate("a", 0, { tier: { mode: "pace", on_failure: "next_tier" } }),
      makeCandidate("b", 1, { tier: { mode: "round_robin", on_failure: "same_tier_next" } }),
      makeCandidate("a", 2, { join_previous: true }),
    ];

    expect(tierNumbers(rows)).toEqual([1, 2, 2]);
    const moved = moveTierCandidate(rows, 2, -1);
    expect(tierNumbers(moved)).toEqual([1, 2, 2]);
    expect(moved.map((row) => row.policies.selection?.tier?.mode)).toEqual([
      "pace",
      "round_robin",
      undefined,
    ]);
  });

  it("joins and splits tiers while preserving opaque metadata and tier ownership", () => {
    const rows = [
      makeCandidate("a", 0, {
        tier: { mode: "round_robin", on_failure: "same_tier_next" },
        model: { cost: "low" },
      }),
      makeCandidate("b", 1, {
        tier: { mode: "pace", on_failure: "next_tier" },
        model: { cost: "high" },
      }),
    ];

    const joined = toggleTierJoin(rows, 1);
    expect(tierNumbers(joined)).toEqual([1, 1]);
    expect(joined[1].policies.selection?.join_previous).toBe(true);
    expect(joined[1].policies.selection?.tier).toBeUndefined();
    expect(joined[1].policies.selection?.model).toEqual({ cost: "high" });

    const split = toggleTierJoin(joined, 1);
    expect(tierNumbers(split)).toEqual([1, 2]);
    expect(split[1].policies.selection?.join_previous).toBe(false);
    expect(split[1].policies.selection?.tier).toEqual({
      mode: "round_robin",
      on_failure: "same_tier_next",
    });
    expect(split[1].policies.selection?.model).toEqual({ cost: "high" });
  });

  it("promotes the next member to tier head when removing a tier head", () => {
    const rows = [
      makeCandidate("a", 0, { tier: { mode: "pace", on_failure: "next_tier" } }),
      makeCandidate("b", 1, { join_previous: true }),
      makeCandidate("c", 2, { join_previous: true }),
    ];

    const updated = removeTierCandidate(rows, 0);
    expect(updated.map((r) => r.executionProfileId)).toEqual(["b", "c"]);
    expect(updated.map((r) => r.position)).toEqual([0, 1]);
    expect(tierNumbers(updated)).toEqual([1, 1]);
    expect(updated[0].policies.selection?.join_previous).toBe(false);
    expect(updated[0].policies.selection?.tier).toEqual({
      mode: "pace",
      on_failure: "next_tier",
    });
    expect(updated[1].policies.selection?.join_previous).toBe(true);
    expect(updated[1].policies.selection?.tier).toBeUndefined();
  });

  it("updates tier ownership when moving a candidate across tier boundaries", () => {
    const rows = [
      makeCandidate("a", 0, { tier: { mode: "round_robin", on_failure: "same_tier_next" } }),
      makeCandidate("b", 1, { join_previous: true }),
      makeCandidate("c", 2, { tier: { mode: "order", on_failure: "next_tier" } }),
    ];

    const moved = moveTierCandidate(rows, 2, -1);
    expect(moved.map((r) => r.executionProfileId)).toEqual(["a", "c", "b"]);
    expect(moved.map((r) => r.position)).toEqual([0, 1, 2]);
    expect(tierNumbers(moved)).toEqual([1, 2, 3]);
    expect(moved[2].policies.selection?.join_previous).toBe(false);
    expect(moved[2].policies.selection?.tier).toEqual({
      mode: "round_robin",
      on_failure: "same_tier_next",
    });
  });
});
