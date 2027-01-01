import { describe, expect, it, vi } from "vitest";
import type { TFunction } from "i18next";
import type { TaskStatusSummaryActiveError } from "@/lib/types/task-status-summary";
import type { ManualSessionRecoveryFailure } from "@/hooks/domains/session/use-session-recovery-actions";
import { formatSessionErrorDetails } from "@/lib/session-error-details";
import { readLastAgentError } from "@/lib/session-last-agent-error";
import { buildRecoveryCardModel } from "./session-bootstrap-recovery-model";

const translate = ((key: string) => key) as unknown as TFunction;

// @covers AC-AGENTS-AGENT-RESUME-RUNTIME-RECOVERY-002.12
it("shows cleanup guidance from durable evidence after reload", () => {
  const model = buildRecoveryCardModel({
    error: error([
      { operation: "resume", code: "runtime_cleanup_failed", prompt_not_sent: true } as NonNullable<
        TaskStatusSummaryActiveError["causes"]
      >[number],
    ]),
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate,
  });
  expect(model).toMatchObject({
    primaryCause: { code: "runtime_cleanup_failed" },
    titleKey: "task:sessionRuntimeCleanupFailedTitle",
    summary: "task:sessionRuntimeCleanupFailedBody",
    noPromptSent: true,
  });
});

it("keeps the fresh-start operation in a synthesized recovery cause", () => {
  const manualFailure: ManualSessionRecoveryFailure = {
    operation: "fresh_start",
    sessionId: "session-1",
    errorStamp: "failure-1",
    requestKey: "task-1\u0000session-1\u0000failure-1",
    operationId: 1,
  };
  const model = buildRecoveryCardModel({
    error: error([]),
    manualFailure,
    manualError: null,
    recoveryNotice: null,
    translate,
  });

  expect(model.causes).toContainEqual({
    operation: "start",
    code: "unknown",
    detail: "task:failedToStartFreshSession",
  });
});

it("keeps request-local cleanup and separate workspace restore causes", () => {
  const model = buildRecoveryCardModel({
    error: error([]),
    automaticRecovery: {
      resumptionState: "error",
      error: "Resume and restore failed",
      notice: null,
      recoveryFailure: {
        outcome: "recovery_failed",
        resumeError: "Safe cleanup failure",
        resumeCauses: [
          { operation: "resume", code: "runtime_cleanup_failed", prompt_not_sent: true },
        ],
        restoreError: "Workspace is unavailable",
      } as never,
      resumeSession: async () => false,
    },
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate,
  });
  expect(model.primaryCause?.code).toBe("runtime_cleanup_failed");
  expect(model.causes.some((cause) => cause.operation === "restore_workspace")).toBe(true);
});

function error(
  causes: NonNullable<TaskStatusSummaryActiveError["causes"]>,
  stamp = "failure-1",
): TaskStatusSummaryActiveError {
  return {
    session_id: "session-1",
    stamp,
    occurred_at: "2026-09-30T11:00:00Z",
    preview: "The agent could not start.",
    phase: "bootstrap",
    causes,
  };
}

describe("plugin recovery card model", () => {
  it("localizes plugin startup guidance and shows only the validated runtime identity", () => {
    const translatePlugin = vi.fn((key: string, options?: { reason?: string; runtime?: string }) =>
      options ? `${key}:${options.reason ?? ""}:${options.runtime ?? ""}` : key,
    ) as unknown as TFunction;
    const model = buildRecoveryCardModel({
      error: error([
        {
          operation: "start",
          code: "plugin_preparation_failed",
          detail: "private output /Users/alice/.config/copilot/plugins",
          reason: "invalid_inventory",
          runtime_version: "1.2.3+build.4",
        } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
      ]),
      manualFailure: null,
      manualError: null,
      recoveryNotice: null,
      translate: translatePlugin,
    });

    expect(model).toMatchObject({
      titleKey: "task:sessionBootstrapPluginFailureTitle",
      summary:
        "task:sessionBootstrapPluginFailureSummaryWithRuntime:task:sessionBootstrapPluginReasonInventory:1.2.3+build.4",
      primaryCause: {
        code: "plugin_preparation_failed",
        reason: "invalid_inventory",
        runtime_version: "1.2.3+build.4",
      },
      hasTypedPluginCause: true,
      freshStartWarning: false,
    });
    expect(JSON.stringify(model)).not.toContain("private output");
    expect(model.summary).not.toContain("invalid_inventory");
    expect(model.summary).not.toContain("plugin_preparation_failed");
    expect(model.detailFields.map((field) => field.value).join(" ")).not.toContain(
      "invalid_inventory",
    );
  });
});

