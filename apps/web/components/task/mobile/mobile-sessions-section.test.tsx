import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { MobileSessionHeaderSummary, MobileSessionsPicker } from "./mobile-sessions-picker";
import { MobileSessionsList } from "./mobile-sessions-section";
import type { AgentProfileOption } from "@/lib/state/slices";
import { repositoryId, type Repository, type TaskSession } from "@/lib/types/http";

const mocks = vi.hoisted(() => ({
  activeSessionId: "session-a" as string | null,
  sessions: [] as TaskSession[],
  sessionLoadError: null as string | null,
  loadSessions: vi.fn(),
  liveSessionsById: {} as Record<string, TaskSession>,
  activeModelsById: {} as Record<string, string>,
  sessionModelsById: {} as Record<string, unknown>,
  agentProfiles: [] as AgentProfileOption[],
  repositoriesByWorkspaceId: {} as Record<string, Repository[]>,
  messagesBySession: {} as Record<string, unknown[]>,
  turnsBySession: {} as Record<string, unknown[]>,
  setActiveSession: vi.fn(),
  removeSession: vi.fn(),
  restartSession: vi.fn(),
  isRestarting: false,
  shutdownBySession: {} as Record<string, unknown>,
  retryShutdown: vi.fn(),
  refreshShutdown: vi.fn(),
}));

vi.mock("@/hooks/use-task-sessions", () => ({
  useTaskSessions: () => ({
    sessions: mocks.sessions,
    isLoading: false,
    isLoaded: true,
    error: mocks.sessionLoadError,
    loadSessions: mocks.loadSessions,
  }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      features: { dynamicAgentRouting: false },
      tasks: { activeSessionId: mocks.activeSessionId },
      agentSubscriptions: { byTaskId: {} },
      agentProfiles: { items: mocks.agentProfiles },
      kanban: { tasks: [{ id: "task-1", primarySessionId: "session-a" }] },
      taskSessions: { items: mocks.liveSessionsById },
      activeModel: { bySessionId: mocks.activeModelsById },
      sessionModels: { bySessionId: mocks.sessionModelsById },
      repositories: { itemsByWorkspaceId: mocks.repositoriesByWorkspaceId },
      messages: { bySession: mocks.messagesBySession },
      turns: { bySession: mocks.turnsBySession },
      executors: { items: [] },
      setActiveSession: mocks.setActiveSession,
    }),
}));

vi.mock("@/components/agent-logo", () => ({
  AgentLogo: ({ agentName }: { agentName: string }) => (
    <span data-testid={`agent-logo-${agentName}`} />
  ),
}));

vi.mock("@/hooks/domains/session/use-session-actions", () => ({
  useSessionActions: ({ sessionId }: { sessionId: string }) => {
    const feedback = mocks.shutdownBySession[sessionId] as { phase?: string } | undefined;
    return {
      setPrimary: vi.fn(),
      stop: vi.fn(),
      resume: vi.fn(),
      restart: () => mocks.restartSession(sessionId),
      isRestarting: mocks.isRestarting,
      isPending: feedback?.phase === "pending" || feedback?.phase === "checking",
      isBlocked:
        feedback?.phase === "pending" || feedback?.phase === "checking" || mocks.isRestarting,
      shutdownFeedback: feedback,
      retryShutdown: mocks.retryShutdown,
      refreshShutdown: mocks.refreshShutdown,
      remove: mocks.removeSession,
    };
  },
  isSessionStoppable: (state: string) =>
    ["RUNNING", "STARTING", "WAITING_FOR_INPUT"].includes(state),
  isSessionResumable: () => false,
}));

const PILL_TESTID = "mobile-sessions-pill";
const ICON_CIRCLE_CHECK = "tabler-icon-circle-check";
const SESSION_ACTIONS_LABEL = "Session actions";
const SESSION_BG_STATE_TESTID = "mobile-session-state-session-bg";
const SESSION_B_ROW = "mobile-session-row-session-b";
const SESSION_A = "session-a";
const SESSION_A_STATE_TESTID = "mobile-session-state-session-a";
const SESSION_BG = "session-bg";
const TASK_ID = "task-1";
const START_TIME = "2026-01-01T00:00:00Z";
const SECOND_TIME = "2026-01-01T00:01:00Z";

