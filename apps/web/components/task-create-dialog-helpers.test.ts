import { describe, expect, it, vi, beforeEach } from "vitest";
import {
  activatePlanMode,
  autoSelectBranch,
  buildCreateTaskPayload,
  buildRepositoriesPayload,
  computeIsTaskStarted,
  computeRunnerEditable,
  computeRunnerIneligibleReason,
  findUnresolvedProviderRemote,
  resolveInitialWorkspaceLayout,
  resolveInitialWorkspaceLayoutMode,
  resolveSelectedExecutorType,
  shouldShowTaskTitleField,
  validateCreateInputs,
} from "./task-create-dialog-helpers";
import { createAppStore } from "@/lib/state/store";
import { useContextFilesStore } from "@/lib/state/context-files-store";
import type { TaskRemoteRepoRow } from "./task-create-dialog-types";
const STORAGE_KEYS = { LAST_BRANCH: "kandev.dialog.lastBranch" } as const;

// The agent-bearing fields every buildCreateTaskPayload case needs but none of
// them is asserting; each test spreads these and overrides only what it checks.
const AGENT_PAYLOAD_DEFAULTS = {
  workspaceId: "ws-1",
  effectiveWorkflowId: "wf-1",
  repositoriesPayload: [],
  agentProfileId: "agent-1",
  executorId: "executor-1",
  executorProfileId: "profile-1",
  withAgent: true,
};

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
  useContextFilesStore.setState({ filesBySessionId: {} });
});

describe("autoSelectBranch", () => {
  const branches = [
    { name: "main", type: "local" as const },
    { name: "feature", type: "local" as const },
  ];

  it("prefers a store-backed branch over a divergent localStorage branch", () => {
    const setBranch = vi.fn();
    localStorage.setItem(STORAGE_KEYS.LAST_BRANCH, JSON.stringify("feature"));

    autoSelectBranch(branches, setBranch, { lastUsedBranch: "main" });

    expect(setBranch).toHaveBeenCalledWith("main");
  });

  it("uses the backend last-used branch before settings finish loading", () => {
    const setBranch = vi.fn();

    autoSelectBranch(branches, setBranch, {
      lastUsedBranch: "feature",
      userSettingsLoaded: false,
    });

    expect(setBranch).toHaveBeenCalledWith("feature");
  });

  it("uses the backend last-used branch when browser storage is stale", () => {
    const setBranch = vi.fn();
    localStorage.setItem(STORAGE_KEYS.LAST_BRANCH, JSON.stringify("deleted"));

    autoSelectBranch(branches, setBranch, {
      lastUsedBranch: "feature",
      userSettingsLoaded: true,
    });

    expect(setBranch).toHaveBeenCalledWith("feature");
  });

  it("defers preferred fallback while user settings are still loading", () => {
    const setBranch = vi.fn();

    autoSelectBranch(branches, setBranch, { userSettingsLoaded: false });

    expect(setBranch).not.toHaveBeenCalled();
  });

  it("falls back to preferred branch after user settings have loaded without a valid last-used branch", () => {
    const setBranch = vi.fn();

    autoSelectBranch(branches, setBranch, { userSettingsLoaded: true });

    expect(setBranch).toHaveBeenCalledWith("main");
  });

  it("ignores a stale localStorage branch after user settings have loaded", () => {
    const setBranch = vi.fn();
    localStorage.setItem(STORAGE_KEYS.LAST_BRANCH, JSON.stringify("feature"));

    autoSelectBranch(branches, setBranch, { userSettingsLoaded: true });

    expect(setBranch).toHaveBeenCalledWith("main");
  });

  it("matches remote branch display names for store-backed last-used branch", () => {
    const setBranch = vi.fn();

    autoSelectBranch([{ name: "feature", type: "remote" as const, remote: "origin" }], setBranch, {
      lastUsedBranch: "origin/feature",
      userSettingsLoaded: true,
    });

    expect(setBranch).toHaveBeenCalledWith("origin/feature");
  });

  it("does not pick a branch from an empty branch list", () => {
    const setBranch = vi.fn();

    autoSelectBranch([], setBranch, { lastUsedBranch: "main", userSettingsLoaded: true });

    expect(setBranch).not.toHaveBeenCalled();
  });
});

