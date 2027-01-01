import { renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const apiMocks = vi.hoisted(() => ({
  evaluate: vi.fn(),
  getEnvironmentSetup: vi.fn(),
  startCheck: vi.fn(),
}));

vi.mock("@/lib/api/domains/environment-setup-api", () => ({
  evaluateEnvironmentSetupReadiness: apiMocks.evaluate,
  getEnvironmentSetup: apiMocks.getEnvironmentSetup,
  startEnvironmentSetupCheck: apiMocks.startCheck,
}));

import { useTaskCreateAgentReadiness } from "./task-create-dialog-agent-readiness";

const baseArgs = {
  enabled: true,
  executorProfileId: "profile-1",
  workspaceId: "ws-1",
  workflowId: "wf-1",
  agentProfileId: "agent-1",
  overrides: {} as Record<string, string>,
};

beforeEach(() => vi.clearAllMocks());

describe("useTaskCreateAgentReadiness", () => {
  it("stays idle without evaluating while disabled", () => {
    const { result, rerender } = renderHook(
      (args: typeof baseArgs) => useTaskCreateAgentReadiness(args),
      { initialProps: { ...baseArgs, enabled: false } },
    );
    rerender({ ...baseArgs, enabled: false, overrides: { "agent-2": "agent-3" } });
    expect(apiMocks.evaluate).not.toHaveBeenCalled();
    expect(result.current.status).toBe("idle");
    expect(result.current.current).toBeNull();
  });

  it("shows loading without exposing a previous response until readiness resolves", async () => {
    let resolveReadiness: ((value: unknown) => void) | undefined;
    apiMocks.evaluate.mockImplementation(
      () =>
        new Promise((resolve) => {
          resolveReadiness = resolve;
        }),
    );
    const { result } = renderHook(() => useTaskCreateAgentReadiness(baseArgs));
    await waitFor(() => expect(apiMocks.evaluate).toHaveBeenCalledTimes(1));
    expect(result.current.status).toBe("loading");
    expect(result.current.current).toBeNull();

    const response = {
      blocked: false,
      agents: [
        {
          agent_profile_id: "agent-1",
          agent_name: "Mock",
          state: "ready",
          blocked: false,
          warn: false,
        },
      ],
    };
    resolveReadiness?.(response);
    await waitFor(() => expect(result.current.status).toBe("success"));
    expect(result.current.current).toEqual(response);
  });
});