function session(
  id: string,
  profileId: string,
  startedAt: string,
  overrides: Partial<TaskSession> = {},
): TaskSession {
  return {
    id,
    task_id: TASK_ID,
    agent_profile_id: profileId,
    state: "WAITING_FOR_INPUT",
    started_at: startedAt,
    updated_at: startedAt,
    ...overrides,
  } as TaskSession;
}

function profile(id: string, label: string, agentName: string): AgentProfileOption {
  return {
    id,
    label: `Mock Agent • ${label}`,
    agent_id: `agent-${agentName}`,
    agent_name: agentName,
    cli_passthrough: false,
  };
}

function repository(id: string, name: string): Repository {
  return {
    id,
    workspace_id: "workspace-1",
    name,
    source_type: "local",
    local_path: `/tmp/${name}`,
    provider: "",
    provider_repo_id: "",
    provider_owner: "",
    provider_name: "",
    default_branch: "main",
    worktree_branch_prefix: "kandev/",
    pull_before_worktree: false,
    setup_script: "",
    cleanup_script: "",
    dev_script: "",
    copy_files: "",
    created_at: START_TIME,
    updated_at: START_TIME,
  } as Repository;
}

afterEach(cleanup);

beforeEach(() => {
  mocks.activeSessionId = SESSION_A;
  mocks.sessions = [
    session(SESSION_A, "profile-a", START_TIME),
    session("session-b", "profile-b", SECOND_TIME),
  ];
  mocks.sessionLoadError = null;
  mocks.loadSessions.mockReset();
  mocks.liveSessionsById = {};
  mocks.activeModelsById = {};
  mocks.sessionModelsById = {};
  mocks.agentProfiles = [
    profile("profile-a", "Alpha", "claude"),
    profile("profile-b", "Beta", "codex"),
  ];
  mocks.repositoriesByWorkspaceId = {};
  mocks.messagesBySession = {};
  mocks.turnsBySession = {};
  mocks.setActiveSession.mockReset();
  mocks.removeSession.mockReset();
  mocks.restartSession.mockReset();
  mocks.shutdownBySession = {};
  mocks.retryShutdown.mockReset();
  mocks.refreshShutdown.mockReset();
  mocks.isRestarting = false;
});

describe("MobileSessionsList load failures", () => {
  it("keeps cached sessions visible and invokes a forced read from Retry", () => {
    mocks.sessionLoadError = "session list unavailable";

    render(
      <MobileSessionsList taskId={TASK_ID} activeSessionId={SESSION_A} open onClose={vi.fn()} />,
    );

    expect(screen.getByRole("alert").textContent).toContain("Failed to load sessions");
    expect(screen.getByTestId(`mobile-session-row-${SESSION_A}`)).toBeTruthy();
    expect(screen.getByTestId(SESSION_B_ROW)).toBeTruthy();

    fireEvent.click(screen.getByTestId("mobile-sessions-retry"));

    expect(mocks.loadSessions).toHaveBeenCalledWith(true);
  });
});

