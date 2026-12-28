import { describe, expect, it } from "vitest";
import { workflowId, workspaceId } from "@/lib/types/ids";
import { buildWorkflowTasksHref } from "./workflow-tasks-link";

describe("buildWorkflowTasksHref", () => {
  it("keeps the task listing scoped to the workflow's workspace and workflow", () => {
    expect(
      buildWorkflowTasksHref({
        id: workflowId("flow/1"),
        workspace_id: workspaceId("workspace 1"),
      }),
    ).toBe("/tasks?workspace=workspace+1&workflow=flow%2F1");
  });
});
