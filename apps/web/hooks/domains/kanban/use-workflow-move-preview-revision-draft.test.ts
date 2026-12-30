import { expect, it } from "vitest";
import type { AppState } from "@/lib/state/store";
import { getWorkflowMovePreviewRevision } from "./use-workflow-move-preview-revision";

const TASK_ID = "task-1";
const WORKFLOW_ID = "workflow-1";
const STEP_ID = "step-2";

function stateWithProfile(enabled: boolean) {
  return {
    connection: { status: "connected" },
    workspaceContextGeneration: 1,
    kanban: { workflowId: WORKFLOW_ID, steps: [], tasks: [] },
    kanbanMulti: { snapshots: {} },
    workflows: { items: [] },
    taskSessions: { items: {} },
    taskSessionsByTask: { itemsByTaskId: {}, loadedByTaskId: {} },
    agentProfiles: { items: [{ id: "profile-draft", label: "Haiku", enabled }] },
    settingsAgents: { items: [] },
  } as unknown as AppState;
}

function revision(enabled: boolean, draftProfileId?: string) {
  return getWorkflowMovePreviewRevision(
    stateWithProfile(enabled),
    TASK_ID,
    WORKFLOW_ID,
    STEP_ID,
    draftProfileId,
  );
}

it("follows changes to the drafted agent profile only while it is drafted", () => {
  expect(revision(false, "profile-draft")).not.toBe(revision(true, "profile-draft"));
  expect(revision(false)).toBe(revision(true));
});

it("changes when the recorded rules, initial agent, or saved choice change", () => {
  const step = { step_id: STEP_ID, profile_id: "profile-1" };
  const binding = { step_id: STEP_ID, source_profile_id: "a", replacement_profile_id: "b" };
  const pin = (extra: object) => ({
    workflowProfileSnapshot: {
      workflow_id: WORKFLOW_ID,
      default_profile_id: "",
      steps: [{ ...step, ...extra }],
    },
  });
  const override = (extra: object) => ({
    workflowAgentOverrides: { workflow_id: WORKFLOW_ID, steps: [{ ...binding, ...extra }] },
  });
  const variants = [
    {},
    pin({}),
    pin({ agent_rules: [{ initial_agent_name: "codex", profile_id: "profile-2" }] }),
    { metadata: { workflow_initial_agent: { agent_name: "codex", workflow_step_id: "step-1" } } },
    override({}),
    override({ chosen: true }),
  ];
  const revisions = variants.map((variant) => {
    const state = stateWithProfile(true);
    const task = { id: TASK_ID, workflowId: WORKFLOW_ID, workflowStepId: "step-1", ...variant };
    state.kanban.tasks = [task as unknown as AppState["kanban"]["tasks"][number]];
    return getWorkflowMovePreviewRevision(state, TASK_ID, WORKFLOW_ID, STEP_ID);
  });
  expect(new Set(revisions).size).toBe(variants.length);
});
