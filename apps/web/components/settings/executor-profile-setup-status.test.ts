import { describe, expect, it } from "vitest";
import { executorProfileSetupStatus } from "./executor-profile-setup-status";
import type { EnvironmentSetupSnapshot } from "@/lib/api/domains/environment-setup-api";

const snapshot = (patch: Partial<EnvironmentSetupSnapshot> = {}) =>
  ({
    eligible: true,
    executor_profile_id: "profile-1",
    agent_results: [],
    history_count: 0,
    ...patch,
  }) as EnvironmentSetupSnapshot;

describe("executorProfileSetupStatus", () => {
  it("does not show an unknown status as ready", () => {
    expect(
      executorProfileSetupStatus(false, snapshot({ active_revision: { id: "rev" } as never })),
    ).toBeNull();
    expect(executorProfileSetupStatus(true, null)).toBeNull();
    expect(executorProfileSetupStatus(true, snapshot())).toBeNull();
  });

  it("shows the known preparation states", () => {
    expect(
      executorProfileSetupStatus(
        true,
        snapshot({
          latest_run: { id: "run", status: "failed", created_at: "2026-01-01" } as never,
        }),
      ),
    ).toBe("needs-attention");
    expect(
      executorProfileSetupStatus(
        true,
        snapshot({ active_run: { id: "run", status: "active" } as never }),
      ),
    ).toBe("setting-up");
    expect(
      executorProfileSetupStatus(true, snapshot({ active_revision: { id: "revision" } as never })),
    ).toBe("set-up");
  });
});
