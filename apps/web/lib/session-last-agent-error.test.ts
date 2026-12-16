import { beforeEach, describe, expect, it } from "vitest";

import {
  getStoredAcknowledgedAgentErrors,
  getStoredDismissedAgentErrors,
  lastAgentErrorStamp,
  readLastAgentError,
  setStoredAcknowledgedAgentErrors,
  setStoredDismissedAgentErrors,
} from "./session-last-agent-error";

const AGENT_ERROR_MESSAGE = "agent process exited";
const AGENT_EXECUTION_ID = "exec-1";
const OCCURRED_AT = "2026-06-14T12:00:00Z";
const OTHER_TAB_SESSION_ID = "session-other-tab";
const THIS_TAB_SESSION_ID = "session-this-tab";
const OTHER_TAB_STAMP = "stamp-other";
const THIS_TAB_STAMP = "stamp-this";
const MANAGED_RUNTIME_NPM_FAILURE = "managed_runtime_npm_resolution";
const NPM_ERROR_CODE_ETARGET = "npm error code ETARGET";
const BOOTSTRAP_ERROR_MESSAGE = "The agent could not start.";
const PROCESS_EXIT_MESSAGE = "The agent exited before startup completed.";
const PROCESS_EXIT_CODE = "process_exited";

describe("readLastAgentError", () => {
  it("reads structured failure fields in snake_case", () => {
    expect(
      readLastAgentError({
        last_agent_error: {
          message: AGENT_ERROR_MESSAGE,
          failure_code: MANAGED_RUNTIME_NPM_FAILURE,
          failure_details: NPM_ERROR_CODE_ETARGET,
        },
      }),
    ).toMatchObject({
      code: MANAGED_RUNTIME_NPM_FAILURE,
      details: NPM_ERROR_CODE_ETARGET,
    });
  });

  it("reads typed managed runtime startup metadata", () => {
    expect(
      readLastAgentError({
        last_agent_error: {
          message: "Agent stopped during startup",
          failure_code: "managed_runtime_startup",
          startup_reason: "early_exit",
          startup_attempts: 2,
        },
      }),
    ).toMatchObject({
      code: "managed_runtime_startup",
      startupReason: "early_exit",
      startupAttempts: 2,
    });
  });

  it("reads structured failure fields in camelCase", () => {
    expect(
      readLastAgentError({
        last_agent_error: {
          message: AGENT_ERROR_MESSAGE,
          code: MANAGED_RUNTIME_NPM_FAILURE,
          details: NPM_ERROR_CODE_ETARGET,
          startupAttempts: 2,
        },
      }),
    ).toMatchObject({
      code: MANAGED_RUNTIME_NPM_FAILURE,
      details: NPM_ERROR_CODE_ETARGET,
      startupAttempts: 2,
    });
  });

  it("reads the structured durable-delivery submission identity when details are sanitized", () => {
    expect(
      readLastAgentError({
        last_agent_error: {
          message: "Prompt delivery outcome is uncertain",
          code: "DURABLE_DELIVERY_UNCERTAIN",
          details: "prompt:initial:<redacted>",
          delivery_submission_id: "submission-1",
        },
      }),
    ).toMatchObject({
      code: "DURABLE_DELIVERY_UNCERTAIN",
      details: "prompt:initial:<redacted>",
      deliverySubmissionId: "submission-1",
    });
  });
});