describe("buildRecoveryCardModel", () => {
  it("makes typed model evidence the primary cause without opening details", () => {
    const translateCause = vi.fn((key: string) => key) as unknown as TFunction;
    const model = buildRecoveryCardModel({
      error: error([
        {
          operation: "start",
          code: "model_unavailable",
          reason: "requested_not_advertised",
          requested_model: "claude-opus-4-8",
          prompt_not_sent: true,
        } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
      ]),
      manualFailure: null,
      manualError: null,
      recoveryNotice: null,
      translate: translateCause,
      agentDisplayName: "Auggie",
    });

    expect(model).toMatchObject({
      titleKey: "task:sessionBootstrapModelUnavailableTitle",
      summary: "task:sessionBootstrapModelUnavailableBody",
      showSummary: true,
      primaryCause: {
        operation: "start",
        code: "model_unavailable",
        requested_model: "claude-opus-4-8",
        prompt_not_sent: true,
      },
      noPromptSent: true,
      freshStartWarning: true,
    });
    expect(translateCause).toHaveBeenCalledWith("task:sessionBootstrapModelUnavailableBody", {
      agent: "Auggie",
      model: "claude-opus-4-8",
    });
  });

  it("keeps a cause visible beside an independent read-only workspace outcome", () => {
    const model = buildRecoveryCardModel({
      error: error([
        {
          operation: "resume",
          code: "permission_mode_mismatch",
          reason: "effective_mismatch",
          requested_mode: "default",
          effective_mode: "plan",
        } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
      ]),
      automaticRecovery: {
        resumptionState: "resumed",
        error: null,
        notice: "workspace restored",
        recoveryFailure: { outcome: "workspace_read_only", resumeError: "resume failed" },
        resumeSession: async () => true,
      },
      manualFailure: null,
      manualError: null,
      recoveryNotice: null,
      recoveryNoticeKind: "workspace_read_only",
      translate,
      agentDisplayName: "Auggie",
    });

    expect(model).toMatchObject({
      isReadOnly: true,
      titleKey: "task:sessionBootstrapModeMismatchTitle",
      summary: "task:sessionBootstrapModeMismatchBody",
      workspaceStatus: "task:sessionRecoveryWorkspaceReadOnly",
    });
  });

  it("retains different operations and selector identities with the same code", () => {
    const model = buildRecoveryCardModel({
      error: error([
        {
          operation: "resume",
          code: "model_selection_failed",
          reason: "application_failed",
          requested_model: "model-a",
          detail: "selection failed",
        } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
        {
          operation: "restore_workspace",
          code: "model_selection_failed",
          reason: "application_failed",
          requested_model: "model-b",
          detail: "selection failed",
        } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
      ]),
      manualFailure: null,
      manualError: null,
      recoveryNotice: null,
      translate,
    });

    expect(model.causes).toHaveLength(2);
    expect(model.primaryCause?.requested_model).toBe("model-a");
  });
});

// @covers AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.3
it("shows a persisted unknown bootstrap class in active technical details", () => {
  const stored = readLastAgentError({
    last_agent_error: {
      message: "The agent could not start.",
      phase: "bootstrap",
      causes: [
        {
          operation: "start",
          code: "unknown",
          reason: "remote_initial_prompt_uncertain",
        },
      ],
    },
  });
  const model = buildRecoveryCardModel({
    error: error(stored?.causes ?? []),
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate,
  });
  const details = formatSessionErrorDetails("", model.detailFields);

  expect(details).toContain("remote_initial_prompt_uncertain");
  expect(details).not.toContain("cause=remote_initial_prompt_uncertain");
});