describe("MobileSessionsPicker selection", () => {
  it("uses persisted model metadata for the phone header and unopened session row", () => {
    mocks.activeSessionId = "session-b";
    mocks.sessions = [
      session(SESSION_A, "profile-a", START_TIME),
      session("session-b", "profile-b", SECOND_TIME, {
        name: "Opus 5.6 · Mobile UX alternatives",
        metadata: {
          acp_model_state: {
            current_model_id: "mock-smart",
            models: [{ model_id: "mock-smart", name: "Mock Smart" }],
          },
        },
      }),
    ];
    render(
      <>
        <MobileSessionHeaderSummary taskId={TASK_ID} sessionId="session-b" />
        <MobileSessionsPicker taskId={TASK_ID} sessionId="session-b" fullWidth />
      </>,
    );

    const header = within(screen.getByTestId("mobile-task-session-summary"));
    expect(header.getByText("Mobile UX alternatives")).toBeTruthy();
    expect(header.getByText("Mock Smart")).toBeTruthy();
    fireEvent.click(screen.getByTestId(PILL_TESTID));
    const row = within(screen.getByTestId(SESSION_B_ROW));
    expect(row.getByText("Mobile UX alternatives")).toBeTruthy();
    expect(row.getByTestId("mobile-session-model-session-b").textContent).toBe("Mock Smart");
  });

  it("uses the effective layout session instead of a stale store session", () => {
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId="session-b" fullWidth />);

    expect(
      screen.getByRole("button", { name: "Active session: Beta. Tap to switch." }),
    ).toBeTruthy();

    fireEvent.click(screen.getByTestId(PILL_TESTID));
    expect(screen.getByTestId("mobile-session-row-session-a").getAttribute("aria-current")).toBe(
      null,
    );
    expect(screen.getByTestId(SESSION_B_ROW).getAttribute("aria-current")).toBe("true");
  });

  it("shows the effective session agent icon beside its label", () => {
    mocks.activeSessionId = "session-b";
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId="session-b" fullWidth />);

    const pill = screen.getByTestId(PILL_TESTID);
    expect(within(pill).getByTestId("mobile-session-agent-icon")).toBeTruthy();
    expect(within(pill).getByTestId("agent-logo-codex")).toBeTruthy();
  });

  it("disambiguates repository-bound sessions without a workflow task snapshot", () => {
    mocks.sessions = [
      session(SESSION_A, "profile-a", START_TIME, {
        repository_id: repositoryId("repository-a"),
      }),
      session("session-b", "profile-a", SECOND_TIME, {
        repository_id: repositoryId("repository-b"),
      }),
    ];
    mocks.agentProfiles = [profile("profile-a", "Alpha", "claude")];
    mocks.repositoriesByWorkspaceId = {
      "workspace-1": [repository("repository-a", "Frontend"), repository("repository-b", "API")],
    };

    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);

    expect(
      screen.getByRole("button", {
        name: "Active session: Alpha. Repository: Frontend. Tap to switch.",
      }),
    ).toBeTruthy();
    expect(screen.getByTestId(PILL_TESTID).textContent).toContain("Alpha · Frontend");

    fireEvent.click(screen.getByTestId(PILL_TESTID));
    expect(
      within(screen.getByTestId("mobile-session-row-session-a")).getByText("Frontend"),
    ).toBeTruthy();
    expect(within(screen.getByTestId(SESSION_B_ROW)).getByText("API")).toBeTruthy();

    fireEvent.click(screen.getByTestId(SESSION_B_ROW));
    expect(mocks.setActiveSession).toHaveBeenCalledWith(TASK_ID, "session-b");
  });
});

const BACKGROUND_SPINNER_CLASS = "tabler-icon-loader-2";

describe("MobileSessionsPicker parked-on-background-work (AC-51/52)", () => {
  it("renders parked-on-background-work identically to a live background substate", () => {
    // A settled session with no live foreground_activity but a positively-sampled
    // background process must read the same as a live RUNNING+background session
    // — same spinner shape, same label — not the plain waiting-for-input reading.
    mocks.activeSessionId = SESSION_BG;
    mocks.sessions = [
      session(SESSION_BG, "profile-a", START_TIME, {
        state: "WAITING_FOR_INPUT",
        parked_on_background_work: true,
      } as Partial<TaskSession>),
    ];
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_BG} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    const state = screen.getByTestId(SESSION_BG_STATE_TESTID);
    expect(state.querySelector("svg")?.getAttribute("class")).toContain(BACKGROUND_SPINNER_CLASS);
    expect(state.querySelector(".animate-spin")).not.toBeNull();
    expect(state.textContent).toMatch(/background/i);
  });

  it("lets pending clarification win over the parked reading", () => {
    mocks.activeSessionId = SESSION_BG;
    mocks.sessions = [
      session(SESSION_BG, "profile-a", START_TIME, {
        state: "RUNNING",
        parked_on_background_work: true,
      } as Partial<TaskSession>),
    ];
    mocks.messagesBySession = {
      [SESSION_BG]: [{ type: "clarification_request", metadata: { status: "pending" } }],
    };

    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_BG} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    const state = screen.getByTestId(SESSION_BG_STATE_TESTID);
    expect(state.textContent).toMatch(/question/i);
    expect(state.querySelector("svg")?.getAttribute("class")).toContain(
      "tabler-icon-message-question",
    );
    mocks.messagesBySession = {};
  });
});

