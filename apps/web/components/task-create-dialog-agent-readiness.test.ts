import { describe, expect, it } from "vitest";
import {
  readinessBlockedReason,
  taskCreateReadinessKey,
  type TaskCreateAgentReadinessArgs,
} from "./task-create-dialog-agent-readiness";

const baseArgs: TaskCreateAgentReadinessArgs = {
  enabled: true,
  executorProfileId: "profile-1",
  workspaceId: "ws-1",
  workflowId: "wf-1",
  agentProfileId: "agent-1",
  overrides: { "agent-2": "agent-3" },
};

describe("taskCreateReadinessKey", () => {
  it("is empty while the feature is off or a selection is missing", () => {
    expect(taskCreateReadinessKey({ ...baseArgs, enabled: false })).toBe("");
    expect(taskCreateReadinessKey({ ...baseArgs, executorProfileId: "" })).toBe("");
    expect(taskCreateReadinessKey({ ...baseArgs, workspaceId: null })).toBe("");
    expect(taskCreateReadinessKey({ ...baseArgs, workflowId: null, agentProfileId: "" })).toBe("");
  });

  it("evaluates the starting agent without a workflow and fixed steps without a starting agent", () => {
    expect(taskCreateReadinessKey({ ...baseArgs, workflowId: null })).not.toBe("");
    expect(taskCreateReadinessKey({ ...baseArgs, agentProfileId: "" })).not.toBe("");
  });

  it("changes for every readiness input and ignores override order", () => {
    const key = taskCreateReadinessKey(baseArgs);
    expect(key).not.toBe(taskCreateReadinessKey({ ...baseArgs, executorProfileId: "profile-2" }));
    expect(key).not.toBe(taskCreateReadinessKey({ ...baseArgs, workflowId: "wf-2" }));
    expect(key).not.toBe(taskCreateReadinessKey({ ...baseArgs, agentProfileId: "agent-4" }));
    expect(key).not.toBe(
      taskCreateReadinessKey({ ...baseArgs, overrides: { "agent-2": "agent-5" } }),
    );
    expect(
      taskCreateReadinessKey({
        ...baseArgs,
        overrides: { b: "2", a: "1" },
      }),
    ).toBe(
      taskCreateReadinessKey({
        ...baseArgs,
        overrides: { a: "1", b: "2" },
      }),
    );
  });
});

describe("readinessBlockedReason", () => {
  const translate = (key: string, options?: Record<string, unknown>) =>
    `${key}:${JSON.stringify(options)}`;

  it("returns null when nothing is blocked", () => {
    expect(readinessBlockedReason({ agents: [], blocked: false }, "Cloud", translate)).toBeNull();
  });

  it("names the agent, used steps and profile for a blocked selection", () => {
    const reason = readinessBlockedReason(
      {
        blocked: true,
        agents: [
          {
            agent_profile_id: "agent-1",
            agent_name: "OpenCode",
            state: "missing_credentials",
            blocked: true,
            warn: false,
            step_ids: ["review"],
            step_names: ["Review", "Verify"],
          },
        ],
      },
      "Cloud dev",
      translate,
    );
    expect(reason).toContain("task:environmentSetupBlockedWithSteps");
    expect(reason).toContain("OpenCode");
    expect(reason).toContain("Review, Verify");
    expect(reason).toContain("Cloud dev");
  });

  it("uses the generic blocked copy when a blocked agent has no details", () => {
    expect(readinessBlockedReason({ blocked: true, agents: [] }, "Cloud dev", translate)).toContain(
      "task:environmentSetupBlockedGeneric",
    );
  });
});
