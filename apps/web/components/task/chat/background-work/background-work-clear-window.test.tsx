import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StoreApi } from "zustand";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { AppState } from "@/lib/state/store";
import type { WorkloadRunObservation } from "@/lib/types/background-work";
import { BackgroundWorkPanel } from "./background-work-panel";
import { BackgroundWorkMobileSurface } from "./background-work-mobile-surface";
import { BackgroundWorkChip } from "./background-work-chip";

const SESSION = "session-clear";
const WORK = "work-clear";
const CAP = 200 * 1024;
const BUTTON = "button";
const CLEAR = "Clear view";
const SEARCH = "Search output...";
const FRESH = "fresh-after-clear";
const workload: WorkloadRunObservation = {
  work_id: WORK,
  run_id: "run-1",
  title: "Build watcher",
  kind: "shell",
  state: "running",
  revision: 1,
  capabilities: {
    discovery: "snapshot",
    output: "stream",
    transcript: false,
    parentage: false,
    reasoning_summary: false,
    attributable_usage: false,
  },
};

vi.mock("@/lib/api/domains/background-work-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/background-work-api")>()),
  listBackgroundWorkloads: vi.fn(async () => ({ workloads: [workload] })),
}));

let store: StoreApi<AppState>;
function CaptureStore() {
  store = useAppStoreApi();
  return null;
}

async function mountDetail() {
  const result = render(
    <StateProvider>
      <CaptureStore />
      <BackgroundWorkPanel panelId="detail" params={{ sessionId: SESSION, workId: WORK }} />
    </StateProvider>,
  );
  await screen.findByTestId(`background-work-detail-${WORK}`);
  return result;
}

function append(chunk: string) {
  act(() =>
    store.getState().appendBackgroundWorkloadOutput(SESSION, { work_id: WORK, chunk, offset: 0 }),
  );
}

function displayedOutput() {
  return screen.getByTestId(`background-work-detail-${WORK}`).querySelector("pre")?.textContent;
}

type ObservedResize = {
  callback: ResizeObserverCallback;
  targets: Set<Element>;
  disconnected: boolean;
};
let resizeObservers: ObservedResize[] = [];
class ControlledResizeObserver {
  private readonly record: ObservedResize;
  constructor(callback: ResizeObserverCallback) {
    this.record = { callback, targets: new Set(), disconnected: false };
    resizeObservers.push(this.record);
  }
  observe(target: Element) {
    this.record.targets.add(target);
  }
  unobserve(target: Element) {
    this.record.targets.delete(target);
  }
  disconnect() {
    this.record.disconnected = true;
  }
}
const originalClientHeight = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "clientHeight");

function setScrollerHeight(scroller: Element, height: number) {
  Object.defineProperty(scroller, "clientHeight", { configurable: true, value: height });
}

function fireResize(target: Element) {
  act(() => {
    for (const record of resizeObservers) {
      if (record.disconnected || !record.targets.has(target)) continue;
      record.callback([], {} as ResizeObserver);
    }
  });
}

beforeEach(() => {
  HTMLElement.prototype.scrollIntoView = vi.fn();
  resizeObservers = [];
  vi.stubGlobal("ResizeObserver", ControlledResizeObserver);
  Object.defineProperty(HTMLElement.prototype, "clientHeight", {
    configurable: true,
    get() {
      return 200;
    },
  });
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  if (originalClientHeight) {
    Object.defineProperty(HTMLElement.prototype, "clientHeight", originalClientHeight);
  } else {
    delete (HTMLElement.prototype as { clientHeight?: number }).clientHeight;
  }
});

