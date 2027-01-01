import { describe, expect, it } from "vitest";
import { ApiError } from "@/lib/api/client";
import { workspaceSourceErrorMessage } from "./workspace-source-error-copy";

describe("workspace source error copy", () => {
  it("localizes managed task-worktree folder rejection", () => {
    const error = new ApiError("raw backend message", 400, {
      error: "raw backend message",
      error_code: "workspace_folder_managed_task_root",
    });

    expect(workspaceSourceErrorMessage(error)).toBe(
      "This folder is inside a Kandev-managed task workspace, which is removed when that task is deleted. Choose a folder outside Kandev's workspace directory.",
    );
  });

  it("leaves unknown errors to their caller", () => {
    expect(workspaceSourceErrorMessage(new Error("unknown"))).toBeUndefined();
    expect(
      workspaceSourceErrorMessage(
        new ApiError("unknown", 400, { error_code: "workspace_source_unknown" }),
      ),
    ).toBeUndefined();
  });
});
