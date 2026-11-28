import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useStore } from "zustand";
import { createAppStore, type AppState } from "@/lib/state/store";
import type { Task } from "@/lib/types/http";
import { useTaskWorkspaceMove } from "./use-task-workspace-move";

const api = vi.hoisted(() => ({
  fetchTask: vi.fn(),
  listWorkflows: vi.fn(),
  fetchWorkflowSnapshot: vi.fn(),
  fetchTaskTransferCompatibility: vi.fn(),
}));
vi.mock("@/lib/api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api")>()),
  ...api,
}));

let store: ReturnType<typeof createAppStore>;
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: AppState) => unknown) => useStore(store, selector),
  useAppStoreApi: () => store,
}));

const task = {
  id: "task-1",
  workspace_id: "ws-a",
  workflow_id: "wf-a",
  workflow_step_id: "step-a",
  title: "Move me",
  updated_at: "2026-11-01T10:00:00Z",
} as Task;

function workspace(id: string) {
  return { id, name: id, owner_id: "owner", created_at: "", updated_at: "" };
}

function flow(id: string, workspaceId: string) {
  return { id, workspace_id: workspaceId, name: id };
}

function step(id: string, position: number) {
  return { id, name: id, position, color: "" };
}

function useStoreWith(workspaceIds: string[]) {
  store = createAppStore({ workspaces: { activeId: "ws-a", items: workspaceIds.map(workspace) } });
}

function render() {
  return renderHook(() =>
    useTaskWorkspaceMove({ open: true, taskId: "task-1", workspaceId: "ws-a" }),
  );
}

function compatibleSteps(byWorkflow: Record<string, string[]>) {
  api.fetchTaskTransferCompatibility.mockResolvedValue({
    compatible_step_ids_by_workflow: byWorkflow,
  });
}

beforeEach(() => {
  vi.clearAllMocks();
  window.sessionStorage.clear();
  useStoreWith(["ws-a", "ws-b", "ws-c"]);
  api.fetchTask.mockResolvedValue(task);
  api.listWorkflows.mockImplementation(async (workspaceId: string) => ({
    workflows:
      workspaceId === "ws-b"
        ? [flow("wf-b", workspaceId), flow("wf-b2", workspaceId)]
        : [flow(`wf-${workspaceId.slice(3)}`, workspaceId)],
  }));
  api.fetchWorkflowSnapshot.mockImplementation(async (workflowId: string) => ({
    workflow: { id: workflowId, name: workflowId, workspace_id: "ws" },
    steps: [step(`${workflowId}-first`, 0), step(`${workflowId}-later`, 1)],
    tasks: [],
  }));
  compatibleSteps({
    "wf-b": ["wf-b-first", "wf-b-later"],
    "wf-b2": ["wf-b2-first", "wf-b2-later"],
    "wf-c": ["wf-c-first", "wf-c-later"],
  });
});

describe("single-option pre-selection", () => {
  it("pre-selects each level with one option, starting with the workspace at open", async () => {
    useStoreWith(["ws-a", "ws-c"]);
    api.fetchWorkflowSnapshot.mockImplementation(async (workflowId: string) => ({
      workflow: { id: workflowId, name: workflowId, workspace_id: "ws-c" },
      steps: [step(`${workflowId}-only`, 0)],
      tasks: [],
    }));
    compatibleSteps({ "wf-c": ["wf-c-only"] });
    const hook = render();
    await waitFor(() => expect(hook.result.current.selectedStepId).toBe("wf-c-only"));
    expect(hook.result.current.selectedWorkspaceId).toBe("ws-c");
    expect(hook.result.current.selectedWorkflowId).toBe("wf-c");
    expect(hook.result.current.canSubmit).toBe(true);
  });

  it("re-evaluates the next level after each choice and leaves several options unchosen", async () => {
    const hook = render();
    await waitFor(() => expect(hook.result.current.taskStatus).toBe("success"));
    expect(hook.result.current.selectedWorkspaceId).toBe("");

    act(() => hook.result.current.changeWorkspace("ws-c"));
    await waitFor(() => expect(hook.result.current.selectedWorkflowId).toBe("wf-c"));
    await waitFor(() => expect(hook.result.current.stepsStatus).toBe("success"));
    expect(hook.result.current.selectedStepId).toBe("");

    act(() => hook.result.current.changeWorkspace("ws-b"));
    await waitFor(() => expect(hook.result.current.workflows).toHaveLength(2));
    expect(hook.result.current.selectedWorkflowId).toBe("");
  });
});

describe("compatibility greying", () => {
  it("greys out incompatible steps and pre-selects the only compatible one", async () => {
    compatibleSteps({ "wf-c": ["wf-c-later"] });
    const hook = render();
    await waitFor(() => expect(hook.result.current.taskStatus).toBe("success"));
    act(() => hook.result.current.changeWorkspace("ws-c"));
    await waitFor(() => expect(hook.result.current.selectedStepId).toBe("wf-c-later"));
    expect([...hook.result.current.incompatibleStepIds]).toEqual(["wf-c-first"]);
    expect(api.fetchTaskTransferCompatibility).toHaveBeenCalledWith("task-1", "ws-c");
  });

  it("greys out workflows without a compatible step and pre-selects the only one left", async () => {
    compatibleSteps({ "wf-b": [], "wf-b2": ["wf-b2-first"] });
    const hook = render();
    await waitFor(() => expect(hook.result.current.taskStatus).toBe("success"));
    act(() => hook.result.current.changeWorkspace("ws-b"));
    await waitFor(() => expect(hook.result.current.selectedWorkflowId).toBe("wf-b2"));
    expect([...hook.result.current.incompatibleWorkflowIds]).toEqual(["wf-b"]);
    await waitFor(() => expect(hook.result.current.selectedStepId).toBe("wf-b2-first"));
  });

  it("reports a workspace with no compatible workflow and selects nothing", async () => {
    compatibleSteps({ "wf-c": [] });
    const hook = render();
    await waitFor(() => expect(hook.result.current.taskStatus).toBe("success"));
    act(() => hook.result.current.changeWorkspace("ws-c"));
    await waitFor(() => expect(hook.result.current.noCompatibleWorkflow).toBe(true));
    expect(hook.result.current.selectedWorkflowId).toBe("");
  });

  it("keeps every option selectable when the advisory read fails", async () => {
    api.fetchTaskTransferCompatibility.mockRejectedValue(new Error("unavailable"));
    const hook = render();
    await waitFor(() => expect(hook.result.current.taskStatus).toBe("success"));
    act(() => hook.result.current.changeWorkspace("ws-c"));
    await waitFor(() => expect(hook.result.current.selectedWorkflowId).toBe("wf-c"));
    await waitFor(() => expect(hook.result.current.stepsStatus).toBe("success"));
    expect(hook.result.current.incompatibleStepIds.size).toBe(0);
    expect(hook.result.current.selectedStepId).toBe("");
  });
});
