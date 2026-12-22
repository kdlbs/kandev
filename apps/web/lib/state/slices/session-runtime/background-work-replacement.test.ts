import { beforeEach, describe, expect, it } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import { createSessionRuntimeSlice } from "./session-runtime-slice";
import type { SessionRuntimeSlice } from "./types";
import type { WorkloadRunObservation, WorkloadCapabilities } from "@/lib/types/background-work";

function makeStore() {
  return create<SessionRuntimeSlice>()(immer<SessionRuntimeSlice>(createSessionRuntimeSlice));
}

const SESSION_ID = "session-replacement";
const CANONICAL_ID = "native:shell-launch";

function declaredCapabilities(): WorkloadCapabilities {
  return {
    discovery: "snapshot",
    output: "stream",
    transcript: false,
    parentage: false,
    reasoning_summary: false,
    attributable_usage: false,
  };
}

function observation(overrides: Partial<WorkloadRunObservation> = {}): WorkloadRunObservation {
  return {
    work_id: CANONICAL_ID,
    title: "Disposable job",
    kind: "shell",
    state: "running",
    capabilities: declaredCapabilities(),
    revision: 1,
    ...overrides,
  };
}

describe("background workload replacement updates", () => {
  let store: ReturnType<typeof makeStore>;

  beforeEach(() => {
    store = makeStore();
  });

  it("removes consolidated identities from a live replacement update", () => {
    const legacyId = "native:shell:terminal-1";
    const canonicalId = CANONICAL_ID;
    store
      .getState()
      .setBackgroundWorkloads(SESSION_ID, [
        observation({ work_id: legacyId, state: "running", revision: 1 }),
        observation({ work_id: "sibling", state: "running", revision: 1 }),
      ]);
    store.getState().setActiveBackgroundWorkload(SESSION_ID, legacyId);

    store.getState().updateBackgroundWorkload(
      SESSION_ID,
      observation({
        work_id: canonicalId,
        state: "ended",
        revision: 2,
        replaced_work_ids: [legacyId],
      }),
    );

    const state = store.getState().backgroundWork;
    const workloads = state.workloadsBySessionId[SESSION_ID]!;
    expect(workloads.map((work) => work.work_id)).toEqual(["sibling", canonicalId]);
    expect(workloads[1]!.state).toBe("ended");
    expect((workloads[1] as { replaced_work_ids?: string[] }).replaced_work_ids).toBeUndefined();
    expect(state.activeWorkIdBySessionId[SESSION_ID]).toBe(canonicalId);
  });

  it("removes consolidated identities even when the canonical update is stale", () => {
    const legacyId = "native:shell:terminal-1";
    const canonicalId = CANONICAL_ID;
    store
      .getState()
      .setBackgroundWorkloads(SESSION_ID, [
        observation({ work_id: legacyId, state: "running", revision: 1 }),
        observation({ work_id: canonicalId, state: "ended", revision: 4 }),
      ]);

    store.getState().updateBackgroundWorkload(
      SESSION_ID,
      observation({
        work_id: canonicalId,
        state: "running",
        revision: 3,
        replaced_work_ids: [legacyId],
      }),
    );

    const workloads = store.getState().backgroundWork.workloadsBySessionId[SESSION_ID]!;
    expect(workloads.map((work) => work.work_id)).toEqual([canonicalId]);
    expect(workloads[0]!.state).toBe("ended");
    expect(workloads[0]!.revision).toBe(4);
  });

  it("keeps unrelated workloads named like Object prototype properties", () => {
    store
      .getState()
      .setBackgroundWorkloads(SESSION_ID, [
        observation({ work_id: "constructor", state: "running", revision: 1 }),
        observation({ work_id: CANONICAL_ID, state: "running", revision: 1 }),
      ]);

    store.getState().updateBackgroundWorkload(
      SESSION_ID,
      observation({
        work_id: "launch",
        state: "ended",
        revision: 2,
        replaced_work_ids: ["constructor"],
      }),
    );
    store
      .getState()
      .updateBackgroundWorkload(
        SESSION_ID,
        observation({ work_id: "toString", state: "running", revision: 1 }),
      );

    expect(
      store.getState().backgroundWork.workloadsBySessionId[SESSION_ID]?.map((work) => work.work_id),
    ).toEqual([CANONICAL_ID, "launch", "toString"]);
  });
});