describe("autoSelectBranch saved base branch", () => {
  // Repository-set rows carry the set's saved base. The global last-used
  // branch usually belongs to a different repository, so the saved base must
  // outrank it instead of falling through to the local main/master default.
  const SAVED_BASE = "origin/develop";
  const branches = [
    { name: "master", type: "local" as const },
    { name: "develop", type: "remote" as const, remote: "origin" },
  ];

  it("prefers the saved base over a last-used branch missing from this repository", () => {
    const setBranch = vi.fn();

    autoSelectBranch(branches, setBranch, {
      savedBaseBranch: SAVED_BASE,
      lastUsedBranch: "origin/feature/develop",
      userSettingsLoaded: true,
    });

    expect(setBranch).toHaveBeenCalledWith(SAVED_BASE);
  });

  it("prefers the saved base over a selectable last-used branch", () => {
    const setBranch = vi.fn();

    autoSelectBranch(branches, setBranch, {
      savedBaseBranch: SAVED_BASE,
      lastUsedBranch: "master",
      userSettingsLoaded: true,
    });

    expect(setBranch).toHaveBeenCalledWith(SAVED_BASE);
  });

  it("falls back to the last-used branch when the saved base is not selectable", () => {
    const setBranch = vi.fn();

    autoSelectBranch(branches, setBranch, {
      savedBaseBranch: "origin/missing",
      lastUsedBranch: "master",
      userSettingsLoaded: true,
    });

    expect(setBranch).toHaveBeenCalledWith("master");
  });

  it("selects the saved base while user settings are still loading", () => {
    const setBranch = vi.fn();

    autoSelectBranch(branches, setBranch, {
      savedBaseBranch: SAVED_BASE,
      userSettingsLoaded: false,
    });

    expect(setBranch).toHaveBeenCalledWith(SAVED_BASE);
  });

  it("keeps the preferred fallback when no saved base is set", () => {
    const setBranch = vi.fn();

    autoSelectBranch(branches, setBranch, { userSettingsLoaded: true });

    expect(setBranch).toHaveBeenCalledWith("master");
  });
});

describe("computeIsTaskStarted", () => {
  it("keeps the Start action for a watched review waiting in an active workflow step", () => {
    expect(computeIsTaskStarted(true, { state: "REVIEW", manualStartRequired: true })).toBe(false);
    expect(computeIsTaskStarted(true, { state: "REVIEW" })).toBe(true);
  });
});

describe("computeRunnerEditable", () => {
  it("is always editable in create mode, regardless of any editingTask", () => {
    expect(computeRunnerEditable(false)).toBe(true);
    expect(computeRunnerEditable(false, { runnerEditable: false })).toBe(true);
  });

  it("defers to the projected verdict in edit mode", () => {
    expect(computeRunnerEditable(true, { runnerEditable: true })).toBe(true);
    expect(computeRunnerEditable(true, { runnerEditable: false })).toBe(false);
  });

  // AC-TASKS-RUNNER-SWITCH-004.3: never decide editability from workflow
  // state — computeRunnerEditable doesn't even accept a `state` field.
  it("fails closed when the projection is absent", () => {
    expect(computeRunnerEditable(true, {})).toBe(false);
    expect(computeRunnerEditable(true, null)).toBe(false);
    expect(computeRunnerEditable(true, undefined)).toBe(false);
  });
});

describe("computeRunnerIneligibleReason", () => {
  it("returns the projected reason", () => {
    expect(computeRunnerIneligibleReason({ runnerIneligibleReason: "session_exists" })).toBe(
      "session_exists",
    );
  });

  it("falls back to evaluation_unavailable when absent", () => {
    expect(computeRunnerIneligibleReason({})).toBe("evaluation_unavailable");
    expect(computeRunnerIneligibleReason(null)).toBe("evaluation_unavailable");
  });
});

describe("shouldShowTaskTitleField", () => {
  it.each([
    {
      name: "started edit",
      isCreateMode: false,
      isEditMode: true,
      isTaskStarted: true,
      expected: true,
    },
    {
      name: "new task",
      isCreateMode: true,
      isEditMode: false,
      isTaskStarted: false,
      expected: true,
    },
    {
      name: "create from running task",
      isCreateMode: true,
      isEditMode: false,
      isTaskStarted: true,
      expected: false,
    },
    {
      name: "session",
      isCreateMode: false,
      isEditMode: false,
      isTaskStarted: false,
      expected: false,
    },
  ])(
    "returns $expected for $name mode",
    ({ isCreateMode, isEditMode, isTaskStarted, expected }) => {
      expect(shouldShowTaskTitleField(isCreateMode, isEditMode, isTaskStarted)).toBe(expected);
    },
  );
});

