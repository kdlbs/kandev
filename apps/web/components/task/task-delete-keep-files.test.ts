import { describe, expect, it } from "vitest";
import type { TaskDeletePreflightScope } from "@/lib/api/domains/kanban-api";
import { resolveTaskDeleteKeepFilesState } from "@/lib/task-delete-keep-files";
import { getKeepFilesExplanation } from "./task-delete-keep-files";

function makeScope(overrides: Partial<TaskDeletePreflightScope> = {}): TaskDeletePreflightScope {
  return {
    folder_only_host: false,
    folders: [],
    folder_count: 0,
    folder_task_count: 0,
    locations: [],
    cleanup_executor_counts: {},
    task: {
      executor_type: "local",
      executor_name: "Local",
      location: "host",
      repositories: [],
      folders: [],
    },
    ...overrides,
  };
}

describe("resolveTaskDeleteKeepFilesState", () => {
  it.each([
    { inspection: "complete" as const, consent: false, hidden: true },
    { inspection: "not_requested" as const, consent: false, hidden: true },
    { inspection: "unknown" as const, consent: false, hidden: false },
    { inspection: "complete" as const, consent: true, hidden: false },
  ])("uses folder-only scope and preflight safety (%o)", ({ inspection, consent, hidden }) => {
    const state = resolveTaskDeleteKeepFilesState(
      true,
      makeScope({ folder_only_host: true }),
      consent,
      inspection,
    );

    expect(state.hideKeepFiles).toBe(hidden);
    expect(state.effectiveKeepFiles).toBe(!hidden);
  });

  it("keeps the selected choice when the scope is not folder-only or is missing", () => {
    expect(resolveTaskDeleteKeepFilesState(true, makeScope(), false, "complete")).toEqual({
      hideKeepFiles: false,
      effectiveKeepFiles: true,
    });
    expect(resolveTaskDeleteKeepFilesState(true, undefined, false, undefined)).toEqual({
      hideKeepFiles: false,
      effectiveKeepFiles: true,
    });
  });
});

describe("getKeepFilesExplanation", () => {
  it.each([
    ["host", "task:deleteKeepFilesInfoHost"],
    ["host_container", "task:deleteKeepFilesInfoHostContainer"],
    ["remote", "task:deleteKeepFilesInfoRemote"],
  ] as const)("selects the %s explanation", (location, key) => {
    const scope = makeScope({
      task: {
        executor_type: "plugin_remote",
        executor_name: "Kubernetes",
        location,
        repositories: [],
        folders: [],
      },
    });
    expect(getKeepFilesExplanation(false, scope)?.key).toBe(key);
  });

  it("uses a bulk explanation and omits an unknown single-task location", () => {
    expect(getKeepFilesExplanation(true, undefined)).toEqual({
      key: "task:deleteKeepFilesInfoBulk",
    });
    expect(
      getKeepFilesExplanation(
        false,
        makeScope({
          task: {
            executor_type: "",
            executor_name: "",
            location: "",
            repositories: [],
            folders: [],
          },
        }),
      ),
    ).toBeNull();
  });

  it("falls back from the executor name to its type for remote copy", () => {
    const scope = makeScope({
      task: {
        executor_type: "plugin_remote",
        executor_name: "",
        location: "remote",
        repositories: [],
        folders: [],
      },
    });
    expect(getKeepFilesExplanation(false, scope)).toEqual({
      key: "task:deleteKeepFilesInfoRemote",
      executor: "plugin_remote",
    });
  });
});
