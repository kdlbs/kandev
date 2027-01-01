import { describe, expect, it } from "vitest";
import { defaultWorkspaceRunningTaskCountsState } from "@/lib/state/slices/workspace/workspace-running-counts";
import { summarizeRunningTasks } from "./workspace-overview-summary";

const boards = [
  { id: "alpha", name: "Alpha" },
  { id: "beta", name: "Beta" },
  { id: "gamma", name: "Gamma" },
];

describe("summarizeRunningTasks", () => {
  it("stays loading until the shell snapshot is accepted", () => {
    expect(summarizeRunningTasks(boards, defaultWorkspaceRunningTaskCountsState)).toMatchObject({
      status: "loading",
      total: 0,
      boardsWithRunning: [],
    });
  });

  it("sums known running tasks and lists only eligible boards with positive counts", () => {
    const summary = summarizeRunningTasks(boards, {
      ...defaultWorkspaceRunningTaskCountsState,
      loaded: true,
      byWorkspaceId: {
        alpha: { status: "ready", runningTasks: 2 },
        beta: { status: "ready", runningTasks: 0 },
        gamma: { status: "ready", runningTasks: 1 },
        office: { status: "ready", runningTasks: 99 },
      },
    });
    expect(summary).toEqual({
      status: "ready",
      total: 3,
      boardsWithRunning: [boards[0], boards[2]],
      unavailableBoards: [],
    });
  });

  it("reports partial and unavailable states without treating unknown rows as zero", () => {
    const partial = summarizeRunningTasks(boards, {
      ...defaultWorkspaceRunningTaskCountsState,
      loaded: true,
      byWorkspaceId: {
        alpha: { status: "ready", runningTasks: 2 },
        beta: { status: "unavailable", runningTasks: null },
        gamma: { status: "ready", runningTasks: 0 },
      },
    });
    expect(partial).toMatchObject({
      status: "partial",
      total: 2,
      boardsWithRunning: [boards[0]],
      unavailableBoards: [boards[1]],
    });
    expect(
      summarizeRunningTasks(boards, {
        ...defaultWorkspaceRunningTaskCountsState,
        loaded: true,
        byWorkspaceId: {
          alpha: { status: "unavailable", runningTasks: null },
          beta: { status: "unavailable", runningTasks: null },
          gamma: { status: "unavailable", runningTasks: null },
        },
      }).status,
    ).toBe("unavailable");
  });

  it("shows a ready zero when every eligible board has no running work", () => {
    expect(
      summarizeRunningTasks(boards, {
        ...defaultWorkspaceRunningTaskCountsState,
        loaded: true,
        byWorkspaceId: {
          alpha: { status: "ready", runningTasks: 0 },
          beta: { status: "ready", runningTasks: 0 },
          gamma: { status: "ready", runningTasks: 0 },
        },
      }),
    ).toMatchObject({ status: "ready", total: 0, boardsWithRunning: [] });
  });
});
