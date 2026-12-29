import { describe, expect, it, vi } from "vitest";
import type { TaskSession } from "@/lib/types/http";
import { setStoredLastSession } from "@/lib/local-storage";
import {
  createTaskSheetSelectionController,
  selectTaskFromSheet,
} from "./session-task-switcher-sheet-selection";

const ARCHIVED_TASK_ID = "archived-task";
const REMEMBERED_SESSION_ID = "remembered-session";
const PRIMARY_SESSION_ID = "primary-session";

async function flushSelection(): Promise<void> {
  await Promise.resolve();
  await Promise.resolve();
  await new Promise((resolve) => setTimeout(resolve, 0));
}

describe("selectTaskFromSheet archived tasks", () => {
  it("selects an existing remembered conversation without launching", async () => {
    const taskId = ARCHIVED_TASK_ID;
    const loadTaskSessionsForTask = vi.fn(async () => [
      {
        id: REMEMBERED_SESSION_ID,
        task_id: taskId,
        state: "COMPLETED",
      } as TaskSession,
      {
        id: PRIMARY_SESSION_ID,
        task_id: taskId,
        state: "COMPLETED",
        is_primary: true,
      } as TaskSession,
    ]);
    const setActiveSession = vi.fn();
    const setActiveTask = vi.fn();
    const navigate = vi.fn();
    const onOpenChange = vi.fn();

    selectTaskFromSheet({
      selectionController: createTaskSheetSelectionController(),
      taskId,
      task: { isArchived: true, primarySessionId: PRIMARY_SESSION_ID },
      state: {
        lastSessionByTaskId: { [taskId]: REMEMBERED_SESSION_ID },
        environmentIdBySessionId: { [REMEMBERED_SESSION_ID]: "env-remembered" },
        taskSessionsById: {
          [REMEMBERED_SESSION_ID]: {
            id: REMEMBERED_SESSION_ID,
            task_id: taskId,
          } as TaskSession,
        },
      },
      loadTaskSessionsForTask,
      setActiveSession,
      setActiveTask,
      navigate,
      onOpenChange,
    });

    await flushSelection();

    expect(loadTaskSessionsForTask).toHaveBeenCalledWith(taskId);
    expect(setActiveSession).toHaveBeenCalledWith(taskId, REMEMBERED_SESSION_ID);
    expect(setActiveTask).not.toHaveBeenCalled();
    expect(navigate).toHaveBeenCalledWith(taskId, REMEMBERED_SESSION_ID);
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("opens a sessionless archived task without preparing a replacement", async () => {
    const taskId = "archived-empty-task";
    const loadTaskSessionsForTask = vi.fn(async () => []);
    const setActiveSession = vi.fn();
    const setActiveTask = vi.fn();
    const navigate = vi.fn();
    const onOpenChange = vi.fn();

    selectTaskFromSheet({
      selectionController: createTaskSheetSelectionController(),
      taskId,
      task: { isArchived: true },
      state: {
        lastSessionByTaskId: {},
        environmentIdBySessionId: {},
        taskSessionsById: {},
      },
      loadTaskSessionsForTask,
      setActiveSession,
      setActiveTask,
      navigate,
      onOpenChange,
    });

    await flushSelection();

    expect(loadTaskSessionsForTask).toHaveBeenCalledWith(taskId);
    expect(setActiveSession).not.toHaveBeenCalled();
    expect(setActiveTask).toHaveBeenCalledWith(taskId);
    expect(navigate).toHaveBeenCalledWith(taskId, undefined);
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });
});

describe("selectTaskFromSheet session URL", () => {
  it("includes the selected existing session when the task has no primary projection", async () => {
    const taskId = "task-with-session";
    const sessionId = "existing-session";
    const navigate = vi.fn();

    selectTaskFromSheet({
      selectionController: createTaskSheetSelectionController(),
      taskId,
      task: {},
      state: {
        lastSessionByTaskId: {},
        environmentIdBySessionId: {},
        taskSessionsById: {},
      },
      loadTaskSessionsForTask: vi.fn(async () => [
        { id: sessionId, task_id: taskId, state: "COMPLETED" } as TaskSession,
      ]),
      setActiveSession: vi.fn(),
      setActiveTask: vi.fn(),
      navigate,
      onOpenChange: vi.fn(),
    });

    await flushSelection();

    expect(navigate).toHaveBeenCalledWith(taskId, sessionId);
  });

  it("opens the replacement of a remembered session when the task has no primary", async () => {
    const taskId = "task-without-primary";
    const navigate = vi.fn();
    const setActiveSession = vi.fn();

    selectTaskFromSheet({
      selectionController: createTaskSheetSelectionController(),
      taskId,
      task: {},
      state: {
        lastSessionByTaskId: { [taskId]: "superseded" },
        environmentIdBySessionId: {},
        taskSessionsById: {},
      },
      loadTaskSessionsForTask: vi.fn(async () => [
        {
          id: "superseded",
          task_id: taskId,
          state: "COMPLETED",
          default_session_id: "replacement",
        } as TaskSession,
        { id: "replacement", task_id: taskId, state: "COMPLETED" } as TaskSession,
      ]),
      setActiveSession,
      setActiveTask: vi.fn(),
      navigate,
      onOpenChange: vi.fn(),
    });
    await flushSelection();

    expect(setActiveSession).toHaveBeenCalledWith(taskId, "replacement");
    expect(navigate).toHaveBeenCalledWith(taskId, "replacement");
  });
});

/** @covers AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.1, AC-UI-TASK-AGENT-TAB-RECONCILIATION-003.3 */
describe("selectTaskFromSheet after a page reload", () => {
  const taskId = "reloaded-task";
  const listed = [
    { id: PRIMARY_SESSION_ID, task_id: taskId, is_primary: true },
    { id: REMEMBERED_SESSION_ID, task_id: taskId },
  ] as TaskSession[];

  it.each([
    ["the stored session", REMEMBERED_SESSION_ID, async () => listed, REMEMBERED_SESSION_ID, []],
    ["the primary for a deleted one", "deleted", async () => listed, PRIMARY_SESSION_ID, []],
    [
      "the primary when the list fails",
      REMEMBERED_SESSION_ID,
      async () => Promise.reject(new Error("offline")),
      PRIMARY_SESSION_ID,
      [{ remember: false }],
    ],
  ])("opens %s", async (_case, stored, load, expected, extra) => {
    setStoredLastSession(taskId, stored);
    const setActiveSession = vi.fn();
    const onOpenChange = vi.fn();
    selectTaskFromSheet({
      selectionController: createTaskSheetSelectionController(),
      taskId,
      task: { primarySessionId: PRIMARY_SESSION_ID },
      state: { lastSessionByTaskId: {}, environmentIdBySessionId: {}, taskSessionsById: {} },
      loadTaskSessionsForTask: vi.fn(load),
      setActiveSession,
      setActiveTask: vi.fn(),
      navigate: vi.fn(),
      onOpenChange,
    });
    await flushSelection();

    expect(setActiveSession.mock.calls).toEqual([[taskId, expected, ...extra]]);
    expect(onOpenChange).toHaveBeenCalledWith(false);
  });

  it("opens the stored session of an archived task when the environment map is empty", async () => {
    setStoredLastSession(taskId, REMEMBERED_SESSION_ID);
    const setActiveSession = vi.fn();
    selectTaskFromSheet({
      selectionController: createTaskSheetSelectionController(),
      taskId,
      task: { isArchived: true, primarySessionId: PRIMARY_SESSION_ID },
      state: { lastSessionByTaskId: {}, environmentIdBySessionId: {}, taskSessionsById: {} },
      loadTaskSessionsForTask: vi.fn(async () => listed),
      setActiveSession,
      setActiveTask: vi.fn(),
      navigate: vi.fn(),
      onOpenChange: vi.fn(),
    });
    await flushSelection();

    expect(setActiveSession).toHaveBeenCalledWith(taskId, REMEMBERED_SESSION_ID);
  });
});