describe("MobileSessionsPicker pending lifecycle", () => {
  it("shows a spinner for a running session and Ready for a settled turn", () => {
    mocks.activeSessionId = SESSION_A;
    mocks.sessions = [
      session(SESSION_A, "profile-a", START_TIME, { state: "RUNNING" }),
      session("session-ready", "profile-b", SECOND_TIME, { state: "WAITING_FOR_INPUT" }),
    ];
    mocks.messagesBySession = {};
    render(
      <>
        <MobileSessionHeaderSummary taskId={TASK_ID} sessionId={SESSION_A} />
        <MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />
      </>,
    );

    const header = screen.getByTestId("mobile-session-state-session-a");
    expect(header.querySelector(".animate-spin")).not.toBeNull();
    fireEvent.click(screen.getByTestId(PILL_TESTID));
    const picker = within(screen.getByRole("dialog", { name: "Sessions" }));
    const running = picker.getByTestId(SESSION_A_STATE_TESTID);
    const ready = picker.getByTestId("mobile-session-state-session-ready");
    expect(running.querySelector(".animate-spin")).not.toBeNull();
    expect(ready.textContent).toBe("Ready");
  });

  it("does not let stale pending input mask starting or terminal labels", () => {
    mocks.activeSessionId = SESSION_A;
    mocks.sessions = [
      session(SESSION_A, "profile-a", START_TIME, {
        state: "STARTING",
        foreground_activity: "background",
      }),
      session("session-done", "profile-b", SECOND_TIME, {
        state: "COMPLETED",
        foreground_activity: "generating",
      }),
    ];
    mocks.messagesBySession = {
      [SESSION_A]: [{ type: "permission_request", metadata: { status: "pending" } }],
      "session-done": [{ type: "clarification_request", metadata: { status: "pending" } }],
    };

    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    expect(screen.getByTestId(SESSION_A_STATE_TESTID).textContent).toMatch(/starting/i);
    expect(screen.getByTestId("mobile-session-state-session-done").textContent).toMatch(
      /completed/i,
    );
    mocks.messagesBySession = {};
  });

  it("carries the waiting-for-input variants", () => {
    // A pending clarification and a pending permission each read distinctly on
    // the mobile session row — the question / shield glyphs — never a done check
    // or a running dot, matching the sidebar and desktop menus.
    mocks.activeSessionId = "session-clar";
    mocks.sessions = [
      session("session-clar", "profile-a", START_TIME, {
        state: "WAITING_FOR_INPUT",
      }),
      session("session-perm", "profile-b", SECOND_TIME, {
        state: "WAITING_FOR_INPUT",
      }),
    ];
    mocks.messagesBySession = {
      "session-clar": [{ type: "clarification_request", metadata: { status: "pending" } }],
      "session-perm": [{ type: "permission_request", metadata: { status: "pending" } }],
    };
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId="session-clar" fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    const clar = screen.getByTestId("mobile-session-state-session-clar");
    const perm = screen.getByTestId("mobile-session-state-session-perm");
    const svgClass = (el: HTMLElement) => el.querySelector("svg")?.getAttribute("class") ?? "";

    expect(svgClass(clar)).toContain("tabler-icon-message-question");
    expect(svgClass(clar)).not.toContain(ICON_CIRCLE_CHECK);
    expect(svgClass(perm)).toContain("tabler-icon-shield-question");
    expect(svgClass(perm)).not.toContain(ICON_CIRCLE_CHECK);
    expect(perm.textContent).toMatch(/approval/i);

    mocks.messagesBySession = {};
  });
});

