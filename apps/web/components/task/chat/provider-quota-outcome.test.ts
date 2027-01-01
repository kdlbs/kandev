import { describe, expect, it } from "vitest";
import type { TFunction } from "i18next";
import type { SessionRecoveryActions } from "@/hooks/domains/session/use-session-recovery-actions";
import { recoveryAttemptOutcome } from "./provider-quota-outcome";

const t = ((key: string) => key) as unknown as TFunction;
const COULD_NOT_RESUME = "task:startupRecoveryFailed";
const refused = new Error("refused");
const failure = (operation: string, causes: { code: string }[] = []) => ({
  recoveryError: refused,
  manualRecoveryFailure: { operation, causes },
});
const guard = (reason?: string, retryable = true) => ({
  ...failure("resume"),
  guardDetails: { retryable, reason },
});

describe("recoveryAttemptOutcome", () => {
  it("is empty before an attempt", () => {
    expect(recoveryAttemptOutcome({} as SessionRecoveryActions, t)).toBeNull();
  });

  it.each([
    ["executor_plugin_unavailable", "chat:quotaResumePluginUnavailable"],
    ["remote_recovery_failed", "chat:quotaResumeAttemptFailed"],
    [undefined, "refused"],
  ])("explains a refused resume: %s", (reason, expected) => {
    expect(recoveryAttemptOutcome(guard(reason) as never, t)).toEqual({
      title: COULD_NOT_RESUME,
      reason: expected,
      retryResume: true,
      blocked: false,
    });
  });

  it("blocks recovery that cannot be retried", () => {
    const outcome = recoveryAttemptOutcome(guard(undefined, false) as never, t);
    expect(outcome).toMatchObject({ reason: "refused", retryResume: false, blocked: true });
  });

  it("uses a known cause, or points to the details without exposing the raw error", () => {
    const timeout = failure("resume", [{ code: "timeout" }]);
    expect(recoveryAttemptOutcome(timeout as never, t)?.reason).toBe(
      "task:sessionBootstrapCauseTimeout",
    );
    expect(recoveryAttemptOutcome(failure("resume") as never, t)?.reason).toBe(
      "chat:quotaFailureSeeDetails",
    );
  });

  it.each([
    ["fresh_start", "task:failedToStartFreshSession"],
    ["restore_workspace", "task:failedToRestoreWorkspace"],
  ])("names a failed %s and keeps Resume", (operation, title) => {
    expect(recoveryAttemptOutcome(failure(operation) as never, t)).toMatchObject({
      title,
      retryResume: false,
    });
  });

  it("reports a workspace check, a pending machine and a read-only workspace", () => {
    const notice = (recoveryNoticeKind: string) =>
      recoveryAttemptOutcome({ recoveryNotice: "notice", recoveryNoticeKind } as never, t);
    expect(notice("inspection_busy")).toMatchObject({
      title: COULD_NOT_RESUME,
      reason: "notice",
      retryResume: true,
    });
    expect(notice("sprite_pending")).toMatchObject({
      title: null,
      reason: "notice",
      retryResume: false,
    });
    expect(notice("workspace_read_only")).toMatchObject({ title: "notice", reason: null });
  });
});
