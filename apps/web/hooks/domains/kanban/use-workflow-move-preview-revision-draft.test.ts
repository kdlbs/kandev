import { expect, it } from "vitest";
import type { AppState } from "@/lib/state/store";
import { getWorkflowMovePreviewRevision } from "./use-workflow-move-preview-revision";

function stateWithProfile(enabled: boolean) {
  return {
    connection: { status: "connected" },
    workspaceContextGeneration: 1,
    kanban: { workflowId: "workflow-1", steps: [], tasks: [] },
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
    "task-1",
    "workflow-1",
    "step-2",
    draftProfileId,
  );
}

it("follows changes to the drafted agent profile only while it is drafted", () => {
  expect(revision(false, "profile-draft")).not.toBe(revision(true, "profile-draft"));
  expect(revision(false)).toBe(revision(true));
});
