import { describe, expect, it } from "vitest";
import { readProviderWait } from "@/lib/provider-wait";
import type { TaskSession } from "@/lib/types/http";
import { mergeTaskSession } from "./session-merge";

const waiting = {
  id: "session-1",
  task_id: "task-1",
  state: "WAITING_FOR_INPUT",
  metadata: {
    plan: "keep",
    fixed_profile_resource_wait: {
      incarnation_id: "one",
      scope: "credential",
      code: "quota_limited",
      reset_at: "2026-12-27T01:50:00Z",
    },
  },
} as unknown as TaskSession;

describe("mergeTaskSession provider wait", () => {
  it("clears a wait stored as null and keeps unrelated metadata", () => {
    const merged = mergeTaskSession(waiting, {
      ...waiting,
      metadata: { fixed_profile_resource_wait: null },
    });

    expect(readProviderWait(merged.metadata)).toBeNull();
    expect(merged.metadata?.plan).toBe("keep");
  });
});
