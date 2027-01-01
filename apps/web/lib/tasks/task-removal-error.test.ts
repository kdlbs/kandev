import { describe, expect, it } from "vitest";
import { ApiError } from "@/lib/api/client";
import { taskRemovalFailureTitleKey } from "./task-removal-error";

describe("taskRemovalFailureTitleKey", () => {
  it("returns the localized failure title key for generic archive and delete errors", () => {
    expect(taskRemovalFailureTitleKey("archive", new Error("offline"))).toBe(
      "tasks:failedToArchiveTask",
    );
    expect(taskRemovalFailureTitleKey("delete", new Error("offline"))).toBe(
      "tasks:failedToDeleteTask",
    );
  });

  it("skips the generic delete notice when a dirty-worktree confirmation already reports it", () => {
    const error = new ApiError("task worktree contains local changes", 409, {
      error_code: "task_delete_dirty_worktree",
    });

    expect(taskRemovalFailureTitleKey("delete", error)).toBeNull();
  });
});