describe("background workload clear with a rolling window", () => {
  it("shows new retained output after Clear view when the window is full", async () => {
    await mountDetail();
    append("old".repeat(Math.ceil(CAP / 3)).slice(0, CAP));
    fireEvent.click(screen.getByRole(BUTTON, { name: CLEAR }));
    append(`\n${FRESH}\n`);
    const retained = store.getState().backgroundWork.workloadsBySessionId[SESSION]![0]!;
    expect(retained.output).toContain(FRESH);
    expect(retained.output).toHaveLength(CAP);
    expect(retained.output_truncated).toBe(true);
    expect(displayedOutput()).toContain(FRESH);
  });

  it("shows the same new output without clearing", async () => {
    await mountDetail();
    append("old".repeat(Math.ceil(CAP / 3)).slice(0, CAP));
    append(`\n${FRESH}\n`);
    await waitFor(() => expect(displayedOutput()).toContain(FRESH));
  });

  it("handles repeated clears, search, rollover past the anchor, and auto-scroll", async () => {
    await mountDetail();
    const scroll = HTMLElement.prototype.scrollIntoView as ReturnType<typeof vi.fn>;
    append("old\n");
    fireEvent.click(screen.getByRole(BUTTON, { name: CLEAR }));
    append("keep first\ndrop this\n");
    expect(displayedOutput()).toBe("keep first\ndrop this\n");
    fireEvent.change(screen.getByPlaceholderText(SEARCH), {
      target: { value: "keep" },
    });
    expect(displayedOutput()).toBe("keep first");
    fireEvent.change(screen.getByPlaceholderText(SEARCH), { target: { value: "" } });
    fireEvent.click(screen.getByRole(BUTTON, { name: CLEAR }));
    fireEvent.click(screen.getByRole(BUTTON, { name: "Auto-scroll: on" }));
    const calls = scroll.mock.calls.length;
    append("é😀" + "z".repeat(CAP) + "\nnew-tail\n");
    expect(displayedOutput()).toContain("new-tail");
    expect(displayedOutput()).not.toContain("keep first");
    expect(scroll.mock.calls).toHaveLength(calls);
    expect(screen.getByText(/Earlier output truncated/i)).toBeTruthy();
    fireEvent.click(screen.getByRole(BUTTON, { name: "Auto-scroll: off" }));
    expect(scroll.mock.calls.length).toBeGreaterThan(calls);
  });

  it("keeps a clear through identical refresh and status, and isolates a replacement run", async () => {
    await mountDetail();
    append("before-clear");
    fireEvent.click(screen.getByRole(BUTTON, { name: CLEAR }));
    const current = store.getState().backgroundWork.workloadsBySessionId[SESSION]![0]!;
    act(() => {
      store.getState().setBackgroundWorkloads(SESSION, [{ ...current }]);
      store
        .getState()
        .updateBackgroundWorkload(SESSION, { ...workload, revision: 2, state: "waiting" });
    });
    expect(displayedOutput()).toBe("Live output unavailable");
    append(" fresh");
    expect(displayedOutput()).toBe(" fresh");
    act(() =>
      store.getState().updateBackgroundWorkload(SESSION, {
        ...workload,
        revision: 3,
        output: "replacement-output",
      }),
    );
    expect(displayedOutput()).toBe("replacement-output");
    act(() =>
      store.getState().updateBackgroundWorkload(SESSION, {
        ...workload,
        revision: 4,
        run_id: "run-2",
        output: "next-run-output",
      }),
    );
    expect(displayedOutput()).toBe("next-run-output");
  });
});

describe("background output following", () => {
  it("jumps to new output instead of animating", async () => {
    await mountDetail();
    const scroll = HTMLElement.prototype.scrollIntoView as ReturnType<typeof vi.fn>;
    expect(scroll).not.toHaveBeenCalled();

    append("first line\n");
    expect(scroll).toHaveBeenCalledTimes(1);
    expect(scroll).toHaveBeenLastCalledWith({ behavior: "instant" });
  });

  it("catches up when the hidden panel is shown again, unless auto-scroll is off", async () => {
    await mountDetail();
    const scroller = screen.getByTestId("background-work-detail-scroll");
    const scroll = HTMLElement.prototype.scrollIntoView as ReturnType<typeof vi.fn>;
    scroll.mockClear();

    setScrollerHeight(scroller, 0);
    append("arrived while hidden\n");
    expect(scroll).not.toHaveBeenCalled();

    setScrollerHeight(scroller, 200);
    fireResize(scroller);
    expect(scroll).toHaveBeenCalledTimes(1);
    expect(scroll).toHaveBeenLastCalledWith({ behavior: "instant" });

    setScrollerHeight(scroller, 0);
    setScrollerHeight(scroller, 200);
    fireResize(scroller);
    expect(scroll).toHaveBeenCalledTimes(1);

    setScrollerHeight(scroller, 0);
    append("missed before pause\n");
    fireEvent.click(screen.getByRole(BUTTON, { name: "Auto-scroll: on" }));
    setScrollerHeight(scroller, 200);
    fireResize(scroller);
    expect(scroll).toHaveBeenCalledTimes(1);

    setScrollerHeight(scroller, 0);
    append("arrived while paused\n");
    setScrollerHeight(scroller, 200);
    fireResize(scroller);
    expect(scroll).toHaveBeenCalledTimes(1);
  });
});

