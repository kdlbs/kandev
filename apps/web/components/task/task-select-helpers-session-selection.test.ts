import { beforeEach, describe, expect, it, vi } from "vitest";
import { selectTaskWithLayout } from "./task-select-helpers";

import { setStoredLastSession } from "@/lib/local-storage";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";

const TASK_ID = "task-A";
const PRIMARY = "sess-primary";
const SECONDARY = "secondary";

const { dockviewState } = vi.hoisted(() => ({
  dockviewState: {
    api: null as unknown,
    buildDefaultLayout: vi.fn(),
  },
}));

vi.mock("@/lib/services/session-launch-service", () => ({
  launchSession: vi.fn(),
}));
vi.mock("@/lib/services/session-launch-helpers", () => ({
  buildPrepareRequest: vi.fn(() => ({ request: { taskId: "task-new" } })),
}));
vi.mock("@/lib/state/dockview-store", () => ({
  performLayoutSwitch: vi.fn(),
  releaseLayoutToDefault: vi.fn(),
  useDockviewStore: { getState: () => dockviewState },
}));
vi.mock("@/lib/links", () => ({
  replaceTaskUrl: vi.fn(),
}));

function makeKanbanStore(args: {
  activeTaskId?: string | null;
  activeSessionId: string | null;
  envIds: Record<string, string>;
  lastSessionByTaskId?: Record<string, string>;
  sessionTaskIds?: Record<string, string>;
}): StoreApi<AppState> {
  const items: Record<string, { id: string; task_id: string }> = {};
  for (const [sid, tid] of Object.entries(args.sessionTaskIds ?? {})) {
    items[sid] = { id: sid, task_id: tid };
  }
  const state = {
    tasks: {
      activeTaskId: args.activeTaskId ?? null,
      activeSessionId: args.activeSessionId,
      lastSessionByTaskId: args.lastSessionByTaskId ?? {},
    },
    taskRemoval: { navigationRevision: 0 },
    taskPRs: { byTaskId: {} as Record<string, unknown[]> },
    environmentIdBySessionId: args.envIds,
    taskSessions: { items },
  };
  return {
    getState: () => state as unknown as AppState,
    setState: vi.fn(),
    subscribe: vi.fn(),
  } as unknown as StoreApi<AppState>;
}

async function flushTaskSelection() {
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 0));
}

/** @covers AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1, AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.3 */
describe("selectTaskWithLayout after a page reload", () => {
  const listed = [
    { id: PRIMARY, task_id: TASK_ID, is_primary: true, state: "WAITING_FOR_INPUT" },
    {
      id: SECONDARY,
      task_id: TASK_ID,
      state: "WAITING_FOR_INPUT",
      pending_action: "clarification",
    },
  ] as TaskSession[];

  async function selectAfterReload(
    loadSessions: () => Promise<TaskSession[]>,
    task: Parameters<typeof selectTaskWithLayout>[0]["task"] = { primarySessionId: PRIMARY },
  ) {
    const switchToSession = vi.fn();
    selectTaskWithLayout({
      taskId: TASK_ID,
      task,
      store: makeKanbanStore({ activeSessionId: null, envIds: { [PRIMARY]: "env-A" } }),
      switchToSession,
      loadTaskSessionsForTask: vi.fn(loadSessions),
      setActiveTask: vi.fn(),
      setPreparingTaskId: vi.fn(),
    });
    await flushTaskSelection();
    return switchToSession;
  }

  beforeEach(() => {
    vi.clearAllMocks();
    window.sessionStorage.clear();
  });

  it("opens the stored session once the session list confirms it", async () => {
    setStoredLastSession(TASK_ID, SECONDARY);
    const switchToSession = await selectAfterReload(async () => listed);
    expect(switchToSession.mock.calls).toEqual([[TASK_ID, SECONDARY, null]]);
  });

  it("uses the stored session when the task has no primary projection", async () => {
    setStoredLastSession(TASK_ID, SECONDARY);
    const switchToSession = await selectAfterReload(async () => listed, {});
    expect(switchToSession.mock.calls).toEqual([[TASK_ID, SECONDARY, null]]);
  });

  it.each([
    ["was deleted", async () => listed, [TASK_ID, PRIMARY, null]],
    [
      "cannot be confirmed",
      async () => Promise.reject(new Error("offline")),
      [TASK_ID, PRIMARY, null, { remember: false }],
    ],
  ])("falls back to the primary when the stored session %s", async (_case, load, call) => {
    setStoredLastSession(TASK_ID, "deleted-session");
    const switchToSession = await selectAfterReload(load);
    expect(switchToSession.mock.calls).toEqual([call]);
  });

  it("lets a pending action choose its owner over the stored session", async () => {
    setStoredLastSession(TASK_ID, PRIMARY);
    const switchToSession = await selectAfterReload(async () => listed, {
      primarySessionId: PRIMARY,
      taskPendingAction: "clarification",
    });
    expect(switchToSession.mock.calls).toEqual([[TASK_ID, SECONDARY, null]]);
  });
});

describe("selectTaskWithLayout while the session list loads", () => {
  it("keeps a session the user picked while the list was loading", async () => {
    let finishLoad!: (sessions: TaskSession[]) => void;
    const pendingList = new Promise<TaskSession[]>((resolve) => {
      finishLoad = resolve;
    });
    const switchToSession = vi.fn();
    const store = makeKanbanStore({ activeSessionId: PRIMARY, envIds: {} });
    selectTaskWithLayout({
      taskId: TASK_ID,
      task: { primarySessionId: PRIMARY },
      store,
      switchToSession,
      loadTaskSessionsForTask: vi.fn(() => pendingList),
      setActiveTask: vi.fn(),
      setPreparingTaskId: vi.fn(),
    });
    // What setActiveSession does: select the session and advance the navigation revision.
    (store.getState().tasks as { activeSessionId: string | null }).activeSessionId = SECONDARY;
    store.getState().taskRemoval.navigationRevision += 1;

    finishLoad([
      { id: PRIMARY, task_id: TASK_ID, is_primary: true } as TaskSession,
      { id: SECONDARY, task_id: TASK_ID } as TaskSession,
    ]);
    await flushTaskSelection();

    expect(switchToSession).not.toHaveBeenCalled();
  });
});
