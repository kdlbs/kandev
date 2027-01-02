import { describe, expect, it } from "vitest";
import type { UnarchiveTaskResponse } from "@/lib/api/domains/kanban-api";
import { unarchiveToastPayload } from "./unarchive-feedback";

function response(overrides: Partial<UnarchiveTaskResponse> = {}): UnarchiveTaskResponse {
  return {
    success: true,
    cascade_id: "",
    unarchived_ids: ["t1"],
    skipped_ids: [],
    affected_group_ids: [],
    recovery: [],
    workspace_recovery: [],
    ...overrides,
  };
}

describe("unarchiveToastPayload", () => {
  it("reports success when every branch is recoverable and there are no other warnings", () => {
    const payload = unarchiveToastPayload(
      response({
        recovery: [
          {
            task_id: "t1",
            repository_id: "r1",
            repository_name: "web",
            branch: "feat/x",
            status: "remote",
          },
          {
            task_id: "t1",
            repository_id: "r2",
            repository_name: "api",
            branch: "feat/y",
            status: "local",
          },
        ],
      }),
    );
    expect(payload.title).toBe("Task unarchived");
    expect(payload.variant).toBe("success");
    expect(payload.duration).toBeUndefined();
    expect(payload.description).toBe("The task has been restored.");
  });

  it("shows warning lines in the documented order and counts restored subtasks", () => {
    const payload = unarchiveToastPayload(
      response({
        follow_up_incomplete: true,
        unarchived_ids: ["t1", "t2"],
        workspace_recovery: [{ task_id: "t1", status: "failed", message: "/private/task/path" }],
        recovery: [
          {
            task_id: "t1",
            repository_id: "r-docs",
            repository_name: "docs",
            branch: "feat/docs",
            status: "unknown",
          },
          {
            task_id: "t1",
            repository_id: "r-web",
            repository_name: "web",
            branch: "feat/login",
            status: "missing",
          },
          {
            task_id: "t1",
            repository_id: "r-api",
            repository_name: "api",
            branch: "feat/login",
            status: "changed",
          },
        ],
      }),
    );

    expect(payload.title).toBe("Task and 1 subtask unarchived");
    expect(payload.variant).toBeUndefined();
    expect(payload.duration).toBe(10_000);
    expect(payload.description.split("\n")).toEqual([
      "Some related data could not be restored.",
      "Stored workspace files could not be restored.",
      "Changed after the archive: api: feat/login.",
      "Not found locally or in the last fetched remote state: web: feat/login. The next session checks the remote.",
      "Could not be checked: docs: feat/docs.",
    ]);
    expect(payload.description).not.toContain("/private/task/path");
  });
});

describe("unarchiveToastPayload subtasks and branch limits", () => {
  it("shows no branch names for recoverable branches and uses a short success description", () => {
    const payload = unarchiveToastPayload(
      response({
        unarchived_ids: ["t1", "t2", "t3"],
        recovery: [
          {
            task_id: "t1",
            repository_id: "r1",
            repository_name: "web",
            branch: "feat/x",
            status: "local",
          },
          {
            task_id: "t1",
            repository_id: "r1",
            repository_name: "web",
            branch: "feat/y",
            status: "remote",
          },
        ],
      }),
    );
    expect(payload.title).toBe("Task and 2 subtasks unarchived");
    expect(payload.description).toBe("The task has been restored.");
  });

  it("limits each branch warning to three names and reports the remaining count", () => {
    const payload = unarchiveToastPayload(
      response({
        recovery: Array.from({ length: 5 }, (_, i) => ({
          task_id: "t1",
          repository_id: "r1",
          repository_name: "web",
          branch: `feat/${i + 1}`,
          status: "missing" as const,
        })),
      }),
    );
    expect(payload.description).toContain("feat/1, feat/2, feat/3 and 2 more branches");
    expect(payload.description).not.toContain("feat/4");
    expect(payload.description).not.toContain("feat/5");
  });

  it("tolerates responses without optional recovery details", () => {
    const payload = unarchiveToastPayload(
      response({
        recovery: undefined as unknown as UnarchiveTaskResponse["recovery"],
        workspace_recovery: undefined,
      }),
    );
    expect(payload.variant).toBe("success");
    expect(payload.description).toBe("The task has been restored.");
  });
});
