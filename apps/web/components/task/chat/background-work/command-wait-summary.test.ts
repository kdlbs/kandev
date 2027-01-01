import { createInstance, type TFunction } from "i18next";
import { describe, expect, it } from "vitest";
import messages from "@/src/locales/en/task.json";
import type { RunState, WorkloadRunObservation } from "@/lib/types/background-work";
import type { CommandWait } from "@/lib/types/http";
import { commandWaitFooter, summarizeBackgroundWork } from "./command-wait-summary";

function workload(
  workId: string,
  state: RunState,
  kind: WorkloadRunObservation["kind"] = "shell",
): WorkloadRunObservation {
  return {
    work_id: workId,
    title: workId,
    kind,
    state,
    capabilities: {
      discovery: "snapshot",
      output: "none",
      transcript: false,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    },
    revision: 1,
  };
}

function wait(overrides: Partial<CommandWait> = {}): CommandWait {
  return {
    phase: "live",
    active: 0,
    started: 0,
    observed: 0,
    completed: 0,
    failed: 0,
    interrupted: 0,
    ...overrides,
  };
}

async function english(): Promise<TFunction> {
  return createInstance().init({ lng: "en", resources: { en: { task: messages } } });
}

describe("command wait summary", () => {
  it.each([
    ["live", 1, [], undefined, "OpenCode continues when it finishes."],
    ["live", 2, [], undefined, "OpenCode continues when they finish."],
    ["awaiting", 0, [], "1 failed", "Waiting for OpenCode to continue."],
    ["inspect", 0, [], "1 failed", "Send a message to carry on."],
    ["lost", 0, ["a"], "1 unconfirmed", "Connection lost. Checking again."],
    ["unknown", 0, ["a"], "1 unconfirmed", "One command may still be running."],
    ["unknown", 0, ["a", "b"], "2 unconfirmed", "2 commands may still be running."],
  ] as const)(
    "keeps %s counts and guidance before workloads load",
    async (phase, active, missing, label, footer) => {
      const t = await createInstance().init({ lng: "en", resources: { en: { task: messages } } });
      const wait = {
        phase,
        active,
        unconfirmed_work_ids: [...missing],
        completed: 2,
        failed: 1,
        interrupted: 1,
        started: 1,
        observed: 2,
      };
      expect(summarizeBackgroundWork([], [], wait, t)).toMatchObject({
        count: active,
        label,
        workloads: [],
      });
      expect(commandWaitFooter(wait, t)).toContain(footer);
    },
  );
});

describe("background subagent filtering", () => {
  it("does not count or list subagent workloads as background jobs", async () => {
    const t = await english();
    const subagent = workload("sub-1", "running", "subagent");
    expect(summarizeBackgroundWork([subagent], [subagent], null, t)).toEqual({
      count: 0,
      label: undefined,
      workloads: [],
    });
    const shell = workload("shell-1", "running");
    expect(summarizeBackgroundWork([shell, subagent], [shell, subagent], null, t)).toMatchObject({
      count: 1,
      workloads: [shell],
    });
  });

  it("keeps background wait counts correct when a wait references a subagent", async () => {
    const t = await english();
    const subagent = workload("sub-1", "running", "subagent");
    expect(
      summarizeBackgroundWork(
        [subagent],
        [subagent],
        wait({ active: 1, live_work_ids: ["sub-1"] }),
        t,
      ),
    ).toMatchObject({ count: 0, label: undefined, workloads: [] });

    const shell = workload("shell-1", "running");
    const both = summarizeBackgroundWork(
      [shell, subagent],
      [shell, subagent],
      wait({ active: 2, live_work_ids: ["shell-1", "sub-1"] }),
      t,
    );
    expect(both).toMatchObject({ count: 1, workloads: [shell] });
    expect(both.label).toBeUndefined();

    const finishedSubagent = workload("sub-1", "failed", "subagent");
    expect(
      summarizeBackgroundWork(
        [],
        [finishedSubagent],
        wait({
          phase: "inspect",
          failed: 1,
          finished_work_ids: ["sub-1"],
        }),
        t,
      ),
    ).toMatchObject({ count: 0, label: undefined, workloads: [] });

    const finishedShell = workload("shell-1", "failed");
    expect(
      summarizeBackgroundWork(
        [],
        [finishedShell, finishedSubagent],
        wait({
          phase: "inspect",
          failed: 2,
          finished_work_ids: ["shell-1", "sub-1"],
        }),
        t,
      ),
    ).toMatchObject({
      count: 0,
      label: "1 failed",
      workloads: [finishedShell],
    });

    expect(
      summarizeBackgroundWork(
        [shell],
        [shell, finishedSubagent],
        wait({
          phase: "inspect",
          failed: 1,
          finished_work_ids: ["sub-1"],
        }),
        t,
      ),
    ).toMatchObject({ count: 1, label: undefined, workloads: [shell] });
  });
});
