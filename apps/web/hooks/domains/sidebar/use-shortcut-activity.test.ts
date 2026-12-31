import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Automation, AutomationRun, AutomationSummary } from "@/lib/types/automation";

const WORKSPACE_ID = "workspace-1";
const LOADING_AUTOMATION_ID = "automation-1";

const mocks = vi.hoisted(() => ({
  listAutomationSummaries: vi.fn(),
  connectionStatus: "connected",
}));

vi.mock("@/lib/api/domains/automation-api", async (original) => ({
  ...(await original<typeof import("@/lib/api/domains/automation-api")>()),
  listAutomationSummaries: mocks.listAutomationSummaries,
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: { connection: { status: string } }) => unknown) =>
    selector({ connection: { status: mocks.connectionStatus } }),
}));

import { useShortcutActivity } from "./use-shortcut-activity";
import { emitAutomationRunRecorded } from "@/lib/automation-run-recorded";
import { LIVE_REFRESH_INTERVAL_MS } from "@/components/runs/use-live-refresh";
import { AUTOMATION_RUN_RECORDED_DEBOUNCE_MS } from "@/components/runs/use-automation-run-recorded";

function automation(id: string, enabled = true): Automation {
  return {
    id,
    workspace_id: WORKSPACE_ID,
    name: id,
    enabled,
    max_concurrent_runs: 1,
    triggers: [],
    created_at: "2026-01-01T00:00:00Z",
    description: "",
    workflow_id: "workflow-1",
    workflow_step_id: "step-1",
    agent_profile_id: "agent-1",
    executor_profile_id: "executor-1",
    repository_ids: [],
    prompt: "",
    task_title_template: "",
    last_triggered_at: null,
    updated_at: "2026-01-01T00:00:00Z",
  };
}

function summary(id: string, openRuns: number): AutomationSummary {
  return { automation_id: id, open_runs: openRuns, last_run: undefined };
}

