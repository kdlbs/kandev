/* eslint-disable sonarjs/no-duplicate-string -- row action tests share short UI labels. */
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { MobileSessionsPicker } from "./mobile-sessions-picker";
import type { TaskSession } from "@/lib/types/http";
import { isSessionShutdownEntryInProgress } from "@/lib/session/session-shutdown-state";

const mocks = vi.hoisted(() => ({
  sessions: [] as TaskSession[],
  setActiveSession: vi.fn(),
  removeSession: vi.fn(),
  stopSession: vi.fn(),
  restartSession: vi.fn(),
  isRestarting: false,
  shutdownBySession: {} as Record<string, unknown>,
  retryShutdown: vi.fn(),
  refreshShutdown: vi.fn(),
}));

vi.mock("@/hooks/use-task-sessions", () => ({
  useTaskSessions: () => ({ sessions: mocks.sessions, isLoading: false, isLoaded: true }),
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      features: { dynamicAgentRouting: false },
      tasks: { activeSessionId: "session-a" },
      agentSubscriptions: {
        byTaskId: {},
        statusByTaskId: {},
        errorByTaskId: {},
        requestIdByTaskId: {},
        changeVersionByTaskId: {},
        revisionByTaskId: {},
      },
      agentProfiles: { items: [] },
      sessionModels: { bySessionId: {} },
      activeModel: { bySessionId: {} },
      kanban: { tasks: [{ id: "task-1", primarySessionId: "session-a" }] },
      repositories: { itemsByWorkspaceId: {} },
      taskSessions: { items: {} },
      messages: { bySession: {} },
      turns: { bySession: {} },
      executors: { items: [] },
      setActiveSession: mocks.setActiveSession,
    }),
}));

vi.mock("@/components/agent-logo", () => ({
  AgentLogo: () => <span />,
}));

vi.mock("@/hooks/domains/session/use-session-actions", () => ({
  useSessionActions: ({ sessionId }: { sessionId: string }) => {
    const feedback = mocks.shutdownBySession[sessionId] as { phase?: string } | undefined;
    return {
      setPrimary: vi.fn(),
      stop: (options?: unknown) => mocks.stopSession(sessionId, options),
      resume: vi.fn(),
      restart: () => mocks.restartSession(sessionId),
      isRestarting: mocks.isRestarting,
      isPending: isSessionShutdownEntryInProgress(feedback as never),
      isBlocked: isSessionShutdownEntryInProgress(feedback as never) || mocks.isRestarting,
      shutdownFeedback: feedback,
      retryShutdown: mocks.retryShutdown,
      refreshShutdown: mocks.refreshShutdown,
      remove: mocks.removeSession,
    };
  },
  isSessionStoppable: () => true,
  isSessionDeletable: () => true,
  isSessionResumable: () => false,
}));

const TASK_ID = "task-1";
const SESSION_A = "session-a";
const START_TIME = "2026-01-01T00:00:00Z";
const SECOND_TIME = "2026-01-01T00:01:00Z";

function session(id: string, startedAt: string, overrides: Partial<TaskSession> = {}): TaskSession {
  return {
    id,
    task_id: TASK_ID,
    agent_profile_id: "profile-a",
    state: "WAITING_FOR_INPUT",
    started_at: startedAt,
    updated_at: startedAt,
    ...overrides,
  } as TaskSession;
}

function shutdownEntry(overrides: Record<string, unknown>) {
  return {
    sessionId: "session-b",
    taskId: TASK_ID,
    action: "stop",
    phase: "pending",
    retryable: true,
    canRefresh: false,
    incarnationId: "inc-b",
    previousState: "RUNNING",
    ...overrides,
  };
}

function renderPicker(sessions: TaskSession[], shutdownBySession: Record<string, unknown>) {
  mocks.sessions = sessions;
  mocks.shutdownBySession = shutdownBySession;
  render(<MobileSessionsPicker taskId={TASK_ID} sessionId={SESSION_A} fullWidth />);
  fireEvent.click(screen.getByTestId("mobile-sessions-pill"));
}

afterEach(cleanup);

