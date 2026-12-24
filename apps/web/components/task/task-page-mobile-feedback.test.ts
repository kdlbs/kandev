import { describe, expect, it } from "vitest";
import { selectTaskStatusSummary } from "@/lib/task-status-summary";
import type { TaskStatusSummary } from "@/lib/types/task-status-summary";
import {
  resolveTaskPageBootstrapRecoveryError,
  shouldReservePageLevelMobileFeedbackOffset,
  shouldShowTaskPageBootstrapRecoveryCard,
} from "./task-page-content-helpers";

function pageFeedbackParams(
  overrides: Partial<Parameters<typeof shouldReservePageLevelMobileFeedbackOffset>[0]> = {},
) {
  return {
    isMobile: true,
    hasTaskMoveError: false,
    hasEnsureSessionError: false,
    hasBootstrapRecoveryError: false,
    hasBootstrapRecoveryCard: false,
    hasTaskReadRecovery: false,
    hasResumptionError: false,
    hasResumptionNotice: false,
    hasStatusUnavailable: false,
    ...overrides,
  };
}

describe("shouldReservePageLevelMobileFeedbackOffset", () => {
  it("reserves space for a phone ensure failure without a task summary error", () => {
    expect(
      shouldReservePageLevelMobileFeedbackOffset(
        pageFeedbackParams({ hasEnsureSessionError: true }),
      ),
    ).toBe(true);
  });

  it("reserves space for page-level status-unavailable feedback", () => {
    expect(
      shouldReservePageLevelMobileFeedbackOffset(
        pageFeedbackParams({ hasSpriteFeedback: true, hasComposerRecoveryOwner: true }),
      ),
    ).toBe(true);
    expect(
      shouldReservePageLevelMobileFeedbackOffset(
        pageFeedbackParams({ hasStatusUnavailable: true }),
      ),
    ).toBe(true);
  });

  it("reserves space for a task move error", () => {
    expect(
      shouldReservePageLevelMobileFeedbackOffset(pageFeedbackParams({ hasTaskMoveError: true })),
    ).toBe(true);
    expect(
      shouldReservePageLevelMobileFeedbackOffset(pageFeedbackParams({ hasTaskReadRecovery: true })),
    ).toBe(true);
    expect(
      shouldReservePageLevelMobileFeedbackOffset({
        ...pageFeedbackParams({ hasTaskReadRecovery: true }),
        isMobile: false,
      }),
    ).toBe(false);
  });

  it("reserves space for a resumption error or notice", () => {
    expect(
      shouldReservePageLevelMobileFeedbackOffset(pageFeedbackParams({ hasResumptionError: true })),
    ).toBe(true);
    expect(
      shouldReservePageLevelMobileFeedbackOffset(pageFeedbackParams({ hasResumptionNotice: true })),
    ).toBe(true);
  });

  it("reserves space for a visible bootstrap recovery card", () => {
    expect(
      shouldReservePageLevelMobileFeedbackOffset(
        pageFeedbackParams({
          hasBootstrapRecoveryError: true,
          hasBootstrapRecoveryCard: true,
        }),
      ),
    ).toBe(true);
  });
});

describe("bootstrap recovery phone clearance", () => {
  it("reserves space for the visible fresh Sprite setup card before a session is attached", () => {
    expect(
      shouldReservePageLevelMobileFeedbackOffset(
        pageFeedbackParams({
          hasBootstrapRecoveryError: true,
          hasBootstrapRecoveryCard: shouldShowTaskPageBootstrapRecoveryCard(
            {
              scope: "session",
              session_id: "session-1",
              stamp: "bootstrap-failed",
              occurred_at: "2026-09-28T10:00:00Z",
              phase: "bootstrap",
              preview: "The session failed to start",
              causes: [
                {
                  operation: "start",
                  code: "unknown",
                  reason: "sprite_controller_digest_mismatch",
                },
              ],
            },
            "session-1",
            false,
          ),
        }),
      ),
    ).toBe(true);
  });

  it("does not reserve page space for a bootstrap error without a visible recovery card", () => {
    expect(
      shouldReservePageLevelMobileFeedbackOffset(
        pageFeedbackParams({ hasBootstrapRecoveryError: true, hasBootstrapRecoveryCard: false }),
      ),
    ).toBe(false);
  });

  it("uses the same live bootstrap status for recovery feedback and phone clearance", () => {
    const activeError: NonNullable<TaskStatusSummary["active_error"]> = {
      scope: "session",
      session_id: "session-1",
      stamp: "bootstrap-failed",
      occurred_at: "2026-09-28T10:00:00Z",
      preview: "The session failed to start",
      phase: "bootstrap",
    };
    const staleDetail: TaskStatusSummary = {
      revision: 1,
      updated_at: "2026-09-28T09:00:00Z",
      active_error: null,
    };
    const liveSummary: TaskStatusSummary = {
      revision: 2,
      updated_at: "2026-09-28T10:00:00Z",
      active_error: activeError,
    };
    const latestSummary = selectTaskStatusSummary(staleDetail, [liveSummary]);
    const bootstrapError = resolveTaskPageBootstrapRecoveryError(latestSummary, "session-1", null);

    expect(bootstrapError).toEqual(activeError);
    expect(
      shouldReservePageLevelMobileFeedbackOffset(
        pageFeedbackParams({
          hasBootstrapRecoveryError: bootstrapError !== null,
          hasBootstrapRecoveryCard: shouldShowTaskPageBootstrapRecoveryCard(
            bootstrapError,
            "session-1",
            true,
          ),
        }),
      ),
    ).toBe(true);
  });

  it("leaves shared task-summary errors and ordinary pages to their existing owners", () => {
    expect(shouldReservePageLevelMobileFeedbackOffset(pageFeedbackParams())).toBe(false);
    expect(
      shouldReservePageLevelMobileFeedbackOffset({
        ...pageFeedbackParams({ hasEnsureSessionError: true, hasStatusUnavailable: true }),
        isMobile: false,
      }),
    ).toBe(false);
  });
});

it("does not reserve a second phone header region for composer-owned automatic feedback", () => {
  expect(
    shouldReservePageLevelMobileFeedbackOffset(
      pageFeedbackParams({
        hasResumptionError: true,
        hasComposerRecoveryOwner: true,
      }),
    ),
  ).toBe(false);
  expect(
    shouldReservePageLevelMobileFeedbackOffset(
      pageFeedbackParams({
        hasResumptionError: true,
        hasComposerRecoveryOwner: true,
        hasTaskMoveError: true,
      }),
    ),
  ).toBe(true);
});