const HOLD_LIMIT = 1024 * 1024;
const FIRST = "first line\n";
const PAUSED_NOTICE = /New output is paused/;
const TRUNCATED_NOTICE = /Earlier output truncated/i;
const pause = () => fireEvent.click(screen.getByRole(BUTTON, { name: "Auto-scroll: on" }));
const resume = () => fireEvent.click(screen.getByRole(BUTTON, { name: "Auto-scroll: off" }));

function replaceOutput(output: string, revision: number, runId = "run-1") {
  act(() =>
    store
      .getState()
      .updateBackgroundWorkload(SESSION, { ...workload, revision, run_id: runId, output }),
  );
}

// @covers AC-AGENTS-BACKGROUND-WORK-004.6
describe("background workload output with auto-scroll off", () => {
  it("keeps the text in place while auto-scroll is off and the window is full", async () => {
    await mountDetail();
    const start = FIRST + "z".repeat(CAP - FIRST.length);
    append(start);
    pause();
    append("second\n");
    append("third\n");
    // Compared as a boolean: a failure would otherwise print 200 KiB.
    expect(displayedOutput() === `${start}second\nthird\n`).toBe(true);
    expect(screen.queryByText(TRUNCATED_NOTICE)).toBeNull();
    expect(screen.queryByText(PAUSED_NOTICE)).toBeNull();
    fireEvent.change(screen.getByPlaceholderText(SEARCH), {
      target: { value: "first" },
    });
    expect(displayedOutput()).toBe("first line");
    fireEvent.change(screen.getByPlaceholderText(SEARCH), { target: { value: "" } });
    resume();
    expect(displayedOutput()).toHaveLength(CAP);
    expect(displayedOutput()?.endsWith("second\nthird\n")).toBe(true);
    expect(screen.getByText(TRUNCATED_NOTICE)).toBeTruthy();
  });

  it("reports output beyond the paused limit and starts again after Clear view", async () => {
    await mountDetail();
    append(FIRST);
    pause();
    for (let size = 0; size <= HOLD_LIMIT; size += CAP / 2) append("z".repeat(CAP / 2));
    expect(displayedOutput()).toHaveLength(HOLD_LIMIT);
    expect(displayedOutput()?.startsWith(FIRST)).toBe(true);
    expect(screen.getByText(PAUSED_NOTICE)).toBeTruthy();
    fireEvent.click(screen.getByRole(BUTTON, { name: CLEAR }));
    expect(displayedOutput()).toBe("Live output unavailable");
    append(FRESH);
    expect(displayedOutput()).toBe(FRESH);
    expect(screen.queryByText(PAUSED_NOTICE)).toBeNull();
    resume();
    expect(displayedOutput()).toBe(FRESH);
  });

  it("keeps paused text when one append replaces the whole window", async () => {
    await mountDetail();
    append(FIRST);
    pause();
    append(`${"z".repeat(CAP)}\nnewest\n`);
    expect(displayedOutput()).toBe(FIRST);
    expect(screen.getByText(PAUSED_NOTICE)).toBeTruthy();
    resume();
    expect(displayedOutput()?.endsWith("\nnewest\n")).toBe(true);
    expect(screen.queryByText(PAUSED_NOTICE)).toBeNull();
  });

  it("continues a reloaded output only when it extends the paused text", async () => {
    await mountDetail();
    pause();
    replaceOutput("one\n", 2);
    replaceOutput("one\ntwo\n", 3);
    expect(displayedOutput()).toBe("one\ntwo\n");
    replaceOutput("two\nthree\n", 4);
    append("four\n");
    expect(displayedOutput()).toBe("one\ntwo\n");
    expect(screen.getByText(PAUSED_NOTICE)).toBeTruthy();
    resume();
    expect(displayedOutput()).toBe("two\nthree\nfour\n");
    expect(screen.queryByText(PAUSED_NOTICE)).toBeNull();
    pause();
    replaceOutput("next run\n", 5, "run-2");
    expect(displayedOutput()).toBe("next run\n");
  });
});

