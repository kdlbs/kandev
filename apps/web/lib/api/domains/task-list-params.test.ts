import { describe, expect, it } from "vitest";
import { applyTaskListParams } from "./task-list-params";

describe("applyTaskListParams", () => {
  it("serialises repeated workflow and repository values and skips empties", () => {
    const url = new URL("http://x/api");
    applyTaskListParams(url, {
      workflowIds: ["a", "b"],
      repositoryIds: ["r1", "", "r2"],
      onlyArchived: true,
    });
    expect(url.searchParams.getAll("workflow_id")).toEqual(["a", "b"]);
    expect(url.searchParams.getAll("repository_id")).toEqual(["r1", "r2"]);
    expect(url.searchParams.get("only_archived")).toBe("true");
  });

  it("keeps the single-value fields working beside the sets", () => {
    const url = new URL("http://x/api");
    applyTaskListParams(url, { workflowId: "w", repositoryId: "r" });
    expect(url.searchParams.getAll("workflow_id")).toEqual(["w"]);
    expect(url.searchParams.getAll("repository_id")).toEqual(["r"]);
  });
});