describe("MobileSessionsPicker session delete confirmation", () => {
  it("uses the same modal for the named delete step and restores the picker on Back", async () => {
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 });
    try {
      render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
      fireEvent.click(screen.getByTestId(PILL_TESTID));
      const picker = screen.getByRole("dialog", { name: "Sessions" });
      const row = screen.getByTestId(`mobile-session-row-${SESSION_A}`);
      fireEvent.pointerDown(within(row).getByRole("button", { name: SESSION_ACTIONS_LABEL }));
      fireEvent.click(screen.getByRole("menuitem", { name: "Delete" }));
      expect(await screen.findByRole("dialog", { name: "Delete session?" })).toBe(picker);
      expect(screen.getAllByRole("dialog", { hidden: true })).toHaveLength(1);
      expect(screen.getByRole("group").textContent).toContain("Alpha");
      expect(screen.queryByRole("button", { name: SESSION_ACTIONS_LABEL })).toBeNull();
      fireEvent.click(screen.getByRole("button", { name: "Back" }));
      expect(screen.getByRole("dialog", { name: "Sessions" })).toBe(picker);
      expect(row.isConnected).toBe(true);
      await vi.waitFor(() =>
        expect(document.activeElement).toBe(
          within(row).getByRole("button", { name: SESSION_ACTIONS_LABEL }),
        ),
      );
      expect(mocks.removeSession).not.toHaveBeenCalled();
    } finally {
      Object.defineProperty(window, "innerWidth", { configurable: true, value: 1024 });
    }
  });

  it("morphs the target row into local touch-sized confirmation actions", () => {
    mocks.sessions = [session(SESSION_A, "profile-a", START_TIME, { state: "COMPLETED" })];
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);

    // Open the picker sheet, then the session's actions menu.
    fireEvent.click(screen.getByTestId(PILL_TESTID));
    const dotsButton = screen.getByRole("button", { name: SESSION_ACTIONS_LABEL });
    fireEvent.pointerDown(dotsButton);
    fireEvent.click(screen.getByRole("menuitem", { name: "Delete" }));

    const confirmation = screen.getByRole("group", { name: /delete session/i });
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(confirmation.textContent).toContain("permanently delete the conversation history");
    expect(confirmation.textContent).toContain("task workspace and its files are kept");
    expect(confirmation.textContent).toContain("only session for this task");
    const confirm = within(confirmation).getByTestId("mobile-session-delete-confirm");
    expect(confirm.className).toContain("h-11");
    expect(confirm.className).toContain("min-w-11");
  });

  it("cancels locally without deleting the session", () => {
    mocks.sessions = [session(SESSION_A, "profile-a", START_TIME, { state: "COMPLETED" })];
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);

    fireEvent.click(screen.getByTestId(PILL_TESTID));
    fireEvent.pointerDown(screen.getByRole("button", { name: SESSION_ACTIONS_LABEL }));
    fireEvent.click(screen.getByRole("menuitem", { name: "Delete" }));
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));

    expect(mocks.removeSession).not.toHaveBeenCalled();
    expect(screen.getByTestId(`mobile-session-row-${SESSION_A}`)).toBeTruthy();
    expect(screen.queryByRole("group", { name: /delete session/i })).toBeNull();
  });

  it("resets pending confirmation when the picker closes externally", async () => {
    mocks.sessions = [session(SESSION_A, "profile-a", START_TIME, { state: "COMPLETED" })];
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);

    fireEvent.click(screen.getByTestId(PILL_TESTID));
    fireEvent.pointerDown(screen.getByRole("button", { name: SESSION_ACTIONS_LABEL }));
    fireEvent.click(screen.getByRole("menuitem", { name: "Delete" }));
    expect(screen.getByRole("group", { name: /delete session/i })).toBeTruthy();
    const picker = screen.getByRole("dialog", { name: "Sessions" });
    expect(picker.getAttribute("data-state")).toBe("open");

    fireEvent.keyDown(document, { key: "Escape" });

    await vi.waitFor(() => {
      expect(picker.getAttribute("data-state")).toBe("closed");
    });
    expect(mocks.removeSession).not.toHaveBeenCalled();
    expect(screen.queryByRole("group", { name: /delete session/i })).toBeNull();

    fireEvent.click(screen.getByTestId(PILL_TESTID));
    expect(screen.getByRole("dialog", { name: "Sessions" }).getAttribute("data-state")).toBe(
      "open",
    );
    expect(screen.queryByRole("group", { name: /delete session/i })).toBeNull();
  });

  it("dispatches deletion once after local confirmation", async () => {
    mocks.sessions = [session(SESSION_A, "profile-a", START_TIME, { state: "COMPLETED" })];
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);

    fireEvent.click(screen.getByTestId(PILL_TESTID));
    fireEvent.pointerDown(screen.getByRole("button", { name: SESSION_ACTIONS_LABEL }));
    fireEvent.click(screen.getByRole("menuitem", { name: "Delete" }));
    fireEvent.click(screen.getByTestId("mobile-session-delete-confirm"));

    await vi.waitFor(() => expect(mocks.removeSession).toHaveBeenCalledTimes(1));
  });
});

