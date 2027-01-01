import { act, cleanup, render } from "@testing-library/react";
import type { StoreApi } from "zustand";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { AppState } from "@/lib/state/store";

const shellRenderCounts = vi.hoisted(() => new Map<string, number>());

vi.mock("@/components/kanban-card-content", () => ({
  KanbanCardShell: ({ task }: { task: { id: string } }) => {
    shellRenderCounts.set(task.id, (shellRenderCounts.get(task.id) ?? 0) + 1);
    return <div data-testid={`card-shell-${task.id}`} />;
  },
}));

import { KanbanCard } from "./kanban-card";
import { StateProvider, useAppStoreApi } from "./state-provider";
import { ToastProvider } from "./toast-provider";
import { defaultState } from "@/lib/state/default-state";
import type { KanbanState } from "@/lib/state/slices/kanban/types";
import { resolveTaskRepositoryChips, type Task } from "./kanban-card";
import { repositoryId, workspaceId, type Repository } from "@/lib/types/http";

const WORKSPACE_ID = "workspace-1";
const WORKFLOW_A = "workflow-a";
const WORKFLOW_B = "workflow-b";
const STEP_A = { id: "step-a", title: "Todo", color: "bg-blue-500", position: 0 };
const STEP_B = { id: "step-b", title: "Todo", color: "bg-blue-500", position: 0 };
const TASK_A: KanbanState["tasks"][number] = {
  id: "task-a",
  workflowId: WORKFLOW_A,
  title: "Task A",
  workflowStepId: STEP_A.id,
  position: 0,
};
const TASK_B: KanbanState["tasks"][number] = {
  id: "task-b",
  workflowId: WORKFLOW_B,
  title: "Task B",
  workflowStepId: STEP_B.id,
  position: 0,
};

function StoreCapture({ holder }: { holder: { current: StoreApi<AppState> | null } }) {
  holder.current = useAppStoreApi();
  return null;
}

beforeEach(() => shellRenderCounts.clear());
afterEach(cleanup);

describe("KanbanCard render isolation", () => {
  it("does not rerender when a task in another workflow updates", () => {
    const holder: { current: StoreApi<AppState> | null } = { current: null };
    render(
      <ToastProvider>
        <StateProvider
          initialState={{
            workspaces: { ...defaultState.workspaces, activeId: WORKSPACE_ID },
            workflows: {
              activeId: null,
              items: [
                { id: WORKFLOW_A, workspaceId: WORKSPACE_ID, name: "Workflow A" },
                { id: WORKFLOW_B, workspaceId: WORKSPACE_ID, name: "Workflow B" },
              ],
            },
            kanbanMulti: {
              isLoading: false,
              orderRevisionByStepId: {},
              pendingReorderBandKeys: {},
              withheldReorderByBandKey: {},
              snapshots: {
                [WORKFLOW_A]: {
                  workflowId: WORKFLOW_A,
                  workflowName: "Workflow A",
                  steps: [STEP_A],
                  tasks: [TASK_A],
                },
                [WORKFLOW_B]: {
                  workflowId: WORKFLOW_B,
                  workflowName: "Workflow B",
                  steps: [STEP_B],
                  tasks: [TASK_B],
                },
              },
            },
          }}
        >
          <StoreCapture holder={holder} />
          <KanbanCard
            task={TASK_A}
            workspaceId={WORKSPACE_ID}
            steps={[STEP_A]}
            externalLinkAvailability={{ jira: false, linear: false, sentry: false }}
          />
        </StateProvider>
      </ToastProvider>,
    );

    const store = holder.current;
    if (!store) throw new Error("Store was not captured");
    act(() => {
      store.getState().updateMultiTask(WORKFLOW_B, { ...TASK_B, title: "Updated Task B" });
    });

    expect(shellRenderCounts.get(TASK_A.id)).toBe(1);
  });
});

function repo(overrides: Partial<Repository>): Repository {
  return {
    id: repositoryId("repo-1"),
    workspace_id: workspaceId("workspace-1"),
    name: "",
    source_type: "github",
    local_path: "/home/carlos/.kandev/repos/NBCUDTC/olisipo-jenkins-job-dsl",
    provider: "github",
    provider_repo_id: "123",
    provider_owner: "NBCUDTC",
    provider_name: "olisipo-jenkins-job-dsl",
    default_branch: "main",
    scripts: [],
    worktree_branch_prefix: "",
    pull_before_worktree: false,
    setup_script: "",
    cleanup_script: "",
    dev_script: "",
    copy_files: "",
    created_at: "",
    updated_at: "",
    ...overrides,
  };
}

function task(overrides: Partial<Task>): Task {
  return {
    id: "task-1",
    title: "Review Pull Request",
    workflowStepId: "step-1",
    repositoryId: "repo-1",
    repositories: [],
    ...overrides,
  };
}

describe("resolveTaskRepositoryChips", () => {
  it("uses the provider owner/name slug instead of the local clone path", () => {
    expect(resolveTaskRepositoryChips(task({}), [repo({})])).toEqual([
      {
        label: "NBCUDTC/olisipo-jenkins-job-dsl",
        path: "~/.kandev/repos/NBCUDTC/olisipo-jenkins-job-dsl",
      },
    ]);
  });

  it("falls back to the configured repository name for local repos", () => {
    expect(
      resolveTaskRepositoryChips(task({}), [
        repo({
          name: "olisipo-jenkins-job-dsl",
          source_type: "local",
          provider: "",
          provider_repo_id: "",
          provider_owner: "",
          provider_name: "",
        }),
      ]),
    ).toEqual([
      {
        label: "olisipo-jenkins-job-dsl",
        path: "~/.kandev/repos/NBCUDTC/olisipo-jenkins-job-dsl",
      },
    ]);
  });

  it("keeps multiple repositories in task order", () => {
    expect(
      resolveTaskRepositoryChips(
        task({
          repositoryId: "repo-1",
          repositories: [
            { id: "link-2", repository_id: "repo-2", position: 2 },
            { id: "link-1", repository_id: "repo-1", position: 1 },
          ],
        }),
        [
          repo({}),
          repo({
            id: repositoryId("repo-2"),
            local_path: "/home/carlos/src/api",
            provider_owner: "NBCUDTC",
            provider_name: "api",
          }),
        ],
      ),
    ).toEqual([
      {
        label: "NBCUDTC/olisipo-jenkins-job-dsl",
        path: "~/.kandev/repos/NBCUDTC/olisipo-jenkins-job-dsl",
      },
      { label: "NBCUDTC/api", path: "~/src/api" },
    ]);
  });

  it("renders no repo chips for repo-less local-folder tasks", () => {
    expect(
      resolveTaskRepositoryChips(
        task({
          repositoryId: undefined,
          repositories: [],
        }),
        [repo({})],
      ),
    ).toEqual([]);
  });

  it("renders no repo chips when the task has no repository information", () => {
    expect(resolveTaskRepositoryChips(task({ repositoryId: undefined }), [])).toEqual([]);
  });
});
