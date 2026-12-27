import { describe, expect, it } from "vitest";
import type {
  TurnProcessGroupListResponse,
  WorkloadRunObservation,
} from "@/lib/types/background-work";
import { projectTurnProcessGroups } from "./turn-process-groups";

const STARTED_AT = "2026-12-24T20:00:00Z";

const reported: WorkloadRunObservation = {
  work_id: "reported",
  run_id: "run-1",
  kind: "shell",
  title: "Reported shell",
  command: "sleep 30",
  state: "running",
  capabilities: {
    discovery: "snapshot",
    output: "stream",
    transcript: false,
    parentage: false,
    reasoning_summary: false,
    attributable_usage: false,
  },
  revision: 1,
};

function snapshot(
  status: TurnProcessGroupListResponse["status"],
  groups: TurnProcessGroupListResponse["groups"] = [],
): TurnProcessGroupListResponse {
  return { status, hold_revision: "hold-1", groups };
}

describe("turn process group projection", () => {
  it("adds a stop control only for a unique reported-work match", () => {
    const result = projectTurnProcessGroups(
      [reported],
      snapshot("known", [
        {
          handle: "opaque-handle",
          command: "sleep 30",
          started_at: STARTED_AT,
          matched_work_id: "reported",
          stop_available: true,
        },
      ]),
    );

    expect(result.workloads).toHaveLength(1);
    expect(result.workloads[0]?.capabilities.actions?.stop).toEqual({
      supported: true,
      available: true,
    });
    expect(result.handleByWorkId).toEqual({ reported: "opaque-handle" });
    expect(result.unreportedWorkIds.size).toBe(0);
  });

  it("shows unreported commands without output and preserves ambiguous no-control state", () => {
    const result = projectTurnProcessGroups(
      [reported],
      snapshot("known", [
        {
          handle: "unreported-handle",
          command: "sleep 31",
          started_at: STARTED_AT,
          stop_available: true,
        },
        {
          handle: "ambiguous-handle",
          command: "sleep 32",
          started_at: STARTED_AT,
          stop_available: false,
        },
      ]),
    );

    expect(result.workloads.map((work) => work.work_id)).toEqual([
      "reported",
      "turn-process-group:unreported-handle",
      "turn-process-group:ambiguous-handle",
    ]);
    expect(result.workloads[1]).toMatchObject({
      command: "sleep 31",
      output: "",
      state: "running",
      capabilities: { output: "none", actions: { stop: { supported: true, available: true } } },
    });
    expect(result.workloads[2]?.capabilities.actions?.stop).toBeUndefined();
    expect(result.handleByWorkId).toEqual({
      "turn-process-group:unreported-handle": "unreported-handle",
    });
    expect(result.unreportedWorkIds).toEqual(
      new Set(["turn-process-group:unreported-handle", "turn-process-group:ambiguous-handle"]),
    );
  });

  it("shows verified rows with the incomplete-inventory warning", () => {
    const result = projectTurnProcessGroups(
      [reported],
      snapshot("unknown", [
        {
          handle: "retained-handle",
          command: "sleep 31",
          started_at: STARTED_AT,
          stop_available: true,
        },
      ]),
    );

    expect(result.status).toBe("unknown");
    expect(result.workloads.map((work) => work.work_id)).toEqual([
      "reported",
      "turn-process-group:retained-handle",
    ]);
    expect(result.handleByWorkId).toEqual({
      "turn-process-group:retained-handle": "retained-handle",
    });
  });
});