// eslint-disable-next-line max-lines-per-function -- this group preserves the complete metadata compatibility matrix.
describe("readLastAgentError optional metadata", () => {
  it("reads bootstrap correlation and bounded causes", () => {
    expect(
      readLastAgentError({
        last_agent_error: {
          message: BOOTSTRAP_ERROR_MESSAGE,
          execution_id: "execution-1",
          phase: "bootstrap",
          attempt_id: "attempt-1",
          causes: [
            {
              operation: "resume",
              code: "permission_denied",
              detail: "The required contribution access was denied.",
            },
          ],
        },
      }),
    ).toMatchObject({
      executionId: "execution-1",
      phase: "bootstrap",
      attemptId: "attempt-1",
      causes: [
        {
          operation: "resume",
          code: "permission_denied",
          detail: "The required contribution access was denied.",
        },
      ],
    });
  });

  it("reads safe typed selection evidence and drops malformed optional fields", () => {
    const error = readLastAgentError({
      last_agent_error: {
        message: BOOTSTRAP_ERROR_MESSAGE,
        causes: [
          {
            operation: "start",
            code: "model_unavailable",
            reason: "requested_not_advertised",
            requested_model: "vendor/opus-5",
            effective_model: "gpt-5.2",
            prompt_not_sent: true,
          },
          {
            operation: "resume",
            code: "permission_mode_mismatch",
            reason: "effective_mismatch",
            requested_mode: "default",
            effective_mode: "plan",
            prompt_not_sent: false,
          },
        ],
      },
    });

    expect(error?.causes).toEqual([
      {
        operation: "start",
        code: "model_unavailable",
        reason: "requested_not_advertised",
        requested_model: "vendor/opus-5",
        effective_model: "gpt-5.2",
        prompt_not_sent: true,
      },
      {
        operation: "resume",
        code: "permission_mode_mismatch",
        reason: "effective_mismatch",
        requested_mode: "default",
        effective_mode: "plan",
        prompt_not_sent: false,
      },
    ]);

    expect(
      readLastAgentError({
        last_agent_error: {
          message: BOOTSTRAP_ERROR_MESSAGE,
          causes: [
            {
              operation: "resume",
              code: "model_selection_failed",
              reason: "not_a_reason",
              requested_model: "/home/user/private-model",
              prompt_not_sent: "false",
            },
          ],
        },
      })?.causes,
    ).toEqual([{ operation: "resume", code: "model_selection_failed" }]);
  });

  it("reads typed Copilot plugin evidence and validates the exact runtime identity", () => {
    const error = readLastAgentError({
      last_agent_error: {
        message: BOOTSTRAP_ERROR_MESSAGE,
        causes: [
          {
            operation: "start",
            code: "plugin_preparation_failed",
            detail: "private plugin path=/Users/alice/.config/copilot/plugins",
            reason: "invalid_inventory",
            runtime_version: "1.2.3+build.4",
            plugin_id: "private-plugin",
          },
          {
            operation: "resume",
            code: "model_unavailable",
            reason: "requested_not_advertised",
            runtime_version: "/private/runtime",
          },
        ],
      },
    });

    expect(error?.causes).toEqual([
      {
        operation: "start",
        code: "plugin_preparation_failed",
        detail: "The selected Copilot plugins could not be prepared.",
        reason: "invalid_inventory",
        runtime_version: "1.2.3+build.4",
      },
      {
        operation: "resume",
        code: "model_unavailable",
        reason: "requested_not_advertised",
      },
    ]);

    const invalid = readLastAgentError({
      last_agent_error: {
        message: BOOTSTRAP_ERROR_MESSAGE,
        causes: [
          {
            operation: "start",
            code: "plugin_preparation_failed",
            detail: "private output",
            reason: "invalid_inventory",
            runtime_version: "1.2.3-beta.1",
          },
          {
            operation: "start",
            code: "plugin_preparation_failed",
            reason: "private_reason",
            runtime_version: "1.2.3",
          },
        ],
      },
    });
    expect(invalid?.causes).toEqual([
      {
        operation: "start",
        code: "plugin_preparation_failed",
        detail: "The selected Copilot plugins could not be prepared.",
        reason: "invalid_inventory",
      },
      {
        operation: "start",
        code: "plugin_preparation_failed",
        detail: "The selected Copilot plugins could not be prepared.",
      },
    ]);
  });

  it("reads typed launch recovery fields and keeps action order bounded", () => {
    expect(
      readLastAgentError({
        last_agent_error: {
          message: "base branch is missing",
          code: "base_branch_missing",
          recovery_actions: ["pick_base_branch", "pick_base_branch", "unknown", "retry_default"],
          task_repository_id: "task-repo-1",
          stamp: "launch-stamp-1",
        },
      }),
    ).toMatchObject({
      recoveryActions: ["pick_base_branch", "retry_default"],
      taskRepositoryId: "task-repo-1",
      stamp: "launch-stamp-1",
    });
  });

  it("reads snake_case metadata and keeps occurredAt optional", () => {
    expect(
      readLastAgentError({
        last_agent_error: {
          message: AGENT_ERROR_MESSAGE,
          agent_execution_id: AGENT_EXECUTION_ID,
        },
      }),
    ).toEqual({
      message: AGENT_ERROR_MESSAGE,
      agentExecutionId: AGENT_EXECUTION_ID,
    });
  });

  it("reads the remediation_url field from snake_case and camelCase metadata", () => {
    const url = "https://opencode.ai/workspace/wrk_01KQM7K5CYT715264YKKFB17ZY/go";
    expect(
      readLastAgentError({
        last_agent_error: {
          message: AGENT_ERROR_MESSAGE,
          remediation_url: url,
        },
      }),
    ).toEqual({
      message: AGENT_ERROR_MESSAGE,
      remediationUrl: url,
    });
    expect(
      readLastAgentError({
        last_agent_error: {
          message: AGENT_ERROR_MESSAGE,
          remediationUrl: url,
        },
      }),
    ).toEqual({
      message: AGENT_ERROR_MESSAGE,
      remediationUrl: url,
    });
  });

  it("omits remediationUrl when the metadata carries no URL", () => {
    expect(
      readLastAgentError({
        last_agent_error: { message: AGENT_ERROR_MESSAGE, remediation_url: "" },
      }),
    ).toEqual({ message: AGENT_ERROR_MESSAGE });
  });

  it("reads camelCase metadata after a store round trip", () => {
    expect(
      readLastAgentError({
        last_agent_error: {
          message: AGENT_ERROR_MESSAGE,
          occurredAt: OCCURRED_AT,
          agentExecutionId: AGENT_EXECUTION_ID,
        },
      }),
    ).toEqual({
      message: AGENT_ERROR_MESSAGE,
      occurredAt: OCCURRED_AT,
      agentExecutionId: AGENT_EXECUTION_ID,
    });
  });

  it("returns null when the server has marked the error dismissed", () => {
    expect(
      readLastAgentError({
        last_agent_error: {
          message: AGENT_ERROR_MESSAGE,
          occurred_at: OCCURRED_AT,
          dismissed_at: "2026-06-14T12:05:00Z",
        },
      }),
    ).toBeNull();
  });

  it("returns null when dismissal is provided as camelCase dismissedAt", () => {
    expect(
      readLastAgentError({
        last_agent_error: {
          message: AGENT_ERROR_MESSAGE,
          occurredAt: OCCURRED_AT,
          dismissedAt: "2026-06-14T12:05:00Z",
        },
      }),
    ).toBeNull();
  });
});