it("localizes actionable Sprite controller failure guidance after reload", () => {
  const stored = readLastAgentError({
    last_agent_error: {
      message: "The agent could not start.",
      phase: "bootstrap",
      causes: [
        {
          operation: "start",
          code: "unknown",
          reason: "sprite_controller_digest_mismatch",
          detail: "The agent controller checksum did not match after upload.",
        },
      ],
    },
  });
  const model = buildRecoveryCardModel({
    error: error(stored?.causes ?? []),
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate,
  });

  expect(model.summary).toBe("task:sessionSpriteControllerDigestMismatch");
  expect(model.detailFields.map((field) => field.value)).toContain(
    "task:sessionSpriteControllerDigestMismatch",
  );
  expect(model.detailFields.map((field) => field.value)).not.toContain(
    "sprite_controller_digest_mismatch",
  );
  expect(model.detailFields.map((field) => field.value)).not.toContain(
    "The agent controller checksum did not match after upload.",
  );
});

it("lets a successful manual restore supersede an earlier automatic failure", () => {
  const model = buildRecoveryCardModel({
    error: error([
      {
        operation: "resume",
        code: "model_unavailable",
        reason: "requested_not_advertised",
        requested_model: "unlisted-model",
      } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
    ]),
    automaticRecovery: {
      resumptionState: "error",
      error: "Resume and workspace restore failed",
      notice: null,
      recoveryFailure: {
        outcome: "recovery_failed",
        resumeError: "resume failed",
        restoreError: "workspace restore failed",
      },
      resumeSession: async () => false,
    },
    manualFailure: null,
    manualError: null,
    recoveryNotice: "Workspace restored in read-only mode",
    recoveryNoticeKind: "workspace_read_only",
    translate,
    agentDisplayName: "Auggie",
  });

  expect(model).toMatchObject({
    displayNotice: "Workspace restored in read-only mode",
    hasRecoveryFailure: false,
    isReadOnly: true,
    workspaceStatus: "task:sessionRecoveryWorkspaceReadOnly",
  });
});

it("uses the model actually attempted when its application failed", () => {
  const translateAttempt = ((key: string, options?: { model?: string }) =>
    `${key}:${options?.model ?? ""}`) as unknown as TFunction;
  const model = buildRecoveryCardModel({
    error: error([
      {
        operation: "start",
        code: "model_selection_failed",
        reason: "application_failed",
        requested_model: "primary",
        attempted_model: "alternate",
      } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
    ]),
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate: translateAttempt,
    agentDisplayName: "Auggie",
  });

  expect(model.summary).toBe("task:sessionBootstrapModelSelectionFailedBody:alternate");
});

it("does not claim the configured model when the attempted selector is unsafe", () => {
  const model = buildRecoveryCardModel({
    error: error([
      {
        operation: "start",
        code: "model_selection_failed",
        reason: "application_failed",
        requested_model: "primary",
        attempted_model: "token=unsafe-selector",
      } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
    ]),
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate,
    agentDisplayName: "Auggie",
  });

  expect(model.summary).toBe("task:sessionBootstrapModelSelectionFailedBodyUnknown");
});

describe("buildRecoveryCardModel request-local failures", () => {
  it("presents inspection contention as a retry notice, not a read-only outcome", () => {
    const model = buildRecoveryCardModel({
      error: error([]),
      automaticRecovery: {
        resumptionState: "error",
        error: null,
        notice: "workspace is still being checked",
        noticeKind: "inspection_busy",
        recoveryFailure: null,
        resumeSession: async () => false,
      },
      manualFailure: null,
      manualError: null,
      recoveryNotice: null,
      recoveryNoticeKind: "inspection_busy",
      translate,
    });

    expect(model).toMatchObject({
      displayNotice: "workspace is still being checked",
      isReadOnly: false,
      hasRecoveryFailure: false,
      titleKey: "task:sessionBootstrapRecoveryTitle",
    });
  });

  it("ignores a request-local failure owned by an earlier error stamp", () => {
    const model = buildRecoveryCardModel({
      error: error(
        [
          {
            operation: "resume",
            code: "model_unavailable",
            reason: "requested_not_advertised",
            requested_model: "current-model",
          } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
        ],
        "failure-current",
      ),
      manualFailure: {
        operation: "resume",
        sessionId: "session-1",
        errorStamp: "failure-previous",
        requestKey: "task-1\u0000session-1\u0000failure-previous",
        operationId: 2,
      },
      manualError: new Error("earlier request failed"),
      recoveryNotice: null,
      translate,
    });

    expect(model.causes).toHaveLength(1);
    expect(model.primaryCause?.requested_model).toBe("current-model");
    expect(model.summary).toBe("task:sessionBootstrapModelUnavailableBody");
  });

  it("uses localized cause-only copy when an unsafe selector is omitted", () => {
    const model = buildRecoveryCardModel({
      error: error([
        {
          operation: "start",
          code: "model_unavailable",
          reason: "requested_not_advertised",
          requested_model: "/home/private/model",
        } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
      ]),
      manualFailure: null,
      manualError: null,
      recoveryNotice: null,
      translate,
    });

    expect(model.titleKey).toBe("task:sessionBootstrapModelUnavailableTitle");
    expect(model.summary).toBe("task:sessionBootstrapModelUnavailableBodyUnknown");
    expect(JSON.stringify(model)).not.toContain("private");
  });
});

