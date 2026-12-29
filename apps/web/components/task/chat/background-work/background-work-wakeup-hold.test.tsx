import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type { TaskSession } from "@/lib/types/http";
import type { RunState, WorkloadRunObservation } from "@/lib/types/background-work";
import { WakeupHoldControl } from "./wakeup-hold";
import { BackgroundWorkChip } from "./background-work-chip";

const HELD = "wakeup-hold-held";
const SESSION = "session-a";
const OTHER = "session-b";
const REVISION = "stop-1";

vi.mock("@/lib/api/domains/background-work-api", () => ({
  listBackgroundWorkloads: vi.fn(async () => ({
    workloads: [],
    turn_process_groups: { status: "known", hold_revision: REVISION },
  })),
  executeBackgroundAction: vi.fn(),
}));

function job(workId: string, state: RunState = "running"): WorkloadRunObservation {
  return {
    work_id: workId,
    title: workId,
    kind: "shell",
    state,
    revision: 1,
    capabilities: {
      discovery: "snapshot",
      output: "none",
      transcript: false,
      parentage: false,
      reasoning_summary: false,
      attributable_usage: false,
    },
  };
}

async function setup() {
  let store: StoreApi<AppState>;
  function CaptureStore() {
    store = useAppStoreApi();
    return null;
  }
  const focus = vi.fn();
  const view = (sessionId: string, detailActive = true) => (
    <StateProvider>
      <CaptureStore />
      <input />
      {detailActive && (
        <WakeupHoldControl sessionId={sessionId} hasRunningJobs={false} surface="blocked" />
      )}
      <BackgroundWorkChip
        sessionId={sessionId}
        detailActive={detailActive}
        processDetected
        onRequestComposerFocus={focus}
      />
    </StateProvider>
  );
  const { rerender } = render(view(SESSION));
  await waitFor(() =>
    expect(store.getState().backgroundWork.loadingBySessionId[SESSION]).toBe(false),
  );
  const state = store!.getState();
  const setHold = (holdState: "held" | "blocked") =>
    act(() => {
      state.setTaskSession({
        id: SESSION,
        task_id: "task",
        state: "WAITING_FOR_INPUT",
        metadata: { wakeup_hold: { revision: REVISION, state: holdState } },
      } as TaskSession);
    });
  setHold("held");
  const jobs = (...items: WorkloadRunObservation[]) =>
    act(() => state.setBackgroundWorkloads(SESSION, items));
  return {
    state,
    setHold,
    jobs,
    focus,
    switchView: (id: string, active = true) => rerender(view(id, active)),
  };
}

afterEach(cleanup);

it("tracks running jobs in the held session including verified process groups", async () => {
  const { state, jobs } = await setup();
  act(() => state.setBackgroundWorkloads(OTHER, [job("other")]));
  jobs(job("wait", "waiting"), job("unknown", "unknown"), job("done", "ended"));
  expect(screen.getByTestId("background-process-chip")).toBeTruthy();
  expect(screen.queryByTestId(HELD)).toBeNull();
  jobs(job("one"), job("two"));
  expect(screen.getByTestId(HELD)).toBeTruthy();
  jobs(job("two"));
  expect(screen.getByTestId(HELD)).toBeTruthy();
  jobs();
  expect(screen.queryByTestId(HELD)).toBeNull();
  act(() =>
    state.setTurnProcessGroups(SESSION, {
      status: "known",
      hold_revision: REVISION,
      groups: [
        {
          handle: "group",
          command: "sleep 30",
          started_at: "2026-12-29T00:00:00Z",
          stop_available: true,
        },
      ],
    }),
  );
  expect(screen.getByTestId(HELD)).toBeTruthy();
});

it("keeps blocked recovery accessible when no jobs run", async () => {
  const { setHold } = await setup();
  setHold("blocked");
  expect(screen.getByTestId("wakeup-hold-blocked")).toBeTruthy();
  expect(screen.queryByTestId(HELD)).toBeNull();
});

it.each(["trigger", "popover", "elsewhere", "switch", "inactive"])(
  "hands off focus only on active desktop job disappearance (%s)",
  async (target) => {
    const { jobs, focus, switchView } = await setup();
    jobs(job("one"));
    const trigger = screen.getByTestId(HELD);
    trigger.focus();
    if (target === "popover") {
      fireEvent.click(trigger);
      screen.getByTestId("allow-wakeups-button").focus();
    }
    if (target === "elsewhere") screen.getByRole("textbox").focus();
    if (target === "switch") switchView(OTHER);
    else if (target === "inactive") switchView(SESSION, false);
    else jobs();
    expect(screen.queryByTestId(HELD)).toBeNull();
    if (target === "elsewhere") expect(document.activeElement).toBe(screen.getByRole("textbox"));
    expect(focus).toHaveBeenCalledTimes(target === "trigger" || target === "popover" ? 1 : 0);
  },
);