describe("buildRepositoriesPayload — inspected provider repository", () => {
  it("sends the exact inspected clone URL and complete Data Center descriptor", () => {
    const remoteRow = {
      key: "remote-0",
      url: "https://bitbucket.example.test/bitbucket/projects/PLATFORM/repos/web/pull-requests/42",
      remoteUrl: "https://bitbucket.example.test/bitbucket/scm/PLATFORM/web.git",
      branch: "feature/dc",
      source: "paste",
      provider: "bitbucket",
      providerHost: "https://bitbucket.example.test/bitbucket",
      providerRepoId: "web-42",
      providerOwner: "PLATFORM",
      providerName: "web",
      prNumber: 42,
      prBaseBranch: "main",
      prHeadBranch: "feature/dc",
    } as unknown as TaskRemoteRepoRow;

    const payload = buildRepositoriesPayload({
      useRemote: true,
      remoteRepos: [remoteRow],
      repositories: [],
      discoveredRepositories: [],
    });

    expect(payload).toEqual([
      expect.objectContaining({
        repository_id: "",
        remote_url: "https://bitbucket.example.test/bitbucket/scm/PLATFORM/web.git",
        provider: "bitbucket",
        provider_host: "https://bitbucket.example.test/bitbucket",
        provider_repo_id: "web-42",
        provider_owner: "PLATFORM",
        provider_name: "web",
        base_branch: "main",
        checkout_branch: "feature/dc",
        pr_number: 42,
      }),
    ]);
    expect(payload[0]).not.toHaveProperty("github_url");
  });
});

describe("findUnresolvedProviderRemote", () => {
  it("blocks a plugin URL until inspection attaches provider identity", () => {
    const row = {
      key: "remote-0",
      url: "https://bitbucket.example.test/projects/TEAM/repos/app",
      branch: "",
      source: "paste",
    } as TaskRemoteRepoRow;
    const matches = (url: string) => url.includes("bitbucket.example.test");

    expect(findUnresolvedProviderRemote([row], matches)).toBe(row);
    expect(findUnresolvedProviderRemote([{ ...row, provider: "bitbucket" }], matches)).toBeNull();
  });
});

describe("auto-title creation helpers", () => {
  const base = {
    trimmedTitle: "Task",
    workspaceId: "ws-1",
    effectiveWorkflowId: "wf-1",
    repositories: [{ key: "repo-1", repositoryId: "repo-1", branch: "main" }],
    agentProfileId: "agent-1",
    noRepository: false,
  };

  it("requires a prompt instead of a title when auto-title mode is enabled", () => {
    expect(
      validateCreateInputs({ ...base, trimmedTitle: "", trimmedDescription: "", autoTitle: true }),
    ).toBe(false);
    expect(
      validateCreateInputs({
        ...base,
        trimmedTitle: "",
        trimmedDescription: "Describe the work",
        autoTitle: true,
      }),
    ).toBe(true);
  });

  it("blocks provider-owned rows while allowing anonymous pasted remote URLs", () => {
    const pickerRow = {
      key: "remote-1",
      url: "https://bitbucket.example.test/acme/app",
      branch: "main",
      source: "picker" as const,
      provider: "bitbucket",
    } as TaskRemoteRepoRow;
    const pastedRow = { ...pickerRow, source: "paste" as const };
    const anonymousPastedRow = { ...pastedRow, provider: undefined };

    expect(
      validateCreateInputs({
        ...base,
        repositories: [],
        selections: [{ kind: "remote", ...pickerRow }],
        remoteProviderReadiness: { bitbucket: "unavailable" },
      }),
    ).toBe(false);
    expect(
      validateCreateInputs({
        ...base,
        repositories: [],
        selections: [{ kind: "remote", ...pastedRow }],
        remoteProviderReadiness: { bitbucket: "unavailable" },
      }),
    ).toBe(false);
    expect(
      validateCreateInputs({
        ...base,
        repositories: [],
        selections: [{ kind: "remote", ...anonymousPastedRow }],
        remoteProviderReadiness: { bitbucket: "unavailable" },
      }),
    ).toBe(true);
  });

  it("omits the manual title and opts into backend provisional naming", () => {
    const payload = buildCreateTaskPayload({
      ...AGENT_PAYLOAD_DEFAULTS,
      trimmedTitle: "ignored",
      trimmedDescription: "Fix the login flow",
      autoTitle: true,
    });

    expect(payload).toMatchObject({ auto_title: true });
    expect(payload).not.toHaveProperty("title");
  });

  it("includes autopilot only when the create form opts in", () => {
    const payload = buildCreateTaskPayload({
      ...AGENT_PAYLOAD_DEFAULTS,
      trimmedTitle: "Autonomous task",
      trimmedDescription: "Run the migration",
      autopilot: true,
    });

    expect(payload.autopilot).toBe(true);
  });

  it("keeps autopilot off when the create form does not opt in", () => {
    const payload = buildCreateTaskPayload({
      ...AGENT_PAYLOAD_DEFAULTS,
      trimmedTitle: "Manual task",
      trimmedDescription: "Run the migration",
      autopilot: false,
    });

    expect(payload.autopilot).toBeUndefined();
  });
});