// @covers AC-TASKS-SESSION-TAB-RESTART-001.1, AC-TASKS-SESSION-TAB-RESTART-001.4
describe("Mobile session restart", () => {
  it("restarts the chosen row without selecting it", () => {
    render(<MobileSessionsPicker taskId={TASK_ID} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));
    const row = screen.getByTestId(SESSION_B_ROW);
    fireEvent.pointerDown(within(row).getByRole("button", { name: SESSION_ACTIONS_LABEL }), {
      button: 0,
      ctrlKey: false,
    });
    fireEvent.click(screen.getByRole("menuitem", { name: "Restart session" }));
    expect(mocks.restartSession).toHaveBeenCalledWith("session-b");
    expect(mocks.setActiveSession).not.toHaveBeenCalled();
  });

  it("disables conflicting actions while restarting", () => {
    mocks.isRestarting = true;
    render(<MobileSessionsPicker taskId={TASK_ID} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));
    const row = screen.getByTestId(SESSION_B_ROW);
    fireEvent.pointerDown(within(row).getByRole("button", { name: SESSION_ACTIONS_LABEL }), {
      button: 0,
      ctrlKey: false,
    });
    for (const name of ["Stop", "Restart session", "Delete"]) {
      expect(screen.getByRole("menuitem", { name }).getAttribute("data-disabled")).not.toBeNull();
    }
  });
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
describe("Mobile session shutdown feedback", () => {
  it("shows pending progress for the target row and keeps other rows interactive", () => {
    mocks.sessions = [
      session(SESSION_A, "profile-a", START_TIME),
      session("session-b", "profile-b", SECOND_TIME, { state: "RUNNING" }),
    ];
    mocks.shutdownBySession = {
      "session-b": {
        sessionId: "session-b",
        taskId: TASK_ID,
        action: "stop",
        phase: "pending",
        retryable: true,
        canRefresh: false,
        incarnationId: "inc-b",
        previousState: "RUNNING",
      },
    };
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));
    const feedback = screen.getByTestId("session-shutdown-feedback-session-b");
    expect(feedback.getAttribute("role")).toBe("status");
    expect(feedback.getAttribute("aria-busy")).toBe("true");
    expect(feedback.textContent).toContain("Stopping session...");
    expect(screen.queryByTestId(`session-shutdown-feedback-${SESSION_A}`)).toBeNull();
    expect(screen.queryByTestId("session-shutdown-retry-session-b")).toBeNull();
    fireEvent.click(screen.getByTestId(`mobile-session-row-${SESSION_A}`));
    expect(mocks.setActiveSession).toHaveBeenCalledWith(TASK_ID, SESSION_A);
  });
});