function mkRun(overrides: Partial<AutomationRun> = {}): AutomationRun {
  return {
    id: "failed-run",
    automation_id: "a",
    trigger_id: "",
    trigger_type: "manual",
    task_id: "",
    status: "failed",
    dedup_key: "",
    trigger_data: {},
    error_message: "",
    created_at: "2026-11-05T10:00:00Z",
    ...overrides,
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((yes, no) => {
    resolve = yes;
    reject = no;
  });
  return { promise, resolve, reject };
}

beforeEach(() => {
  mocks.listAutomationSummaries.mockReset().mockResolvedValue([]);
  mocks.connectionStatus = "connected";
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe("useShortcutActivity", () => {
  it("does not claim idle while the summary collection is loading", async () => {
    const pending = deferred<AutomationSummary[]>();
    mocks.listAutomationSummaries.mockReturnValueOnce(pending.promise);
    const { result } = renderHook(() =>
      useShortcutActivity({
        workspaceId: WORKSPACE_ID,
        automations: [automation(LOADING_AUTOMATION_ID)],
        automationIds: [LOADING_AUTOMATION_ID],
      }),
    );

    expect(result.current.getActivity(LOADING_AUTOMATION_ID).state).toBe("unknown");
    await act(async () => pending.resolve([summary(LOADING_AUTOMATION_ID, 0)]));
  });

  it("derives running, idle, and paused from the existing automation state semantics", async () => {
    mocks.listAutomationSummaries.mockResolvedValue([
      summary("running", 1),
      summary("idle", 0),
      summary("paused", 0),
    ]);
    const automations = [automation("running"), automation("idle"), automation("paused", false)];
    const { result } = renderHook(() =>
      useShortcutActivity({
        workspaceId: WORKSPACE_ID,
        automations,
        automationIds: automations.map(({ id }) => id),
      }),
    );

    await waitFor(() => expect(result.current.getActivity("running").state).toBe("running"));
    expect(result.current.getActivity("idle").state).toBe("idle");
    expect(result.current.getActivity("paused").state).toBe("paused");
  });

  it("keeps the last activity during a background refresh, then shows the new result", async () => {
    mocks.listAutomationSummaries.mockResolvedValueOnce([summary("running", 1)]);
    const { result } = renderHook(() =>
      useShortcutActivity({
        workspaceId: WORKSPACE_ID,
        automations: [automation("running")],
        automationIds: ["running"],
      }),
    );
    await waitFor(() => expect(result.current.getActivity("running").state).toBe("running"));

    const pending = deferred<AutomationSummary[]>();
    mocks.listAutomationSummaries.mockReturnValueOnce(pending.promise);
    act(() => {
      void result.current.refresh();
    });

    expect(result.current.getActivity("running")).toMatchObject({
      state: "running",
      loading: false,
    });
    expect(result.current.hasRunningActivity(["running"])).toBe(true);

    await act(async () => pending.resolve([summary("running", 0)]));
    await waitFor(() => expect(result.current.getActivity("running").state).toBe("idle"));
  });

  it("marks a failed refresh unknown and restores activity on the next success", async () => {
    mocks.listAutomationSummaries.mockResolvedValueOnce([summary("running", 1)]);
    const { result } = renderHook(() =>
      useShortcutActivity({
        workspaceId: WORKSPACE_ID,
        automations: [automation("running")],
        automationIds: ["running", "missing"],
      }),
    );
    await waitFor(() => expect(result.current.getActivity("running").state).toBe("running"));

    mocks.listAutomationSummaries.mockRejectedValueOnce(new Error("offline"));
    act(() => {
      void result.current.refresh();
    });
    await waitFor(() => expect(result.current.getActivity("running").error).toBe(true));
    expect(result.current.getActivity("running").state).toBe("unknown");
    expect(result.current.hasRunningActivity(["running", "missing"])).toBe(false);

    mocks.listAutomationSummaries.mockResolvedValueOnce([summary("running", 0)]);
    act(() => {
      void result.current.refresh();
    });
    await waitFor(() => expect(result.current.getActivity("running").state).toBe("idle"));
    expect(result.current.getActivity("running").error).toBe(false);
  });

  it("keeps workspace-scoped definitions and summaries from becoming idle when the pin is missing", async () => {
    mocks.listAutomationSummaries.mockResolvedValue([summary("workspace-1-automation", 0)]);
    const { result } = renderHook(() =>
      useShortcutActivity({
        workspaceId: "workspace-2",
        automations: [],
        automationIds: ["workspace-1-automation"],
      }),
    );

    await waitFor(() => expect(mocks.listAutomationSummaries).toHaveBeenCalledWith("workspace-2"));
    expect(result.current.getActivity("workspace-1-automation").state).toBe("unknown");
  });
});

it("skips an automatic summaries tick while a refresh with active work is pending", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  mocks.listAutomationSummaries.mockResolvedValueOnce([summary("a", 1)]);
  const { result } = renderHook(() =>
    useShortcutActivity({
      workspaceId: WORKSPACE_ID,
      automations: [automation("a")],
      automationIds: ["a"],
    }),
  );
  await waitFor(() => expect(result.current.getActivity("a").state).toBe("running"));
  expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(1);

  let resolve!: (value: AutomationSummary[]) => void;
  const pending = new Promise<AutomationSummary[]>((yes) => {
    resolve = yes;
  });
  mocks.listAutomationSummaries.mockReturnValueOnce(pending);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  await waitFor(() => expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(2));

  await act(async () => {
    window.dispatchEvent(new Event("focus"));
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS * 2);
  });
  expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(2);

  await act(async () => resolve([summary("a", 1)]));
  await waitFor(() => expect(result.current.getActivity("a").state).toBe("running"));
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  await waitFor(() => expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(3));
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-001.1 AC-PLATFORM-IDLE-LIVE-UPDATES-003.2
it("keeps idle summaries quiet and polls from a run event until runs and retries finish", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  mocks.listAutomationSummaries.mockResolvedValue([summary("a", 0)]);
  const { result } = renderHook(() =>
    useShortcutActivity({
      workspaceId: WORKSPACE_ID,
      automations: [automation("a")],
      automationIds: ["a"],
    }),
  );
  await waitFor(() => expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(1));

  await act(async () => {
    await vi.advanceTimersByTimeAsync(60_000);
  });
  expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(1);

  mocks.listAutomationSummaries.mockResolvedValueOnce([summary("a", 1)]);
  await act(async () => {
    emitAutomationRunRecorded({
      workspace_id: WORKSPACE_ID,
      automation_id: "a",
      run_id: "run-1",
      status: "triggered",
    });
    await vi.advanceTimersByTimeAsync(AUTOMATION_RUN_RECORDED_DEBOUNCE_MS);
  });
  await waitFor(() => expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(2));
  await waitFor(() => expect(result.current.getActivity("a").state).toBe("running"));

  mocks.listAutomationSummaries.mockResolvedValueOnce([
    { automation_id: "a", open_runs: 0, pending_retries: { count: 1, items: [], limit: 32 } },
  ]);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  await waitFor(() => expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(3));

  mocks.listAutomationSummaries.mockResolvedValueOnce([summary("a", 0)]);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  await waitFor(() => expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(4));
  await waitFor(() => expect(result.current.getActivity("a").state).toBe("idle"));

  await act(async () => {
    await vi.advanceTimersByTimeAsync(60_000);
  });
  expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(4);
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-002.2
it("retries a failed summaries read on the timer until it succeeds", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  mocks.listAutomationSummaries.mockRejectedValueOnce(new Error("offline"));
  const { result } = renderHook(() =>
    useShortcutActivity({
      workspaceId: WORKSPACE_ID,
      automations: [automation("a")],
      automationIds: ["a"],
    }),
  );
  await waitFor(() => expect(result.current.summariesError).toBe("offline"));

  mocks.listAutomationSummaries.mockResolvedValueOnce([summary("a", 0)]);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(LIVE_REFRESH_INTERVAL_MS);
  });
  await waitFor(() => expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(2));
  await waitFor(() => expect(result.current.summariesError).toBeNull());

  await act(async () => {
    await vi.advanceTimersByTimeAsync(60_000);
  });
  expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(2);
});

it("re-reads summaries when the connection returns after a drop", async () => {
  const { result, rerender } = renderHook(() =>
    useShortcutActivity({
      workspaceId: WORKSPACE_ID,
      automations: [automation("a")],
      automationIds: ["a"],
    }),
  );
  await waitFor(() => expect(result.current.getActivity("a").state).toBe("idle"));
  expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(1);

  mocks.connectionStatus = "disconnected";
  rerender();
  mocks.connectionStatus = "connected";
  rerender();

  await waitFor(() => expect(mocks.listAutomationSummaries).toHaveBeenCalledTimes(2));
});

// @covers AC-OFFICE-AUTOMATION-RUNS-001.20 AC-OFFICE-AUTOMATION-RUNS-001.22
it("failure survives the active phone projection without becoming running", async () => {
  const lastRun = mkRun();
  mocks.listAutomationSummaries.mockResolvedValue([
    { automation_id: "a", open_runs: 0, last_run: lastRun },
  ]);
  const { result } = renderHook(() =>
    useShortcutActivity({
      workspaceId: WORKSPACE_ID,
      automations: [automation("a")],
      automationIds: ["a"],
    }),
  );
  await waitFor(() =>
    expect(result.current.getActivity("a")).toMatchObject({ state: "idle", lastRun }),
  );
  expect(result.current.hasRunningActivity(["a"])).toBe(false);
});

it.each(["loading", "error", "definitions", "missing"])(
  "unavailable %s activity does not expose an outcome",
  async (unavailable) => {
    const pending = deferred<AutomationSummary[]>();
    if (unavailable === "loading")
      mocks.listAutomationSummaries.mockReturnValueOnce(pending.promise);
    else if (unavailable === "error")
      mocks.listAutomationSummaries.mockRejectedValueOnce(new Error("offline"));
    else {
      mocks.listAutomationSummaries.mockResolvedValue([
        { automation_id: "a", open_runs: 0, last_run: mkRun({ id: "stale" }) },
      ]);
    }
    const { result } = renderHook(() =>
      useShortcutActivity({
        workspaceId: WORKSPACE_ID,
        automations: unavailable === "missing" ? [] : [automation("a")],
        automationIds: ["a"],
        definitionsLoading: unavailable === "definitions",
      }),
    );
    // Let the summary read settle, so a late stale summary cannot pass as the unavailable state.
    await act(async () => {
      await new Promise((resolve) => setTimeout(resolve, 0));
    });
    if (unavailable === "error") {
      await waitFor(() => expect(result.current.getActivity("a").error).toBe(true));
    }
    expect(result.current.getActivity("a")).toMatchObject({ state: "unknown" });
    expect(result.current.getActivity("a")).not.toHaveProperty("lastRun");
    if (unavailable === "loading") await act(async () => pending.resolve([]));
  },
);