describe("buildCreateTaskPayload dependencies", () => {
  const base = {
    ...AGENT_PAYLOAD_DEFAULTS,
    trimmedTitle: "Second step",
    trimmedDescription: "Runs after the first",
  };

  it("sends the selected predecessors as blocked_by", () => {
    const payload = buildCreateTaskPayload({ ...base, blockedBy: ["task-a", "task-b"] });
    expect(payload.blocked_by).toEqual(["task-a", "task-b"]);
  });

  it("omits blocked_by when nothing is selected", () => {
    expect(buildCreateTaskPayload({ ...base, blockedBy: [] }).blocked_by).toBeUndefined();
    expect(buildCreateTaskPayload(base).blocked_by).toBeUndefined();
  });

  it("sends related task selections as related_task_ids", () => {
    expect(
      buildCreateTaskPayload({ ...base, relatedTaskIds: ["task-c", "task-d"] }).related_task_ids,
    ).toEqual(["task-c", "task-d"]);
    expect(
      buildCreateTaskPayload({ ...base, relatedTaskIds: [] }).related_task_ids,
    ).toBeUndefined();
  });
});

describe("buildCreateTaskPayload priority", () => {
  const base = {
    ...AGENT_PAYLOAD_DEFAULTS,
    trimmedTitle: "Fix the bug",
    trimmedDescription: "",
  };

  it("submits the selected priority token", () => {
    expect(buildCreateTaskPayload({ ...base, priority: "critical" }).priority).toBe("critical");
  });

  it("defaults to medium when no priority is selected", () => {
    expect(buildCreateTaskPayload(base).priority).toBe("medium");
  });

  it("sends task-only workflow profile replacements and omits an empty map", () => {
    expect(
      buildCreateTaskPayload({
        ...base,
        workflowAgentOverrides: { "profile-luna": "profile-terra" },
      }).workflow_agent_overrides,
    ).toEqual({ "profile-luna": "profile-terra" });
    expect(buildCreateTaskPayload(base).workflow_agent_overrides).toBeUndefined();
  });
  it("submits MCP selections together with the selected initial workspace layout", () => {
    expect(
      buildCreateTaskPayload({
        ...base,
        initialWorkspaceLayout: "task_root",
        mcpServerIds: ["mcp-selected"],
      }),
    ).toMatchObject({
      initial_workspace_layout: "task_root",
      mcp_server_ids: ["mcp-selected"],
    });
  });
  it("submits explicit built-in consent atomically with task creation", () => {
    const preferences = {
      version: 1 as const,
      expected_workspace_policy_revision: 4,
      packages: { configuration: "on" as const, walkthroughs: "off" as const },
    };
    const builtinMCPPreferences = { workspaceId: base.workspaceId, preferences };
    const payload = buildCreateTaskPayload({ ...base, ...{ builtinMCPPreferences } });
    expect(payload).toHaveProperty("builtin_mcp_preferences", preferences);
    expect(buildCreateTaskPayload(base)).not.toHaveProperty("builtin_mcp_preferences");
    expect(() =>
      buildCreateTaskPayload({ ...base, workspaceId: "foreign", ...{ builtinMCPPreferences } }),
    ).toThrow();
  });
});