it("explains OpenCode credential failures without unknown cause labels", () => {
  const model = buildRecoveryCardModel({
    error: error([
      {
        operation: "start",
        code: "unknown",
        reason: "opencode_credential_store_unresolved",
        detail: "private raw output /home/user/opencode.db",
      } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
    ]),
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate,
  });
  expect(model.summary).toBe("task:sessionOpenCodeCredentialStoreUnresolved");
  expect(model.primaryCause?.reason).toBe("opencode_credential_store_unresolved");
  const values = model.detailFields.map((field) => `${field.label}:${field.value}`).join("\n");
  expect(values).not.toContain("task:sessionErrorDetailCause");
  expect(values).not.toContain("opencode_credential_store_unresolved");
  expect(values).not.toContain("private raw output");
  expect(values).toContain("task:sessionOpenCodeCredentialStoreUnresolved");
});

it("translates stage-specific OpenCode inspection detail", () => {
  const detail =
    "OpenCode credentials could not be imported on the remote sandbox. Verify the destination OpenCode installation, then retry setup.";
  const model = buildRecoveryCardModel({
    error: error([
      {
        operation: "start",
        code: "unknown",
        reason: "opencode_credential_inspection_failed",
        detail,
      } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
    ]),
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate,
  });

  expect(model.summary).toBe("task:sessionOpenCodeCredentialImportFailed");
  const values = model.detailFields.map((field) => `${field.label}:${field.value}`).join("\n");
  expect(values).toContain("task:sessionOpenCodeCredentialImportFailed");
  expect(values).not.toContain(detail);
});

it("localizes unknown OpenCode inspection detail to the generic copy", () => {
  const model = buildRecoveryCardModel({
    error: error([
      {
        operation: "start",
        code: "unknown",
        reason: "opencode_credential_inspection_failed",
        detail: "private raw output /home/user/opencode.db",
      } as NonNullable<TaskStatusSummaryActiveError["causes"]>[number],
    ]),
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate,
  });

  expect(model.summary).toBe("task:sessionOpenCodeCredentialInspectionFailed");
  const values = model.detailFields.map((field) => `${field.label}:${field.value}`).join("\n");
  expect(values).toContain("task:sessionOpenCodeCredentialInspectionFailed");
  expect(values).not.toContain("private raw output");
});

it("preserves thinking failure evidence without permission labels", () => {
  const model = buildRecoveryCardModel({
    error: error([
      {
        operation: "start",
        code: "thinking_level_mismatch",
        reason: "effective_mismatch",
        requested_setting: "medium",
        effective_setting: "off",
        setting_source: "agent_profile",
        prompt_not_sent: true,
      },
    ]),
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate,
    agentDisplayName: "Pi",
  });
  expect(model.titleKey).toBe("task:sessionBootstrapThinkingFailedTitle");
  expect(model.primaryCause?.requested_setting).toBe("medium");
  expect(model.primaryCause?.effective_setting).toBe("off");
  expect(model.noPromptSent).toBe(true);
  expect(model.freshStartWarning).toBe(true);
});

it("keeps a stronger thinking source in recovery evidence", () => {
  const model = buildRecoveryCardModel({
    error: error([
      {
        operation: "start",
        code: "thinking_level_unavailable",
        reason: "requested_not_advertised",
        requested_setting: "high",
        setting_source: "session_override",
        prompt_not_sent: true,
      },
    ]),
    manualFailure: null,
    manualError: null,
    recoveryNotice: null,
    translate,
    agentDisplayName: "Pi",
  });
  expect(model.primaryCause?.setting_source).toBe("session_override");
  expect(model.noPromptSent).toBe(true);
  expect(model.summary).toContain("ThinkingUnavailable");
});
