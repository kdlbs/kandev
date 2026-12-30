import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { MobileSessionsPicker } from "./mobile-sessions-picker";
import type { AgentProfileOption } from "@/lib/state/slices";
import type { Repository, TaskSession } from "@/lib/types/http";

const mocks = vi.hoisted(() => ({
  activeSessionId: "session-a" as string | null,
  sessions: [] as TaskSession[],
  error: null as string | null,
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
    error: mocks.error,
    loadSessions: mocks.loadSessions,
  }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      features: { dynamicAgentRouting: false },
      tasks: { activeSessionId: mocks.activeSessionId },
      agentProfiles: { items: mocks.agentProfiles },
      kanban: { tasks: [{ id: "task-1", primarySessionId: "session-a" }] },
      taskSessions: { items: mocks.liveSessionsById },
      activeModel: { bySessionId: mocks.activeModelsById },
      sessionModels: { bySessionId: mocks.sessionModelsById },
      repositories: { itemsByWorkspaceId: mocks.repositoriesByWorkspaceId },
      agentSubscriptions: { byTaskId: {} },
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
  isSessionDeletable: () => true,
  isSessionResumable: () => false,
}));

const PILL_TESTID = "mobile-sessions-pill";
const ICON_CIRCLE_CHECK = "tabler-icon-circle-check";
const SESSION_BG_STATE_TESTID = "mobile-session-state-session-bg";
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

afterEach(cleanup);

function resetSessionPickerMocks() {
  mocks.activeSessionId = SESSION_A;
  mocks.sessions = [
    session(SESSION_A, "profile-a", START_TIME),
    session("session-b", "profile-b", SECOND_TIME),
  ];
  mocks.error = null;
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
  mocks.loadSessions.mockReset();
  mocks.isRestarting = false;
}

beforeEach(resetSessionPickerMocks);

describe("MobileSessionsPicker request activity", () => {
  it("does not show generic waiting when a session has no pending request", () => {
    mocks.sessions = [
      session(SESSION_A, "profile-a", START_TIME, {
        state: "WAITING_FOR_INPUT",
        pending_action: null,
      }),
    ];

    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    expect(screen.queryByTestId(SESSION_A_STATE_TESTID)).toBeNull();
    expect(screen.queryByText("Waiting for input")).toBeNull();
  });

  it("keeps a real request and clears it when the live session resolves it", () => {
    const pending = session(SESSION_A, "profile-a", START_TIME, {
      state: "WAITING_FOR_INPUT",
      pending_action: "permission",
      updated_at: SECOND_TIME,
    });
    mocks.sessions = [pending];
    mocks.liveSessionsById = { [SESSION_A]: pending };
    const view = render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    expect(screen.getByTestId(SESSION_A_STATE_TESTID).textContent).toContain("Approval");

    const resolved = session(SESSION_A, "profile-a", START_TIME, {
      state: "IDLE",
      pending_action: null,
      updated_at: "2026-01-01T00:02:00Z",
    });
    mocks.sessions = [resolved];
    mocks.liveSessionsById = { [SESSION_A]: resolved };
    view.rerender(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} />);

    expect(screen.getByTestId(SESSION_A_STATE_TESTID).textContent).toBe("Idle");
    expect(screen.queryByText("Waiting for input")).toBeNull();
  });

  it("offers retry for a failed session list instead of showing the empty state", () => {
    mocks.sessions = [];
    mocks.error = "unavailable";

    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    expect(screen.getByTestId("mobile-sessions-load-error")).toBeTruthy();
    expect(screen.queryByText(/no sessions yet/i)).toBeNull();
    fireEvent.click(screen.getByTestId("mobile-sessions-retry"));
    expect(mocks.loadSessions).toHaveBeenCalledWith(true);
  });
});

describe("MobileSessionsPicker session details", () => {
  it("shows a named session first and the same model and effort summary as its composer", () => {
    mocks.sessions = [
      session(SESSION_A, "profile-a", START_TIME, {
        name: "Audit run",
        state: "RUNNING",
      }),
    ];
    mocks.liveSessionsById = {
      [SESSION_A]: session(SESSION_A, "profile-a", START_TIME, {
        name: "Audit run",
        state: "RUNNING",
        updated_at: SECOND_TIME,
      }),
    };
    mocks.activeModelsById = { [SESSION_A]: "gpt-5.5" };
    mocks.sessionModelsById = {
      [SESSION_A]: {
        currentModelId: "gpt-5.5",
        models: [],
        configOptions: [
          {
            type: "select",
            id: "model",
            name: "Model",
            currentValue: "gpt-5.5",
            category: "model",
            options: [{ value: "gpt-5.5", name: "GPT-5.5" }],
          },
          {
            type: "select",
            id: "reasoning_effort",
            name: "Reasoning effort",
            currentValue: "medium",
            category: "thought_level",
            options: [{ value: "medium", name: "Medium" }],
          },
        ],
      },
    };

    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    expect(screen.getAllByText("Audit run").length).toBeGreaterThan(0);
    expect(screen.getByText("GPT-5.5 Medium")).toBeTruthy();
  });

  it("uses concise actionable request labels for each session", () => {
    mocks.sessions = [
      session(SESSION_A, "profile-a", START_TIME, {
        state: "RUNNING",
        pending_action: "permission",
      }),
    ];
    mocks.liveSessionsById = {
      [SESSION_A]: session(SESSION_A, "profile-a", START_TIME, {
        state: "RUNNING",
        pending_action: "permission",
        updated_at: SECOND_TIME,
      }),
    };

    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    expect(screen.getByTestId(SESSION_A_STATE_TESTID).textContent).toContain("Approval");
  });
});