describe("background workload view isolation and phone output", () => {
  it("keeps Clear view local to one detail view", async () => {
    render(
      <StateProvider>
        <CaptureStore />
        <BackgroundWorkPanel panelId="first" params={{ sessionId: SESSION, workId: WORK }} />
        <BackgroundWorkPanel panelId="second" params={{ sessionId: SESSION, workId: WORK }} />
      </StateProvider>,
    );
    await waitFor(() =>
      expect(screen.getAllByTestId(`background-work-detail-${WORK}`)).toHaveLength(2),
    );
    append("shared old\n");
    fireEvent.click(screen.getAllByRole(BUTTON, { name: CLEAR })[0]!);
    append("shared new\n");
    const output = screen
      .getAllByTestId(`background-work-detail-${WORK}`)
      .map((detail) => detail.querySelector("pre")?.textContent);
    expect(output).toEqual(["shared new\n", "shared old\nshared new\n"]);
  });

  it("does not carry a clear across selected workloads or sessions", async () => {
    const result = await mountDetail();
    append("first workload");
    fireEvent.click(screen.getByRole(BUTTON, { name: CLEAR }));
    act(() =>
      store
        .getState()
        .setBackgroundWorkloads(SESSION, [
          store.getState().backgroundWork.workloadsBySessionId[SESSION]![0]!,
          { ...workload, work_id: "second", output: "second workload" },
        ]),
    );
    result.rerender(
      <StateProvider>
        <CaptureStore />
        <BackgroundWorkPanel panelId="detail" params={{ sessionId: SESSION, workId: "second" }} />
      </StateProvider>,
    );
    expect(screen.getByText("second workload")).toBeTruthy();
    fireEvent.click(screen.getByRole(BUTTON, { name: CLEAR }));
    act(() =>
      store
        .getState()
        .setBackgroundWorkloads("another-session", [
          { ...workload, work_id: "second", output: "other session" },
        ]),
    );
    result.rerender(
      <StateProvider>
        <CaptureStore />
        <BackgroundWorkPanel
          panelId="detail"
          params={{ sessionId: "another-session", workId: "second" }}
        />
      </StateProvider>,
    );
    expect(screen.getByText("other session")).toBeTruthy();
  });

  it("renders the existing phone drawer output after opening a workload", async () => {
    const previousWidth = window.innerWidth;
    Object.defineProperty(window, "innerWidth", { configurable: true, value: 390 });
    try {
      render(
        <StateProvider>
          <CaptureStore />
          <BackgroundWorkChip sessionId={SESSION} />
        </StateProvider>,
      );
      await screen.findByTestId("background-work-chip");
      append("phone output marker");
      fireEvent.click(screen.getByTestId("background-work-chip"));
      await screen.findByTestId("background-work-summary-list");
      fireEvent.click(screen.getByTestId(`background-work-open-button-${WORK}`));
      expect(await screen.findByText("phone output marker")).toBeTruthy();
      expect(screen.getByTestId("background-work-drawer-back")).toBeTruthy();
      expect(screen.queryByRole(BUTTON, { name: CLEAR })).toBeNull();
    } finally {
      cleanup();
      Object.defineProperty(window, "innerWidth", { configurable: true, value: previousWidth });
    }
  });
});

it("keeps the phone overview open when a missing job returns", () => {
  const surface = (workloads: WorkloadRunObservation[]) => (
    <BackgroundWorkMobileSurface
      sessionId={SESSION}
      workloads={workloads}
      isLoading={false}
      initialWorkId={WORK}
      onClose={vi.fn()}
    />
  );
  const { rerender } = render(surface([workload]));
  const detail = "background-work-drawer-detail";
  expect(screen.getByTestId(detail)).toBeTruthy();
  rerender(surface([]));
  expect(screen.queryByTestId(detail)).toBeNull();
  rerender(surface([workload]));
  expect(screen.queryByTestId(detail)).toBeNull();
  fireEvent.click(screen.getByTestId(`open-workload-${WORK}`));
  expect(screen.getByTestId(detail)).toBeTruthy();
});
