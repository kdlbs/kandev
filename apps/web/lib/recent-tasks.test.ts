import { beforeEach, describe, expect, it } from "vitest";
import {
  getRecentTasks,
  getRecentTaskRepositoriesStorageKey,
  findMostRecentTaskForWorkspace,
  MAX_RECENT_TASKS,
  RECENT_TASKS_STORAGE_KEY,
  removeRecentTask,
  setRecentTasks,
  upsertRecentTask,
  type RecentTaskEntry,
} from "./recent-tasks";

const ACCOUNT_A_REPOSITORY = "account-a/app";
const ACCOUNT_B_REPOSITORY = "account-b/api";

function entry(taskId: string, title = taskId): RecentTaskEntry {
  return {
    taskId,
    title,
    visitedAt: `2026-05-02T10:00:${taskId.padStart(2, "0")}Z`,
    repositoryPath: null,
    workflowId: "workflow-1",
    workflowName: "Main Workflow",
    workflowStepTitle: "Todo",
    workspaceId: "workspace-1",
  };
}

describe("recent task storage", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("returns an empty list for malformed storage", () => {
    window.localStorage.setItem(RECENT_TASKS_STORAGE_KEY, "{not json");

    expect(getRecentTasks()).toEqual([]);
  });

  it("keeps legacy visits without preserving old status on write", () => {
    const saved = {
      ...entry("1", "Finished task"),
      taskState: "IN_PROGRESS",
      sessionState: "RUNNING",
    };
    window.localStorage.setItem(RECENT_TASKS_STORAGE_KEY, JSON.stringify([saved]));

    const [visit] = getRecentTasks();
    expect(visit).toMatchObject({
      taskId: "1",
      title: "Finished task",
      visitedAt: saved.visitedAt,
    });
    setRecentTasks([saved]);
    const [stored] = JSON.parse(window.localStorage.getItem(RECENT_TASKS_STORAGE_KEY) ?? "[]");
    expect(stored).not.toHaveProperty("taskState");
    expect(stored).not.toHaveProperty("sessionState");
  });

  it("stores newest visits first and deduplicates by task id", () => {
    upsertRecentTask(entry("1", "First"));
    upsertRecentTask(entry("2", "Second"));
    const result = upsertRecentTask(entry("1", "First updated"));

    expect(result.map((item) => item.taskId)).toEqual(["1", "2"]);
    expect(result[0]?.title).toBe("First updated");
    expect(getRecentTasks().map((item) => item.taskId)).toEqual(["1", "2"]);
  });

  it("caps the list to the maximum recent task count", () => {
    for (let index = 0; index < MAX_RECENT_TASKS + 2; index += 1) {
      upsertRecentTask(entry(String(index), `Task ${index}`));
    }

    const result = getRecentTasks();
    expect(result).toHaveLength(MAX_RECENT_TASKS);
    expect(result[0]?.taskId).toBe(String(MAX_RECENT_TASKS + 1));
    expect(result.some((item) => item.taskId === "0")).toBe(false);
  });

  it("keeps the repository names of a visit and drops malformed ones", () => {
    setRecentTasks([{ ...entry("1"), repositories: ["cloud-app", "cloud-api"] }, entry("2")]);
    expect(getRecentTasks().map((item) => item.repositories)).toEqual([
      ["cloud-app", "cloud-api"],
      undefined,
    ]);

    const malformed = {
      "1": { repositories: "cloud-app" },
      "2": { repositories: ["cloud-app", 7, ""] },
    };
    window.localStorage.setItem(
      getRecentTaskRepositoriesStorageKey("malformed"),
      JSON.stringify(malformed),
    );
    expect(getRecentTasks("malformed").map((item) => item.repositories)).toEqual([
      undefined,
      ["cloud-app"],
    ]);
  });

  it("removes a task from stored recents", () => {
    setRecentTasks([entry("1"), entry("2")]);

    const result = removeRecentTask("1");

    expect(result.map((item) => item.taskId)).toEqual(["2"]);
    expect(getRecentTasks().map((item) => item.taskId)).toEqual(["2"]);
  });

  it("selects the newest task only from the active workspace", () => {
    const missingWorkspace = { ...entry("legacy"), workspaceId: null };
    const entries = [
      entry("foreign"),
      missingWorkspace,
      { ...entry("local"), workspaceId: "workspace-2" },
    ];

    expect(findMostRecentTaskForWorkspace(entries, "workspace-2")?.taskId).toBe("local");
    expect(findMostRecentTaskForWorkspace(entries, "workspace-3")).toBeNull();
  });
});

describe("recent task repository scope", () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it("keeps repository labels scoped when the account changes in the same browser", () => {
    setRecentTasks(
      [
        {
          ...entry("shared-task"),
          repositoryPath: ACCOUNT_A_REPOSITORY,
          repositories: [ACCOUNT_A_REPOSITORY],
        },
      ],
      "user:account-a",
    );

    expect(getRecentTasks("user:account-a")[0]).toMatchObject({
      repositoryPath: ACCOUNT_A_REPOSITORY,
      repositories: [ACCOUNT_A_REPOSITORY],
    });
    expect(getRecentTasks("user:account-b")[0]).toMatchObject({
      repositoryPath: undefined,
      repositories: undefined,
    });

    setRecentTasks(
      [
        {
          ...entry("shared-task"),
          repositoryPath: ACCOUNT_B_REPOSITORY,
          repositories: [ACCOUNT_B_REPOSITORY],
        },
      ],
      "user:account-b",
    );

    expect(getRecentTasks("user:account-a")[0]?.repositories).toEqual([ACCOUNT_A_REPOSITORY]);
    expect(getRecentTasks("user:account-b")[0]?.repositories).toEqual([ACCOUNT_B_REPOSITORY]);
    const [stored] = JSON.parse(window.localStorage.getItem(RECENT_TASKS_STORAGE_KEY) ?? "[]");
    expect(stored).not.toHaveProperty("repositoryPath");
    expect(stored).not.toHaveProperty("repositories");
  });
});