describe("process exit agent error causes", () => {
  it("keeps the recognized reason and numeric exit status", () => {
    const error = readLastAgentError({
      last_agent_error: {
        message: PROCESS_EXIT_MESSAGE,
        phase: "bootstrap",
        causes: [
          {
            operation: "resume",
            code: PROCESS_EXIT_CODE,
            reason: "mise_config_untrusted",
            exit_code: 1,
            detail: "raw /private/workspace/mise.toml",
          },
        ],
      },
    });
    expect(error?.causes).toEqual([
      {
        operation: "resume",
        code: PROCESS_EXIT_CODE,
        reason: "mise_config_untrusted",
        exit_code: 1,
        detail: PROCESS_EXIT_MESSAGE,
      },
    ]);
  });

  it("degrades unknown reasons, malformed statuses, and hostile detail", () => {
    const error = readLastAgentError({
      last_agent_error: {
        message: PROCESS_EXIT_MESSAGE,
        causes: [
          {
            operation: "start",
            code: PROCESS_EXIT_CODE,
            reason: "private_reason",
            exit_code: 1.5,
            detail: "/Users/alice/.config/mise.toml",
          },
          {
            operation: "start",
            code: PROCESS_EXIT_CODE,
            reason: "mise_config_untrusted",
            exit_code: 4294967296,
          },
        ],
      },
    });
    expect(error?.causes).toHaveLength(2);
    expect(error?.causes?.[0]).toMatchObject({
      code: PROCESS_EXIT_CODE,
      reason: "unclassified",
      detail: PROCESS_EXIT_MESSAGE,
    });
    expect(error?.causes?.[0]?.exit_code).toBeUndefined();
    expect(error?.causes?.[1]).toMatchObject({
      code: PROCESS_EXIT_CODE,
      reason: "mise_config_untrusted",
      detail: PROCESS_EXIT_MESSAGE,
    });
    expect(error?.causes?.[1]?.exit_code).toBeUndefined();
    expect(JSON.stringify(error)).not.toContain("/Users/alice");
    expect(JSON.stringify(error)).not.toContain("private_reason");
  });

  it("keeps exit status zero distinct from a missing status", () => {
    const error = readLastAgentError({
      last_agent_error: {
        message: PROCESS_EXIT_MESSAGE,
        causes: [
          { operation: "start", code: PROCESS_EXIT_CODE, reason: "unclassified", exit_code: 0 },
        ],
      },
    });
    expect(error?.causes?.[0]?.exit_code).toBe(0);
  });
});

