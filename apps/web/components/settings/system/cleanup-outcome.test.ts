import { describe, expect, it } from "vitest";
import type { CleanupRunView } from "@/lib/types/database-cleanup";
import { cleanupOutcomeLine } from "./cleanup-outcome";

const GIB = 1024 ** 3;
const PREFIX = "system:databaseCleanup.outcome.";

function run(overrides: Partial<CleanupRunView>): CleanupRunView {
  return { id: "run-1", state: "succeeded", phase: "finalizing", ...overrides };
}

const removed = { applied_rows: 10, removed_bytes: 5 * GIB };
const verified = { choice: "backup", state: "verified", verified: true };

// @covers AC-SYSTEM-PAGE-DATABASE-CLEANUP-006.3
describe("cleanupOutcomeLine", () => {
  it.each([
    [
      "failed backup",
      { state: "failed", phase: "backup_failed", error: "backup_failed" },
      ["backupFailed", "warning", "retry"],
    ],
    [
      "no space for a backup",
      { state: "failed", phase: "backup_failed", error: "insufficient_space" },
      ["backupNoSpace", "warning", "retry"],
    ],
    ["success", { ...removed }, ["removed", "success", null]],
    [
      "success with missing history",
      { ...removed, backup: { ...verified, unavailable_turns: 1 } },
      ["removedMissingHistory", "success", null],
    ],
    [
      "shrink without space",
      {
        state: "partial",
        phase: "shrink_failed",
        ...removed,
        cleanup: { state: "succeeded" },
        shrink: { state: "failed", requested: true, error: "insufficient_space" },
      },
      ["shrinkNoSpace", "warning", "retry_shrink"],
    ],
    [
      "failed cleanup after removing rows",
      { state: "failed", phase: "cleanup_failed", ...removed, cleanup: { state: "failed" } },
      ["stopped", "warning", "retry"],
    ],
    [
      "failed cleanup before removing rows",
      { state: "failed", phase: "cleanup_failed", cleanup: { state: "failed" } },
      ["cleanupFailed", "warning", "retry"],
    ],
    ["cancelled untouched", { state: "cancelled" }, ["cancelled", "warning", "retry"]],
    [
      "cancelled after removing rows",
      { state: "cancelled", ...removed },
      ["stopped", "warning", "retry"],
    ],
  ])("names the effect of a %s", (_name, overrides, [key, tone, action]) => {
    const line = cleanupOutcomeLine(run(overrides as Partial<CleanupRunView>));
    expect([line.key, line.tone, line.action]).toEqual([PREFIX + key, tone, action]);
  });

  it("reports the file size only after a successful shrink", () => {
    const line = cleanupOutcomeLine(
      run({
        ...removed,
        shrink: { state: "succeeded", requested: true, size_after: 28 * GIB },
      }),
    );
    expect(line.key).toBe(`${PREFIX}removedShrunk`);
    expect(line.values).toEqual({ size: "5.0 GB", after: "28.0 GB" });
  });

  it("numbers the running steps from the choices made", () => {
    const backingUp = cleanupOutcomeLine(
      run({ state: "running", phase: "backing_up", backup: { ...verified, state: "pending" } }),
    );
    expect(backingUp).toMatchObject({ action: "cancel", step: { current: 1, total: 2 } });
    const shrinking = cleanupOutcomeLine(
      run({
        state: "running",
        phase: "shrinking",
        backup: { choice: "skip", state: "skipped", verified: false },
        shrink: { state: "running", requested: true },
      }),
    );
    expect(shrinking).toMatchObject({ action: null, step: { current: 2, total: 2 } });
  });
});
