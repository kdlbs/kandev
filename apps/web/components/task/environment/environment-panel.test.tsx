import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { RepositorySecretBinding } from "@/lib/types/http";
import type { TaskEnvironmentPendingView } from "@/lib/types/task-environment";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { EnvironmentPanel } from "./environment-panel";

let changeRepositoryBindings: ((bindings: RepositorySecretBinding[]) => void) | undefined;
const mockRepositories = vi.hoisted(() => ({
  current: [] as {
    id: string;
    name: string;
    secret_bindings?: RepositorySecretBinding[];
  }[],
  refresh: vi.fn(async () => {}),
}));

function StoreProbe() {
  const store = useAppStoreApi();
  changeRepositoryBindings = (bindings) => {
    mockRepositories.current[0].secret_bindings = bindings;
    const session = store.getState().taskSessions.items.session;
    store.setState(
      (state) =>
        ({
          taskSessions: {
            ...state.taskSessions,
            items: {
              ...state.taskSessions.items,
              session: { ...session },
            },
          },
        }) as never,
    );
  };
  return null;
}

vi.mock("@/components/routing/app-link", () => ({ default: "a" }));
vi.mock("@/components/task/new-session-dialog", () => ({
  NewSessionDialog: ({ taskId }: { taskId: string }) => (
    <div data-testid="new-session-dialog">{taskId}</div>
  ),
}));
vi.mock("@/lib/api/domains/secrets-api", () => ({
  listSecrets: vi.fn(async () => [
    { id: "secret", name: "Workspace secret", scope: "workspace", owner_kind: "user" },
  ]),
}));
vi.mock("@/app/actions/workspaces", () => ({
  getRepositoryActiveSessionCountAction: vi.fn(async () => ({ active_session_count: 0 })),
}));
vi.mock("@/hooks/domains/workspace/use-repositories", () => ({
  useRepositories: () => ({
    repositories: mockRepositories.current,
    isLoaded: true,
    refresh: mockRepositories.refresh,
  }),
}));
vi.mock("@/lib/ws/connection", () => ({
  getWebSocketClient: () => ({ on: () => () => {} }),
}));
vi.mock("./environment-remote", () => ({
  loadEnvironmentPending: vi.fn(() => new Promise(() => {})),
  loadRemoteEnvironment: vi.fn(() => new Promise(() => {})),
}));
vi.mock("./environment-profiles", () => ({
  loadExecutorProfileSource: vi.fn(async () => ({
    status: "ready",
    name: "Executor profile",
    envVars: [{ key: "EXECUTOR_KEY", value: "value" }],
  })),
  loadAgentProfileSource: vi.fn(async () => ({
    status: "ready",
    name: "Agent profile",
    envVars: [{ key: "AGENT_KEY", value: "value" }],
  })),
}));

const STATUS_TEST_ID = "env-pending-status";
const STATUS_ATTRIBUTE = "data-status";
const SESSION_ID = "session";
const TASK_ID = "task";

const freshness = {
  status: "ready" as const,
  environment: true,
  recorded: true,
  untracked: false,
  keys: [],
  identity: "environment:execution",
  lastKnownPending: false,
};

function renderPanelWithPending(pending: TaskEnvironmentPendingView) {
  mockRepositories.current = [];
  render(
    <TooltipProvider>
      <StateProvider
        initialState={
          {
            tasks: { activeSessionId: SESSION_ID, activeTaskId: TASK_ID },
            taskSessions: {
              items: {
                [SESSION_ID]: {
                  id: SESSION_ID,
                  task_id: TASK_ID,
                  state: "running",
                  task_environment_id: "environment",
                  worktrees: [],
                },
              },
            },
            environmentFreshnessBySession: { [SESSION_ID]: pending },
            kanban: { tasks: [{ id: TASK_ID, repositories: [] }] },
            workspaces: {
              activeId: "workspace",
              items: [{ id: "workspace", scopes: [] }],
            },
          } as never
        }
      >
        <EnvironmentPanel />
      </StateProvider>
    </TooltipProvider>,
  );
}

afterEach(() => cleanup());

