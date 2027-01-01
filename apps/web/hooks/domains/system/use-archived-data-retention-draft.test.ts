import { describe, expect, it } from "vitest";
import type { ArchivedDataPolicy } from "@/lib/types/archived-data-retention";
import { needsArchivedBackupReview, validArchivedDays } from "./use-archived-data-retention-draft";

function policy(snapshots: [boolean, number], messages: [boolean, number]): ArchivedDataPolicy {
  return {
    cleanup_snapshots: { enabled: snapshots[0], age: { days: snapshots[1] } },
    message_metadata: { enabled: messages[0], age: { days: messages[1] } },
    revision: 1,
  };
}

describe("needsArchivedBackupReview", () => {
  it("needs no choice while every target is off", () => {
    expect(
      needsArchivedBackupReview(
        policy([false, 7], [false, 14]),
        policy([true, 7], [false, 14]),
        true,
      ),
    ).toBe(false);
  });
  it("needs a choice to enable a target, even when another is armed", () => {
    const saved = policy([true, 7], [false, 14]);
    expect(needsArchivedBackupReview(policy([true, 7], [true, 14]), saved, true)).toBe(true);
  });
  it("needs a choice to shorten an enabled window but not to lengthen it", () => {
    const saved = policy([true, 7], [false, 14]);
    expect(needsArchivedBackupReview(policy([true, 3], [false, 14]), saved, true)).toBe(true);
    expect(needsArchivedBackupReview(policy([true, 30], [false, 14]), saved, true)).toBe(false);
  });
  it("needs a choice for any enabled target while the policy is not armed", () => {
    const saved = policy([true, 7], [false, 14]);
    expect(needsArchivedBackupReview(saved, saved, false)).toBe(true);
  });
});

describe("validArchivedDays", () => {
  it("accepts whole days from 1 to 3650", () => {
    expect(validArchivedDays({ days: 1 })).toBe(true);
    expect(validArchivedDays({ days: 3650 })).toBe(true);
    expect(validArchivedDays({ days: 0 })).toBe(false);
    expect(validArchivedDays({ days: 1.5 })).toBe(false);
    expect(validArchivedDays({ days: 3651 })).toBe(false);
  });
});
