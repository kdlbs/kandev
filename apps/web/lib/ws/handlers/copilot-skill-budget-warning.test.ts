import { describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";
import { registerCopilotSkillBudgetWarningHandlers } from "./copilot-skill-budget-warning";

const ACTION = "session.copilot_skill_budget_warning";
const FIRST_WARNING_AT = "2026-12-09T10:00:05Z";
const LATER_WARNING_AT = "2026-12-09T10:30:00Z";

function makeSession(overrides: Partial<TaskSession> = {}): TaskSession {
  return {
    id: "session-1",
    task_id: "task-1",
    state: "WAITING_FOR_INPUT",
    started_at: "2026-12-09T10:00:00Z",
    updated_at: "2026-12-09T10:00:00Z",
    ...overrides,
  } as TaskSession;
}

function makeStore(session: TaskSession | undefined, setTaskSession = vi.fn()): StoreApi<AppState> {
  return {
    getState: () =>
      ({
        taskSessions: { items: session ? { [session.id]: session } : {} },
        setTaskSession,
      }) as unknown as AppState,
    setState: vi.fn(),
    subscribe: vi.fn(),
    destroy: vi.fn(),
    getInitialState: vi.fn(),
  } as unknown as StoreApi<AppState>;
}

describe("session.copilot_skill_budget_warning handler", () => {
  it("stores the committed snapshot on the session", () => {
    const setTaskSession = vi.fn();
    const store = makeStore(makeSession(), setTaskSession);
    const handler = registerCopilotSkillBudgetWarningHandlers(store)[ACTION]!;

    handler({
      id: "event-1",
      type: "notification",
      action: ACTION,
      payload: {
        task_id: "task-1",
        session_id: "session-1",
        copilot_skill_budget_warning_at: FIRST_WARNING_AT,
        copilot_skill_budget_warning_text: "4 of 4 skills exceeded the 100-character budget.",
        copilot_skill_budget_warning_revision: 0,
      },
    } as never);

    expect(setTaskSession).toHaveBeenCalledWith({
      ...makeSession(),
      copilot_skill_budget_warning_at: FIRST_WARNING_AT,
      copilot_skill_budget_warning_text: "4 of 4 skills exceeded the 100-character budget.",
      copilot_skill_budget_warning_revision: 0,
    });
  });

  it("updates details while keeping the first timestamp", () => {
    const setTaskSession = vi.fn();
    const store = makeStore(
      makeSession({
        copilot_skill_budget_warning_at: FIRST_WARNING_AT,
        copilot_skill_budget_warning_text: "4 of 4 skills exceeded the 100-character budget.",
        copilot_skill_budget_warning_revision: 0,
      }),
      setTaskSession,
    );
    const handler = registerCopilotSkillBudgetWarningHandlers(store)[ACTION]!;

    handler({
      id: "event-2",
      type: "notification",
      action: ACTION,
      payload: {
        task_id: "task-1",
        session_id: "session-1",
        copilot_skill_budget_warning_at: LATER_WARNING_AT,
        copilot_skill_budget_warning_text: "3 of 4 skills exceeded the 450-character budget.",
        copilot_skill_budget_warning_revision: 1,
      },
    } as never);

    expect(setTaskSession).toHaveBeenCalledWith({
      ...makeSession({
        copilot_skill_budget_warning_at: FIRST_WARNING_AT,
        copilot_skill_budget_warning_text: "3 of 4 skills exceeded the 450-character budget.",
        copilot_skill_budget_warning_revision: 1,
      }),
      copilot_skill_budget_warning_at: FIRST_WARNING_AT,
      copilot_skill_budget_warning_text: "3 of 4 skills exceeded the 450-character budget.",
      copilot_skill_budget_warning_revision: 1,
    });
  });

  it("ignores a stale revision and an unloaded session", () => {
    const setTaskSession = vi.fn();
    const store = makeStore(
      makeSession({
        copilot_skill_budget_warning_at: FIRST_WARNING_AT,
        copilot_skill_budget_warning_text: "450 budget",
        copilot_skill_budget_warning_revision: 2,
      }),
      setTaskSession,
    );
    const handler = registerCopilotSkillBudgetWarningHandlers(store)[ACTION]!;

    handler({
      id: "event-3",
      type: "notification",
      action: ACTION,
      payload: {
        session_id: "session-1",
        copilot_skill_budget_warning_at: LATER_WARNING_AT,
        copilot_skill_budget_warning_text: "100 budget",
        copilot_skill_budget_warning_revision: 1,
      },
    } as never);
    expect(setTaskSession).not.toHaveBeenCalled();

    const missingStore = makeStore(undefined, setTaskSession);
    registerCopilotSkillBudgetWarningHandlers(missingStore)[ACTION]!({
      id: "event-4",
      type: "notification",
      action: ACTION,
      payload: {
        session_id: "missing",
        copilot_skill_budget_warning_at: FIRST_WARNING_AT,
        copilot_skill_budget_warning_text: "100 budget",
        copilot_skill_budget_warning_revision: 0,
      },
    } as never);
    expect(setTaskSession).not.toHaveBeenCalled();
  });
});