describe("EnvironmentPanel freshness status", () => {
  it("shows verified current status only after a matching comparison", async () => {
    renderPanelWithPending(freshness);

    const status = await screen.findByTestId(STATUS_TEST_ID);
    expect(status.getAttribute(STATUS_ATTRIBUTE)).toBe("current");
    expect(screen.getByTestId("env-current-environment")).toBeTruthy();
  });

  it("shows unknown and Retry instead of presenting a failed record as current", async () => {
    renderPanelWithPending({
      ...freshness,
      status: "unavailable",
      recorded: false,
      lastKnownPending: true,
    });

    const status = await screen.findByTestId(STATUS_TEST_ID);
    expect(status.getAttribute(STATUS_ATTRIBUTE)).toBe("unknown");
    expect(screen.getByTestId("env-pending-unavailable")).toBeTruthy();
    expect(screen.getByTestId("env-retry-pending")).toBeTruthy();
    expect(screen.queryByTestId("env-apply-notice")).toBeNull();
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-010.5
  it("explains an untracked environment without offering a retry that cannot help", async () => {
    renderPanelWithPending({ ...freshness, recorded: false, untracked: true });

    expect((await screen.findByTestId(STATUS_TEST_ID)).getAttribute(STATUS_ATTRIBUTE)).toBe(
      "untracked",
    );
    expect(screen.getByTestId("env-pending-untracked").textContent).toBe(
      "Change tracking is off for this session.",
    );
    expect(screen.queryByTestId("env-status-details")).toBeNull();
    fireEvent.click(screen.getByTestId("env-status-why"));
    expect(screen.getByTestId("env-status-details").textContent).toContain("Reset environment");
    fireEvent.click(screen.getByTestId("env-new-session"));
    expect(screen.getByTestId("new-session-dialog").textContent).toBe(TASK_ID);
    expect(screen.queryByTestId("env-retry-pending")).toBeNull();
    expect(screen.queryByTestId("env-pending-unavailable")).toBeNull();
    expect(screen.queryByTestId("env-current-environment")).toBeNull();
  });

  // @covers AC-WORKSPACES-TASK-ENV-MANAGER-008.5
  it("labels each Settings destination in the toolbar with visible text", async () => {
    renderPanelWithPending(freshness);

    const toolbar = await screen.findByTestId("env-toolbar");
    const links = toolbar.querySelectorAll("a");
    expect([...links].map((link) => link.textContent?.trim())).toEqual([
      "Workspace secrets",
      "Global secrets",
    ]);
  });

  it("shows the distinct no-environment state before the session is provisioned", async () => {
    renderPanelWithPending({ ...freshness, environment: false, recorded: false });

    expect((await screen.findByTestId(STATUS_TEST_ID)).getAttribute(STATUS_ATTRIBUTE)).toBe(
      "no_environment",
    );
    expect(screen.getByTestId("env-fresh-environment")).toBeTruthy();
  });

  it("shows unknown and Retry after a failed refresh from no-environment", async () => {
    renderPanelWithPending({
      ...freshness,
      status: "unavailable",
      environment: false,
      recorded: false,
    });

    const status = await screen.findByTestId(STATUS_TEST_ID);
    expect(status.getAttribute(STATUS_ATTRIBUTE)).toBe("unknown");
    expect(screen.getByTestId("env-pending-unavailable")).toBeTruthy();
    expect(screen.getByTestId("env-retry-pending")).toBeTruthy();
    expect(screen.queryByTestId("env-fresh-environment")).toBeNull();
  });
});

describe("EnvironmentPanel source inventory", () => {
  it("mounts the two-repository and profile inventory from task state", async () => {
    const repository = (id: string, position: number) => ({
      id: `task-${id}`,
      repository_id: id,
      position,
      workspace_relative_path: position === 0 ? "" : id,
      base_branch: "main",
    });
    const repositories = [
      {
        id: "repo-1",
        name: "First repository",
        secret_bindings: [{ key: "REPOSITORY_KEY", secret_id: "secret" }],
      },
      {
        id: "repo-2",
        name: "Second repository",
        secret_bindings: [{ key: "REPOSITORY_KEY", secret_id: "secret" }],
      },
    ];
    mockRepositories.current = structuredClone(repositories);
    render(
      <TooltipProvider>
        <StateProvider
          initialState={
            {
              tasks: { activeSessionId: SESSION_ID, activeTaskId: TASK_ID },
              taskSessions: {
                items: {
                  [SESSION_ID]: {
                    id: SESSION_ID,
                    task_id: TASK_ID,
                    state: "running",
                    task_environment_id: "environment",
                    agent_profile_id: "agent",
                    executor_profile_id: "executor",
                    worktrees: [],
                  },
                },
              },
              kanban: {
                tasks: [
                  {
                    id: TASK_ID,
                    workspaceId: "workspace",
                    repositories: [repository("repo-1", 0), repository("repo-2", 1)],
                  },
                ],
              },
              repositories: {
                itemsByWorkspaceId: { workspace: repositories },
                loadedByWorkspaceId: { workspace: true },
              },
              workspaces: {
                activeId: "workspace",
                items: [{ id: "workspace", scopes: [] }],
              },
            } as never
          }
        >
          <StoreProbe />
          <EnvironmentPanel />
        </StateProvider>
      </TooltipProvider>,
    );

    expect(await screen.findByTestId("environment-panel")).toBeTruthy();
    await waitFor(() => {
      expect(screen.getByTestId("env-group-repository-repo-1")).toBeTruthy();
      expect(screen.getByTestId("env-group-repository-repo-2")).toBeTruthy();
      expect(screen.getByTestId("env-binding-repo-1-REPOSITORY_KEY")).toBeTruthy();
      expect(screen.getByTestId("env-binding-repo-2-REPOSITORY_KEY")).toBeTruthy();
      expect(screen.getByTestId("env-agent_profile-AGENT_KEY")).toBeTruthy();
      expect(screen.getByTestId("env-executor_profile-EXECUTOR_KEY")).toBeTruthy();
    });

    act(() => {
      changeRepositoryBindings?.([
        { key: "REPOSITORY_KEY", secret_id: "secret" },
        { key: "ADDED_AFTER_LOAD", secret_id: "secret" },
      ]);
    });

    expect(await screen.findByTestId("env-binding-repo-1-ADDED_AFTER_LOAD")).toBeTruthy();
  });
});
