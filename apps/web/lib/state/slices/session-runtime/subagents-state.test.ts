import { beforeEach, describe, expect, it } from "vitest";
import { create } from "zustand";
import { immer } from "zustand/middleware/immer";
import type { SubagentRun } from "@/lib/types/subagent-run";
import { createSessionRuntimeSlice, purgeSessionRuntimeState } from "./session-runtime-slice";
import type { SessionRuntimeSlice } from "./types";

const SESSION_ID = "session-1";
const BASE_TIME = "2026-12-30T10:00:00Z";
const UPDATED_TIME = "2026-12-30T10:01:00Z";
const LATEST_TIME = "2026-12-30T10:05:00Z";

function run(id: string, overrides: Partial<SubagentRun> = {}): SubagentRun {
  return {
    tool_call_id: id,
    title: `Title ${id}`,
    source_message_id: `msg-${id}`,
    result_preview: `Result ${id}`,
    is_async: false,
    observed_at: BASE_TIME,
    updated_at: BASE_TIME,
    has_details: true,
    ...overrides,
  };
}

function makeStore() {
  return create<SessionRuntimeSlice>()(immer<SessionRuntimeSlice>(createSessionRuntimeSlice));
}

describe("subagent runtime store", () => {
  let store: ReturnType<typeof makeStore>;

  beforeEach(() => {
    store = makeStore();
  });

  it("sets a full list, upserts rows and clears one session", () => {
    store.getState().setSubagentRuns(SESSION_ID, [run("a"), run("b")]);
    expect(
      store.getState().subagents.runsBySessionId[SESSION_ID]?.map((row) => row.tool_call_id),
    ).toEqual(["a", "b"]);

    store.getState().upsertSubagentRun(SESSION_ID, run("c"));
    store.getState().upsertSubagentRun(
      SESSION_ID,
      run("a", {
        updated_at: UPDATED_TIME,
        title: "Updated A",
      }),
    );
    expect(
      store.getState().subagents.runsBySessionId[SESSION_ID]?.map((row) => row.tool_call_id),
    ).toEqual(["a", "b", "c"]);
    expect(store.getState().subagents.runsBySessionId[SESSION_ID]?.[0]?.title).toBe("Updated A");

    store.getState().clearSubagentRuns(SESSION_ID);
    expect(store.getState().subagents.runsBySessionId[SESSION_ID]).toBeUndefined();
  });

  it("does not replace a row with an older updated_at", () => {
    store.getState().upsertSubagentRun(
      SESSION_ID,
      run("a", {
        updated_at: LATEST_TIME,
        title: "Newest",
      }),
    );
    store.getState().upsertSubagentRun(
      SESSION_ID,
      run("a", {
        updated_at: BASE_TIME,
        title: "Older",
        tool_status: "failed",
      }),
    );
    const row = store.getState().subagents.runsBySessionId[SESSION_ID]?.[0];
    expect(row?.title).toBe("Newest");
    expect(row?.tool_status).toBeUndefined();
  });

  it("does not erase known title, source_message_id or result_preview on update", () => {
    store.getState().setSubagentRuns(SESSION_ID, [
      run("a", {
        title: "Known title",
        source_message_id: "known-source",
        result_preview: "known result",
        model: "grok-4.7",
      }),
    ]);
    store.getState().upsertSubagentRun(SESSION_ID, {
      tool_call_id: "a",
      title: "",
      source_message_id: "",
      result_preview: "",
      is_async: false,
      observed_at: UPDATED_TIME,
      updated_at: UPDATED_TIME,
      has_details: true,
      agent_status: "completed",
    });
    const row = store.getState().subagents.runsBySessionId[SESSION_ID]?.[0];
    expect(row).toMatchObject({
      title: "Known title",
      source_message_id: "known-source",
      result_preview: "known result",
      model: "grok-4.7",
      agent_status: "completed",
    });
  });

  it("preserves a newer row when a full list carries an older snapshot row", () => {
    store.getState().setSubagentRuns(SESSION_ID, [
      run("a", {
        updated_at: LATEST_TIME,
        title: "Live title",
      }),
    ]);
    store
      .getState()
      .setSubagentRuns(SESSION_ID, [
        run("a", { updated_at: BASE_TIME, title: "Snapshot title" }),
        run("b"),
      ]);
    expect(store.getState().subagents.runsBySessionId[SESSION_ID]).toEqual([
      expect.objectContaining({ tool_call_id: "a", title: "Live title" }),
      expect.objectContaining({ tool_call_id: "b" }),
    ]);
  });

  it("purges subagent rows with the session runtime", () => {
    store.getState().setSubagentRuns(SESSION_ID, [run("a")]);
    store.getState().setSubagentRuns("other", [run("b")]);
    store.setState((draft) => purgeSessionRuntimeState(draft, SESSION_ID));
    expect(store.getState().subagents.runsBySessionId[SESSION_ID]).toBeUndefined();
    expect(store.getState().subagents.runsBySessionId.other).toHaveLength(1);
  });
});
