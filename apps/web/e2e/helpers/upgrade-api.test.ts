// @vitest-environment node
import { expect, it, vi } from "vitest";
import type { UpgradeBackend } from "../fixtures/upgrade-backend";
import { moveUpgradeTask, stopActiveUpgradeTurn } from "./upgrade-api";
import { resumeUpgradeTask } from "./upgrade-lifecycle";

it.each([
  {
    name: "waits for startup to restore the interrupted session",
    firstStatus: { is_agent_running: false, startup_recovery_active: true },
    laterStatus: { is_agent_running: true },
    expectedActions: ["task.session.status", "task.session.status"],
  },
  {
    name: "explicitly recovers a detached session",
    firstStatus: { is_agent_running: false },
    laterStatus: { is_agent_running: false },
    expectedActions: ["task.session.status", "session.recover"],
  },
])("$name before sending a follow-up", async ({ firstStatus, laterStatus, expectedActions }) => {
  const task = { id: "interrupted-task", session_id: "interrupted-session" };
  const status = vi.fn().mockResolvedValueOnce(firstStatus).mockResolvedValue(laterStatus);
  const wsRequest = vi.fn(
    async (action: string, target: { task_id: string; session_id: string }) => {
      expect(target).toMatchObject({ task_id: task.id, session_id: task.session_id });
      if (action === "session.recover") {
        if (laterStatus.is_agent_running) throw new Error("execution already running");
        expect(target).toHaveProperty("action", "resume");
        return { session_id: task.session_id };
      }
      return status();
    },
  );
  const addUserMessage = vi.fn();
  const backend = {
    api: {
      wsRequest,
      addUserMessage,
      listSessionMessages: vi
        .fn()
        .mockResolvedValueOnce({ messages: [{ content: "simple mock response" }] })
        .mockResolvedValue({
          messages: [{ content: "simple mock response" }, { content: "simple mock response" }],
        }),
      listTaskSessions: vi.fn().mockResolvedValue({
        sessions: [{ id: "interrupted-session", state: "WAITING_FOR_INPUT" }],
      }),
    },
  } as unknown as UpgradeBackend;
  await resumeUpgradeTask(backend, task, "agent-profile", "executor-profile");

  expect(wsRequest.mock.calls.map(([action]) => action)).toEqual(expectedActions);
  expect(addUserMessage).toHaveBeenCalledExactlyOnceWith(
    task.id,
    task.session_id,
    "/e2e:simple-message",
  );
});

it("waits for the agent to accept the running turn before stopping it", async () => {
  const marker = "Upgrade turn accepted";
  const addUserMessage = vi.fn();
  const listTaskSessions = vi
    .fn()
    .mockResolvedValue({ sessions: [{ id: "session", state: "RUNNING" }] });
  const listSessionMessages = vi
    .fn()
    .mockResolvedValueOnce({
      messages: [
        { id: "old", author_type: "agent", content: "simple mock response" },
        { id: "prompt", author_type: "user", content: `/e2e:cancel-hold ${marker}` },
      ],
    })
    .mockResolvedValue({
      messages: [{ id: "reply", author_type: "agent", content: `${marker}\n` }],
    });
  const stopSession = vi.fn(async () => {
    expect(listSessionMessages).toHaveBeenCalledTimes(2);
    return { success: true };
  });

  await stopActiveUpgradeTurn(
    { addUserMessage, listTaskSessions, listSessionMessages, stopSession },
    "task",
    "session",
  );
  expect(addUserMessage).toHaveBeenCalledExactlyOnceWith(
    "task",
    "session",
    `/e2e:cancel-hold ${marker}`,
  );
  expect(stopSession).toHaveBeenCalledExactlyOnceWith({ session_id: "session" });
});

it("waits for review on the source step and propagates a move conflict without retrying", async () => {
  const task = { id: "task", title: "Upgrade", workflow_step_id: "source" };
  const getTask = vi
    .fn()
    .mockResolvedValueOnce({ ...task, state: "IN_PROGRESS" })
    .mockResolvedValueOnce({ ...task, state: "REVIEW", workflow_step_id: "other" })
    .mockResolvedValue({ ...task, state: "REVIEW" });
  const conflict = new Error("workflow_change_conflict");
  const moveTask = vi.fn().mockRejectedValue(conflict);

  await expect(
    moveUpgradeTask({ getTask, moveTask }, task.id, "flow", "source", "target"),
  ).rejects.toBe(conflict);
  expect(getTask).toHaveBeenCalledTimes(3);
  expect(moveTask).toHaveBeenCalledExactlyOnceWith(task.id, "flow", "target");
});