// @covers AC-UI-MOBILE-TASK-NAVIGATION-001.11
describe("Native session menu opening gesture", () => {
  function renderTrigger() {
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId="session-b" fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));
    return within(screen.getByTestId(SESSION_B_ROW)).getByRole("button", {
      name: SESSION_ACTIONS_LABEL,
    });
  }

  it("keeps menu items absent until the opening touch click, then accepts a separate action once", () => {
    const trigger = renderTrigger();
    fireEvent.pointerDown(trigger, { pointerType: "touch", button: 0, ctrlKey: false });
    expect(screen.queryByRole("menu")).toBeNull();
    fireEvent.pointerUp(trigger, { pointerType: "touch", button: 0 });
    expect(screen.queryByRole("menu")).toBeNull();
    fireEvent.click(trigger);
    expect(screen.getByRole("menu")).toBeTruthy();
    expect(mocks.restartSession).not.toHaveBeenCalled();
    expect(mocks.setActiveSession).not.toHaveBeenCalled();
    const restart = screen.getByRole("menuitem", { name: "Restart session" });
    fireEvent.pointerDown(restart, { pointerType: "touch", button: 0 });
    fireEvent.pointerUp(restart, { pointerType: "touch", button: 0 });
    fireEvent.click(restart);
    expect(mocks.restartSession).toHaveBeenCalledExactlyOnceWith("session-b");
    expect(mocks.setActiveSession).not.toHaveBeenCalled();
  });

  it("does not open on a cancelled touch and permits a later mouse gesture", () => {
    const trigger = renderTrigger();
    fireEvent.pointerDown(trigger, { pointerType: "touch", button: 0, ctrlKey: false });
    fireEvent.pointerCancel(trigger, { pointerType: "touch" });
    expect(screen.queryByRole("menu")).toBeNull();
    fireEvent.pointerDown(trigger, { pointerType: "mouse", button: 0, ctrlKey: false });
    fireEvent.pointerUp(trigger, { pointerType: "mouse", button: 0 });
    fireEvent.click(trigger);
    expect(screen.getByRole("menu")).toBeTruthy();
    expect(mocks.restartSession).not.toHaveBeenCalled();
  });

  it.each(["mouse", "pen"])("retains Radix pointerdown opening for %s", (pointerType) => {
    const trigger = renderTrigger();
    fireEvent.pointerDown(trigger, { pointerType, button: 0, ctrlKey: false });
    expect(screen.getByRole("menu")).toBeTruthy();
    fireEvent.pointerUp(trigger, { pointerType, button: 0 });
    fireEvent.click(trigger);
    expect(screen.getByRole("menu")).toBeTruthy();
    expect(mocks.restartSession).not.toHaveBeenCalled();
  });

  it.each(["Tab", "ArrowRight", "k"])("lets surrounding handlers receive %s", (key) => {
    const onKeyDown = vi.fn();
    document.addEventListener("keydown", onKeyDown);
    try {
      const trigger = renderTrigger();
      fireEvent.keyDown(trigger, { key });
      expect(onKeyDown).toHaveBeenCalledTimes(1);
      expect(screen.queryByRole("menu")).toBeNull();
      expect(mocks.setActiveSession).not.toHaveBeenCalled();
    } finally {
      document.removeEventListener("keydown", onKeyDown);
    }
  });

  it.each(["Enter", " ", "ArrowDown"])(
    "opens with %s without selecting the enclosing row",
    (key) => {
      const trigger = renderTrigger();
      fireEvent.keyDown(trigger, { key });
      expect(screen.getByRole("menu")).toBeTruthy();
      expect(mocks.setActiveSession).not.toHaveBeenCalled();
      expect(mocks.restartSession).not.toHaveBeenCalled();
    },
  );
});