describe("initial workspace layout", () => {
  it("shows the opt-in for one worktree repository and preserves its choice", () => {
    const mode = resolveInitialWorkspaceLayoutMode({
      isCreateMode: true,
      isTaskStarted: false,
      noRepository: false,
      repositoryCount: 1,
      executorType: "worktree",
    });

    expect(mode).toBe("single-repository");
    expect(resolveInitialWorkspaceLayout({ requested: "task_root", mode })).toBe("task_root");
    expect(resolveInitialWorkspaceLayout({ requested: "repository", mode })).toBe("repository");
  });

  it("offers a parent layout for multi-repository Worktree tasks", () => {
    const mode = resolveInitialWorkspaceLayoutMode({
      isCreateMode: true,
      isTaskStarted: false,
      noRepository: false,
      repositoryCount: 2,
      executorType: "worktree",
    });

    expect(mode).toBe("multiple-repositories");
    expect(resolveInitialWorkspaceLayout({ requested: "repository", mode })).toBe("task_root");
  });

  it("omits the parent layout for multi-repository remote tasks", () => {
    const mode = resolveInitialWorkspaceLayoutMode({
      isCreateMode: true,
      isTaskStarted: false,
      noRepository: false,
      repositoryCount: 2,
      executorType: "ssh",
    });

    expect(mode).toBe("unavailable");
    expect(resolveInitialWorkspaceLayout({ requested: "task_root", mode })).toBeUndefined();
  });

  it.each([
    [
      "repositoryless",
      { noRepository: true, repositoryCount: 0, executorType: "worktree" as const },
    ],
    [
      "unsupported executor",
      { noRepository: false, repositoryCount: 1, executorType: "local" as const },
    ],
    [
      "editing",
      {
        noRepository: false,
        repositoryCount: 1,
        executorType: "worktree" as const,
        isCreateMode: false,
      },
    ],
  ])("omits the layout for %s tasks", (_name, input) => {
    const mode = resolveInitialWorkspaceLayoutMode({
      isCreateMode: true,
      isTaskStarted: false,
      ...input,
    });

    expect(mode).toBe("unavailable");
    expect(resolveInitialWorkspaceLayout({ requested: "task_root", mode })).toBeUndefined();
  });

  it("resolves a profile's executor type from its containing executor", () => {
    expect(
      resolveSelectedExecutorType(
        [
          {
            id: "executor-1",
            name: "Worktree",
            type: "worktree",
            status: "available",
            is_system: true,
            profiles: [{ id: "profile-1" }],
          } as never,
        ],
        "profile-1",
      ),
    ).toBe("worktree");
    expect(
      resolveSelectedExecutorType(
        [
          {
            id: "executor-1",
            name: "Worktree",
            type: "worktree",
            status: "available",
            is_system: true,
            profiles: [],
          } as never,
        ],
        "missing-profile",
      ),
    ).toBeNull();
  });
});

it("initializes a planning session without navigating when auto-focus is off", () => {
  const currentSessionId = "current-session";
  const backgroundSessionId = "session-plan";
  const store = createAppStore();
  const { setActiveDocument, setPlanMode, setActiveSession } = store.getState();
  setActiveSession("current-task", currentSessionId);
  setActiveDocument(currentSessionId, { type: "plan", taskId: "current-task" });
  setPlanMode(currentSessionId, false);
  useContextFilesStore.getState().addFile(currentSessionId, { path: "notes.md", name: "notes.md" });
  const currentTasks = store.getState().tasks;
  const currentDocument =
    store.getState().documentPanel.activeDocumentBySessionId[currentSessionId];
  const currentContext = useContextFilesStore.getState().filesBySessionId[currentSessionId];
  const router = {
    push: vi.fn(),
    replace: vi.fn(),
    back: vi.fn(),
    forward: vi.fn(),
    refresh: vi.fn(),
    prefetch: vi.fn(),
  };
  activatePlanMode({
    taskId: "task-plan",
    sessionId: backgroundSessionId,
    autoFocus: false,
    setActiveDocument,
    setPlanMode,
    router,
  });
  expect(store.getState().chatInput.planModeBySessionId[backgroundSessionId]).toBe(true);
  expect(store.getState().documentPanel.activeDocumentBySessionId[backgroundSessionId]).toEqual({
    type: "plan",
    taskId: "task-plan",
  });
  expect(useContextFilesStore.getState().filesBySessionId[backgroundSessionId]).toEqual([
    { path: "plan:context", name: "Plan" },
  ]);
  expect(store.getState().tasks).toBe(currentTasks);
  expect(store.getState().documentPanel.activeDocumentBySessionId[currentSessionId]).toBe(
    currentDocument,
  );
  expect(store.getState().chatInput.planModeBySessionId[currentSessionId]).toBe(false);
  expect(useContextFilesStore.getState().filesBySessionId[currentSessionId]).toBe(currentContext);
  expect(router.push).not.toHaveBeenCalled();
});