describe("MobileSessionsPicker live state and background work", () => {
  it("uses the fresher live session projection when membership hydration is older", () => {
    mocks.activeSessionId = SESSION_A;
    mocks.sessions = [
      session(SESSION_A, "profile-a", START_TIME, {
        state: "WAITING_FOR_INPUT",
        updated_at: SECOND_TIME,
      }),
    ];
    mocks.liveSessionsById = {
      [SESSION_A]: session(SESSION_A, "profile-a", START_TIME, {
        state: "COMPLETED",
        foreground_activity: "generating",
        updated_at: "2026-01-01T00:02:00Z",
      }),
    };

    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    const state = screen.getByTestId(SESSION_A_STATE_TESTID);
    expect(state.textContent).toMatch(/completed/i);
    expect(state.querySelector("svg")?.getAttribute("class")).toContain(ICON_CIRCLE_CHECK);
  });

  it("renders background-running distinctly — matching desktop, not a done check", () => {
    // A session whose
    // foreground turn is idle while spawned background work runs (RUNNING +
    // `background`) must read as background-running on mobile too — the shared
    // getSessionStateIcon spinner — distinct from generating and never a done
    // check. Tabler renders the icon shape into the svg class
    // (`tabler-icon-<name>`), so asserting the class proves the distinction is
    // carried by SHAPE (survives a grayscale scan), not hue alone.
    mocks.activeSessionId = SESSION_BG;
    mocks.sessions = [
      session(SESSION_BG, "profile-a", START_TIME, {
        state: "WAITING_FOR_INPUT",
        foreground_activity: "background",
      }),
      session("session-gen", "profile-b", SECOND_TIME, {
        state: "RUNNING",
        foreground_activity: "generating",
      }),
      session("session-done", "profile-a", "2026-01-01T00:02:00Z", {
        state: "COMPLETED",
      }),
    ];
    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_BG} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    const bg = screen.getByTestId(SESSION_BG_STATE_TESTID);
    const gen = screen.getByTestId("mobile-session-state-session-gen");
    const done = screen.getByTestId("mobile-session-state-session-done");
    const svgClass = (el: HTMLElement) => el.querySelector("svg")?.getAttribute("class") ?? "";

    // background-running: the shared spinner, in motion, and a label that says so.
    expect(svgClass(bg)).toContain("tabler-icon-loader-2");
    const spinner = bg.querySelector(".animate-spin");
    expect(spinner).not.toBeNull();
    expect(spinner?.tagName).toBe("SPAN");
    const spinnerSvg = spinner?.querySelector("svg");
    expect(spinnerSvg).not.toBeNull();
    expect(spinnerSvg?.classList.contains("animate-spin")).toBe(false);
    expect(bg.textContent).toMatch(/background/i);

    // Distinct from generating: a static solid dot, no spin — a different SHAPE,
    // so the two read apart even desaturated.
    expect(svgClass(gen)).toContain("tabler-icon-circle-filled");
    expect(svgClass(gen)).not.toContain("animate-spin");
    expect(svgClass(bg)).not.toContain("tabler-icon-circle-filled");

    // Never a done check: distinct from a finished session, which shows the check.
    expect(svgClass(bg)).not.toContain(ICON_CIRCLE_CHECK);
    expect(svgClass(done)).toContain(ICON_CIRCLE_CHECK);
  });

  it("shows pending clarification instead of background-running", () => {
    mocks.activeSessionId = SESSION_BG;
    mocks.sessions = [
      session(SESSION_BG, "profile-a", START_TIME, {
        state: "RUNNING",
        foreground_activity: "background",
      }),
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

describe("MobileSessionsPicker permission precedence", () => {
  it("shows pending permission ahead of clarification and generating", () => {
    mocks.activeSessionId = SESSION_A;
    mocks.sessions = [
      session(SESSION_A, "profile-a", START_TIME, {
        state: "RUNNING",
        foreground_activity: "generating",
      }),
    ];
    mocks.messagesBySession = {
      [SESSION_A]: [
        { type: "clarification_request", metadata: { status: "pending" } },
        { type: "permission_request", metadata: { status: "pending" } },
      ],
    };

    render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
    fireEvent.click(screen.getByTestId(PILL_TESTID));

    const state = screen.getByTestId(SESSION_A_STATE_TESTID);
    expect(state.textContent).toMatch(/approval/i);
    expect(state.querySelector("svg")?.getAttribute("class")).toContain(
      "tabler-icon-shield-question",
    );
    mocks.messagesBySession = {};
  });
});