beforeEach(() => {
  mocks.sessions = [];
  mocks.shutdownBySession = {};
  mocks.setActiveSession.mockReset();
  mocks.removeSession.mockReset();
  mocks.stopSession.mockReset();
  mocks.restartSession.mockReset();
  mocks.retryShutdown.mockReset();
  mocks.refreshShutdown.mockReset();
  mocks.isRestarting = false;
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
describe("Mobile session shutdown feedback", () => {
  it("shows pending progress for the target row and keeps other rows interactive", () => {
    renderPicker(
      [session(SESSION_A, START_TIME), session("session-b", SECOND_TIME, { state: "RUNNING" })],
      { "session-b": shutdownEntry({}) },
    );
    const feedback = screen.getByTestId("session-shutdown-feedback-session-b");
    expect(feedback.getAttribute("role")).toBe("status");
    expect(feedback.getAttribute("aria-busy")).toBe("true");
    expect(feedback.textContent).toContain("Stopping session...");
    expect(screen.queryByTestId(`session-shutdown-feedback-${SESSION_A}`)).toBeNull();
    expect(screen.queryByTestId("session-shutdown-retry-session-b")).toBeNull();
    fireEvent.click(screen.getByTestId(`mobile-session-row-${SESSION_A}`));
    expect(mocks.setActiveSession).toHaveBeenCalledWith(TASK_ID, SESSION_A);
  });

  it("shows localized retry and no retry for non-recoverable states", () => {
    renderPicker(
      [
        session(SESSION_A, START_TIME),
        session("session-b", SECOND_TIME),
        session("session-c", "2026-01-01T00:02:00Z", { state: "COMPLETED" }),
      ],
      {
        "session-b": shutdownEntry({ phase: "failed", reason: "unconfirmed" }),
        "session-c": shutdownEntry({
          sessionId: "session-c",
          action: "delete",
          phase: "failed",
          reason: "denied",
          retryable: false,
          incarnationId: "inc-c",
          previousState: "COMPLETED",
        }),
      },
    );
    expect(screen.getByTestId("session-shutdown-feedback-session-b").textContent).toContain(
      "Could not confirm shutdown.",
    );
    const retry = screen.getByTestId("session-shutdown-retry-session-b");
    expect(retry.className).toContain("max-md:w-full");
    expect(retry.className).toContain("max-md:min-h-11");
    fireEvent.click(retry);
    expect(mocks.retryShutdown).toHaveBeenCalledWith({ feedback: "inline" });
    expect(screen.getByTestId("session-shutdown-feedback-session-c").textContent).toContain(
      "You do not have permission to change this session.",
    );
    expect(screen.queryByTestId("session-shutdown-retry-session-c")).toBeNull();
  });

  it("offers a read-only refresh while checking offline without showing retry", () => {
    renderPicker([session(SESSION_A, START_TIME)], {
      [SESSION_A]: shutdownEntry({
        sessionId: SESSION_A,
        action: "delete",
        phase: "checking",
        reason: "offline",
        retryable: false,
        canRefresh: true,
        incarnationId: "inc-a",
        previousState: "COMPLETED",
      }),
    });
    const feedback = screen.getByTestId(`session-shutdown-feedback-${SESSION_A}`);
    expect(feedback.textContent).toContain("Checking session status...");
    expect(screen.queryByTestId(`session-shutdown-retry-${SESSION_A}`)).toBeNull();
    const refresh = screen.getByTestId(`session-shutdown-refresh-${SESSION_A}`);
    expect(refresh.className).toContain("max-md:w-full");
    fireEvent.click(refresh);
    expect(mocks.refreshShutdown).toHaveBeenCalledTimes(1);
    expect(mocks.removeSession).not.toHaveBeenCalled();
  });
});

// @covers AC-TASKS-SESSION-SHUTDOWN-RECOVERY-001.5
describe("Mobile session shutdown fresh actions", () => {
  it("keeps pending actions disabled and allows fresh actions after an inline failure", () => {
    const sessions = [
      session(SESSION_A, START_TIME),
      session("session-b", SECOND_TIME, { state: "RUNNING" }),
    ];
    renderPicker(sessions, { "session-b": shutdownEntry({}) });
    let row = screen.getByTestId("mobile-session-row-session-b");
    fireEvent.pointerDown(within(row).getByRole("button", { name: "Session actions" }), {
      pointerType: "mouse",
      button: 0,
      ctrlKey: false,
    });
    expect(
      screen.getByRole("menuitem", { name: "Stop" }).getAttribute("data-disabled"),
    ).not.toBeNull();
    cleanup();
    renderPicker(sessions, {
      "session-b": shutdownEntry({
        action: "delete",
        phase: "failed",
        reason: "ineligible",
        retryable: false,
      }),
    });
    row = screen.getByTestId("mobile-session-row-session-b");
    fireEvent.pointerDown(within(row).getByRole("button", { name: "Session actions" }), {
      pointerType: "mouse",
      button: 0,
      ctrlKey: false,
    });
    const stop = screen.getByRole("menuitem", { name: "Stop" });
    expect(stop.getAttribute("data-disabled")).toBeNull();
    fireEvent.click(stop);
    expect(mocks.stopSession).toHaveBeenCalledWith("session-b", { feedback: "inline" });
  });

  it("offers read-only Refresh and keeps Stop disabled for checking_failed", () => {
    renderPicker(
      [session(SESSION_A, START_TIME), session("session-b", SECOND_TIME, { state: "RUNNING" })],
      {
        "session-b": shutdownEntry({
          phase: "failed",
          reason: "checking_failed",
          retryable: false,
          canRefresh: true,
        }),
      },
    );
    const row = screen.getByTestId("mobile-session-row-session-b");
    fireEvent.pointerDown(within(row).getByRole("button", { name: "Session actions" }), {
      pointerType: "mouse",
      button: 0,
      ctrlKey: false,
    });
    const stop = screen.getByRole("menuitem", { name: "Stop" });
    expect(stop.getAttribute("data-disabled")).not.toBeNull();
    const refresh = screen.getByRole("menuitem", { name: "Refresh" });
    expect(refresh.getAttribute("data-disabled")).toBeNull();
    fireEvent.click(refresh);
    expect(mocks.refreshShutdown).toHaveBeenCalledTimes(1);
    expect(mocks.stopSession).not.toHaveBeenCalled();
  });

  it("offers Refresh from the row menu while checking", () => {
    renderPicker(
      [session(SESSION_A, START_TIME), session("session-b", SECOND_TIME, { state: "RUNNING" })],
      {
        "session-b": shutdownEntry({
          phase: "checking",
          reason: "pending",
          retryable: false,
          canRefresh: true,
        }),
      },
    );
    const row = screen.getByTestId("mobile-session-row-session-b");
    fireEvent.pointerDown(within(row).getByRole("button", { name: "Session actions" }), {
      pointerType: "mouse",
      button: 0,
      ctrlKey: false,
    });
    const refresh = screen.getByRole("menuitem", { name: "Refresh" });
    expect(refresh.getAttribute("data-disabled")).toBeNull();
    fireEvent.click(refresh);
    expect(mocks.refreshShutdown).toHaveBeenCalledTimes(1);
  });
});
