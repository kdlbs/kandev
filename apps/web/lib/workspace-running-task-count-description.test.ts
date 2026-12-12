import type { TFunction } from "i18next";
import { describe, expect, it } from "vitest";

import { workspaceRunningTaskCountDescription } from "./workspace-running-task-count-description";

const t = ((key: string, values?: { count?: number; name?: string }) =>
  `${key}:${values?.count ?? ""}:${values?.name ?? ""}`) as TFunction;

describe("workspaceRunningTaskCountDescription", () => {
  it("names the workspace and count for singular and plural values", () => {
    expect(
      workspaceRunningTaskCountDescription(t, "Default", {
        status: "ready",
        runningTasks: 1,
      }),
    ).toBe("sidebar:runningTaskCount:1:Default");
    expect(
      workspaceRunningTaskCountDescription(t, "Default", {
        status: "ready",
        runningTasks: 0,
      }),
    ).toBe("sidebar:runningTaskCount:0:Default");
    expect(
      workspaceRunningTaskCountDescription(t, "Default", {
        status: "ready",
        runningTasks: 3,
      }),
    ).toBe("sidebar:runningTaskCount:3:Default");
  });

  it("uses the unknown description when a row is unavailable or missing", () => {
    expect(
      workspaceRunningTaskCountDescription(t, "Default", {
        status: "unavailable",
        runningTasks: null,
      }),
    ).toBe("sidebar:runningTaskCountUnknown::Default");
    expect(workspaceRunningTaskCountDescription(t, "Default", undefined)).toBe(
      "sidebar:runningTaskCountUnknown::Default",
    );
  });
});
