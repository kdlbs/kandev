// @vitest-environment node
import { expect, it, vi } from "vitest";
import { moveUpgradeTask, stopActiveUpgradeTurn } from "./upgrade-api";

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
