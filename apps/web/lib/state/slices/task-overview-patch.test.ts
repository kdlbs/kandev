import { describe, expect, it } from "vitest";
import { taskOverviewPatch } from "./task-overview-patch";

describe("taskOverviewPatch provenance", () => {
  it("marks an event carrying canonical fields as full", () => {
    const patch = taskOverviewPatch({
      task_id: "task-1",
      workflow_id: "workflow",
      description: "full description",
      repositories: [
        { id: "repo-1", repository_id: "repository", base_branch: "main", position: 0 },
      ],
    });
    expect(patch.projection).toBe("full");
  });

  it("keeps an event without canonical fields partial", () => {
    const patch = taskOverviewPatch({
      task_id: "task-1",
      workflow_id: "workflow",
      state: "IN_PROGRESS",
      updated_at: "2026-12-10T00:00:00Z",
    });
    expect(patch.projection).toBe("partial");
  });
});
