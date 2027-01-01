import { expect, it } from "vitest";
import type { MCPSessionApplyState } from "@/lib/types/http-mcp";
import {
  mcpSecretFailureContext,
  mcpSelectionInitialView,
  mcpSelectionMarker,
  mcpSelectionPresentation,
} from "./mcp-selection-presentation";

// @covers AC-AGENTS-WORKSPACE-MCP-CONFIGURATION-006.10
it.each<[MCPSessionApplyState, string | null]>([
  ["pending_idle", "pending"],
  ["deferred_restart", "deferred"],
  ["failed", "failed"],
  ["applied", null],
])("presents %s separately from server connection health", (apply_state, marker) => {
  const state = {
    apply_state,
    desired_revision: 2,
    applied_revision: apply_state === "applied" ? 2 : 1,
  };
  expect(mcpSelectionMarker(state)).toBe(marker);
  expect(mcpSelectionInitialView(state)).toBe(marker ? "customize" : "connections");
});
it("has no pending marker or customization default without saved state", () => {
  expect(mcpSelectionMarker(null)).toBeNull();
  expect(mcpSelectionInitialView(undefined)).toBe("connections");
});

// @covers AC-PLATFORM-MCP-SESSION-OBSERVABILITY-001.17
it.each(["applied", "pending_idle", "deferred_restart", "failed"] as const)(
  "provides a headline and consequence for %s",
  (apply_state) => {
    const presentation = mcpSelectionPresentation({
      apply_state,
      desired_revision: 3,
      applied_revision: 1,
    });
    expect(presentation.tone).toBe(apply_state);
    expect(presentation.descriptionKey).toBe(`${presentation.labelKey}Description`);
  },
);

it("localizes credential failures without presenting diagnostic summaries as copy", () => {
  const state = {
    apply_state: "failed" as const,
    desired_revision: 3,
    applied_revision: 1,
    failure_code: "secret_resolution_failed",
    failure_summary: 'MCP "portal" input "Authorization" is unavailable to this account',
  };
  expect(mcpSelectionPresentation(state)).toMatchObject({
    reasonKey: "task:mcpReasonSecretResolution",
    descriptionKey: "settings:mcpSessionStateFailedDescription",
  });
  expect(mcpSelectionPresentation({ ...state, failure_code: "unknown" }).reasonKey).toBeUndefined();
  expect(mcpSelectionPresentation({ ...state, apply_state: "applied" }).reasonKey).toBeUndefined();
});

const failedState = {
  apply_state: "failed" as const,
  desired_revision: 3,
  applied_revision: 1,
  failure_code: "secret_resolution_failed",
};
it("reads only the code-gated safe MCP input failure context", () => {
  const state = {
    ...failedState,
    failure_summary: JSON.stringify({ runtime_name: "portal", input_name: "Authorization" }),
  };
  expect(mcpSecretFailureContext(state)).toEqual({
    runtimeName: "portal",
    inputName: "Authorization",
  });
  expect(mcpSecretFailureContext({ ...state, failure_code: "unknown" })).toBeNull();
  expect(mcpSecretFailureContext({ ...state, apply_state: "applied" })).toBeNull();
});
it.each([
  undefined,
  "",
  "legacy English diagnostic",
  "null",
  "[]",
  '"string"',
  "{invalid",
  "42",
  JSON.stringify({ runtime_name: "portal" }),
  JSON.stringify({ runtime_name: "portal", input_name: "Authorization", extra: "diagnostic" }),
  JSON.stringify({ runtime_name: {}, input_name: "Authorization" }),
  JSON.stringify({ runtime_name: "portal", input_name: 42 }),
  JSON.stringify({ runtime_name: "", input_name: "Authorization" }),
  JSON.stringify({ runtime_name: "portal", input_name: "   " }),
  JSON.stringify({ runtime_name: "portal", input_name: " Authorization " }),
  JSON.stringify({ runtime_name: "portal", input_name: "Auth\nToken" }),
  JSON.stringify({ runtime_name: "x".repeat(129), input_name: "Authorization" }),
  JSON.stringify({ runtime_name: "portal", input_name: "x".repeat(257) }),
  " ".repeat(4097),
])("falls back for malformed or legacy safe context %j", (failure_summary) => {
  expect(mcpSecretFailureContext({ ...failedState, failure_summary })).toBeNull();
});
