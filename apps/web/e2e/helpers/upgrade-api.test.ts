// @vitest-environment node
import { expect, it, vi } from "vitest";
import { moveUpgradeTask } from "./upgrade-api";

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