describe("lastAgentErrorStamp", () => {
  it("combines occurredAt and message so a fresh error invalidates a prior dismissal", () => {
    expect(lastAgentErrorStamp({ message: AGENT_ERROR_MESSAGE, occurredAt: OCCURRED_AT })).toBe(
      `${OCCURRED_AT}:${AGENT_ERROR_MESSAGE}`,
    );
  });

  it("tolerates a missing occurredAt", () => {
    expect(lastAgentErrorStamp({ message: AGENT_ERROR_MESSAGE })).toBe(`:${AGENT_ERROR_MESSAGE}`);
  });
});

describe("setStoredDismissedAgentErrors", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("merges with existing entries so a concurrent tab's writes are not clobbered", () => {
    // Simulate a write from another tab landing first.
    setStoredDismissedAgentErrors({ [OTHER_TAB_SESSION_ID]: OTHER_TAB_STAMP });

    // This tab then dismisses for a different session using a stale snapshot
    // (i.e. one that does not include `session-other-tab`).
    setStoredDismissedAgentErrors({ [THIS_TAB_SESSION_ID]: THIS_TAB_STAMP });

    expect(getStoredDismissedAgentErrors()).toEqual({
      [OTHER_TAB_SESSION_ID]: OTHER_TAB_STAMP,
      [THIS_TAB_SESSION_ID]: THIS_TAB_STAMP,
    });
  });

  it("overwrites existing entries for the same session id", () => {
    setStoredDismissedAgentErrors({ "session-a": "stamp-v1" });
    setStoredDismissedAgentErrors({ "session-a": "stamp-v2" });
    expect(getStoredDismissedAgentErrors()).toEqual({ "session-a": "stamp-v2" });
  });
});

describe("setStoredAcknowledgedAgentErrors", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("merges with existing sidebar acknowledgement entries", () => {
    setStoredAcknowledgedAgentErrors({ [OTHER_TAB_SESSION_ID]: OTHER_TAB_STAMP });
    setStoredAcknowledgedAgentErrors({ [THIS_TAB_SESSION_ID]: THIS_TAB_STAMP });

    expect(getStoredAcknowledgedAgentErrors()).toEqual({
      [OTHER_TAB_SESSION_ID]: OTHER_TAB_STAMP,
      [THIS_TAB_SESSION_ID]: THIS_TAB_STAMP,
    });
  });

  it("overwrites existing sidebar acknowledgement entries for the same session id", () => {
    setStoredAcknowledgedAgentErrors({ "session-a": "stamp-v1" });
    setStoredAcknowledgedAgentErrors({ "session-a": "stamp-v2" });
    expect(getStoredAcknowledgedAgentErrors()).toEqual({ "session-a": "stamp-v2" });
  });
});

it("preserves bounded Pi thinking evidence when reading a stored startup failure", () => {
  const error = readLastAgentError({
    last_agent_error: {
      message: "startup failed",
      occurred_at: OCCURRED_AT,
      causes: [
        {
          operation: "start",
          code: "thinking_level_mismatch",
          reason: "effective_mismatch",
          requested_setting: "medium",
          effective_setting: "off",
          setting_config_id: "thought_level",
          setting_source: "agent_profile",
          prompt_not_sent: true,
          requested_mode: "unsafe-alias",
        },
      ],
    },
  });
  expect(error?.causes?.[0]).toMatchObject({
    requested_setting: "medium",
    effective_setting: "off",
    setting_config_id: "thought_level",
    setting_source: "agent_profile",
    prompt_not_sent: true,
  });
  expect(error?.causes?.[0].requested_mode).toBeUndefined();
});

// @covers AC-AGENTS-UNKNOWN-BOOTSTRAP-CLASS-001.3
it.each([
  "agentctl_start_rejected",
  "agentctl_unreachable",
  "passthrough_cli_unavailable",
  "remote_initial_prompt_uncertain",
  "unclassified",
])("preserves the allowlisted unknown bootstrap reason %s", (reason) => {
  const error = readLastAgentError({
    last_agent_error: {
      message: BOOTSTRAP_ERROR_MESSAGE,
      phase: "bootstrap",
      causes: [{ operation: "start", code: "unknown", reason }],
    },
  });
  expect(error?.causes?.[0]).toMatchObject({
    operation: "start",
    code: "unknown",
    reason,
  });
});

it("drops unknown bootstrap reasons outside the closed class list", () => {
  const error = readLastAgentError({
    last_agent_error: {
      message: BOOTSTRAP_ERROR_MESSAGE,
      phase: "bootstrap",
      causes: [{ operation: "start", code: "unknown", reason: "private diagnostic" }],
    },
  });
  expect(error?.causes?.[0].reason).toBeUndefined();
});
