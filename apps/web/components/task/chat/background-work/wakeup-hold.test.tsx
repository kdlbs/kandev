import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { WakeupHoldControl } from "./wakeup-hold";

const mocks = vi.hoisted(() => ({
  hold: null as unknown,
  isMobile: false,
  isFinePointer: true,
  executeAction: vi.fn(),
}));

vi.mock("@/components/state-provider", () => {
  const state = () => ({
    taskSessions: {
      items: { "session-1": { metadata: { wakeup_hold: mocks.hold } } },
    },
  });
  return {
    useAppStore: (selector: (value: unknown) => unknown) => selector(state()),
    useAppStoreApi: () => ({ getState: state }),
  };
});

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    isMobile: mocks.isMobile,
    isFinePointer: mocks.isFinePointer,
  }),
}));

vi.mock("@/lib/api/domains/background-work-api", () => ({
  executeBackgroundAction: mocks.executeAction,
}));

const HELD_ID = "wakeup-hold-held";
const SESSION_ID = "session-1";
const WAKEUPS_ACTION = "wakeups";
const ALLOW_WAKEUPS_LABEL = "Allow wakeups";

function openHeldControl() {
  fireEvent.click(screen.getByRole("button", { name: "Wakeups paused" }));
  return screen.getByRole("button", { name: ALLOW_WAKEUPS_LABEL });
}

function heldHold() {
  return { revision: "held-1", state: "held" };
}

function blockedHold(overrides: Record<string, unknown> = {}) {
  return {
    revision: "blocked-1",
    state: "blocked",
    blocked: {
      title: "scripts/pr-await 6171",
      exit_code: 0,
      first_tool_title: "Read PR checks",
      resumable: true,
    },
    ...overrides,
  };
}

beforeEach(() => {
  vi.clearAllMocks();
  mocks.hold = heldHold();
  mocks.isMobile = false;
  mocks.isFinePointer = true;
  mocks.executeAction.mockResolvedValue({
    success: true,
    work_id: SESSION_ID,
    run_id: "held-1",
    action: WAKEUPS_ACTION,
  });
});

afterEach(cleanup);

it.each(["failed", "pending"])(
  "discards a %s Allow action when the last job ends",
  async (state) => {
    const request = Promise.withResolvers<{ success: boolean }>();
    mocks.executeAction.mockReturnValueOnce(request.promise);
    const control = <WakeupHoldControl sessionId={SESSION_ID} hasRunningJobs />;
    const { rerender } = render(control);
    const allow = openHeldControl();
    fireEvent.click(allow);
    if (state === "failed") {
      request.resolve({ success: false });
      await screen.findByRole("alert");
    } else {
      expect(allow.hasAttribute("disabled")).toBe(true);
    }
    rerender(<WakeupHoldControl sessionId={SESSION_ID} hasRunningJobs={false} />);
    rerender(control);
    expect(openHeldControl().hasAttribute("disabled")).toBe(false);
    request.resolve({ success: false });
    await request.promise;
    expect(screen.queryByRole("alert")).toBeNull();
  },
);

it("does not focus the composer when a focused touch control disappears", () => {
  mocks.isFinePointer = false;
  const focus = vi.fn();
  const props = { sessionId: SESSION_ID, onRequestComposerFocus: focus };
  const { rerender } = render(<WakeupHoldControl {...props} hasRunningJobs />);
  screen.getByTestId(HELD_ID).focus();
  rerender(<WakeupHoldControl {...props} hasRunningJobs={false} />);
  expect(focus).not.toHaveBeenCalled();
});

describe("WakeupHoldControl", () => {
  it("hides the paused control without releasing the hold when the last job ends", () => {
    const { rerender } = render(<WakeupHoldControl sessionId={SESSION_ID} hasRunningJobs />);
    openHeldControl();
    rerender(<WakeupHoldControl sessionId={SESSION_ID} hasRunningJobs={false} />);
    expect(screen.queryByTestId(HELD_ID)).toBeNull();
    expect(screen.queryByTestId("wakeup-hold-popover")).toBeNull();
    expect(mocks.executeAction).not.toHaveBeenCalled();
    rerender(<WakeupHoldControl sessionId={SESSION_ID} hasRunningJobs />);
    expect(screen.getByTestId(HELD_ID)).toBeTruthy();
    expect(screen.queryByTestId("wakeup-hold-popover")).toBeNull();
  });

  it("allows wakeups for the current held revision and prevents a duplicate click", async () => {
    const pending = Promise.withResolvers<{
      success: boolean;
      work_id: string;
      run_id: string;
      action: typeof WAKEUPS_ACTION;
    }>();
    mocks.executeAction.mockReturnValue(pending.promise);
    render(<WakeupHoldControl hasRunningJobs sessionId={SESSION_ID} />);

    expect(screen.queryByText(/Background jobs keep running/)).toBeNull();
    const allow = openHeldControl();
    expect(screen.getByText(/Background jobs keep running/)).toBeTruthy();
    fireEvent.click(allow);
    fireEvent.click(allow);
    expect(allow.hasAttribute("disabled")).toBe(true);
    expect(mocks.executeAction).toHaveBeenCalledTimes(1);
    expect(mocks.executeAction).toHaveBeenCalledWith(SESSION_ID, {
      work_id: SESSION_ID,
      run_id: "held-1",
      action: WAKEUPS_ACTION,
      data: "allow",
    });

    pending.resolve({
      success: true,
      work_id: SESSION_ID,
      run_id: "held-1",
      action: WAKEUPS_ACTION,
    });
    await waitFor(() => expect(allow.hasAttribute("disabled")).toBe(false));
    expect(screen.getByTestId(HELD_ID)).toBeTruthy();
  });

  it("shows failed action feedback without changing the last confirmed held state", async () => {
    mocks.executeAction
      .mockResolvedValueOnce({ success: false, work_id: SESSION_ID, action: WAKEUPS_ACTION })
      .mockResolvedValueOnce({
        success: true,
        work_id: SESSION_ID,
        run_id: "held-1",
        action: WAKEUPS_ACTION,
      });
    render(<WakeupHoldControl hasRunningJobs sessionId={SESSION_ID} />);

    fireEvent.click(openHeldControl());
    expect(await screen.findByText("Change unconfirmed. Try again.")).toBeTruthy();
    expect(screen.getByTestId(HELD_ID)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: ALLOW_WAKEUPS_LABEL }));
    await waitFor(() => expect(screen.queryByText("Change unconfirmed. Try again.")).toBeNull());
    expect(mocks.executeAction).toHaveBeenCalledTimes(2);
  });

  it("announces blocked wakeups, details the job, and resumes with one visible message", async () => {
    mocks.hold = blockedHold();
    render(<WakeupHoldControl hasRunningJobs={false} sessionId={SESSION_ID} />);

    const notice = screen.getByTestId("wakeup-hold-blocked");
    expect(notice.getAttribute("role")).toBe("alert");
    expect(notice.textContent).toContain("Background work tried to restart the agent.");
    expect(notice.textContent).toContain("Kandev stopped it.");
    expect(notice.textContent).toContain("scripts/pr-await 6171");
    expect(notice.textContent).toContain("exit 0");
    expect(notice.textContent).toContain("Read PR checks");

    fireEvent.click(screen.getByRole("button", { name: "Resume agent" }));
    await waitFor(() =>
      expect(mocks.executeAction).toHaveBeenCalledWith(SESSION_ID, {
        work_id: SESSION_ID,
        run_id: "blocked-1",
        action: WAKEUPS_ACTION,
        data: "resume",
      }),
    );
  });
});

describe("WakeupHoldControl persisted and phone states", () => {
  it("labels scheduled wakeups separately from finished jobs", () => {
    mocks.hold = blockedHold({
      blocked: {
        cause: "scheduled_prompt",
        title: "Scheduled wakeup",
      },
    });
    render(<WakeupHoldControl hasRunningJobs sessionId={SESSION_ID} />);

    expect(screen.getByText("A scheduled wakeup was withheld.")).toBeTruthy();
    expect(screen.queryByText("Scheduled wakeup", { exact: true })).toBeNull();
  });

  it("keeps resume status checking available for a persisted claim", async () => {
    mocks.hold = blockedHold({
      resume_requested: true,
      blocked: { resumable: false },
    });
    render(<WakeupHoldControl hasRunningJobs sessionId={SESSION_ID} />);

    expect(screen.getByText("Kandev could not identify the job.")).toBeTruthy();
    expect(screen.getByText("Your next message starts a new agent conversation.")).toBeTruthy();
    expect(screen.getByText(/Resume was requested/)).toBeTruthy();
    const checkStatus = screen.getByRole("button", { name: "Check resume status" });
    fireEvent.click(checkStatus);
    await waitFor(() =>
      expect(mocks.executeAction).toHaveBeenCalledWith(SESSION_ID, {
        work_id: SESSION_ID,
        run_id: "blocked-1",
        action: WAKEUPS_ACTION,
        data: "resume",
      }),
    );
  });

  it("opens a drawer with a touch-sized action on phones", () => {
    mocks.isMobile = true;
    mocks.isFinePointer = false;
    render(<WakeupHoldControl hasRunningJobs sessionId={SESSION_ID} />);

    const allow = openHeldControl();
    expect(screen.getByTestId("wakeup-hold-drawer").contains(allow)).toBe(true);
    expect(allow.className).toContain("min-h-11");
  });

  it.each([
    ["open", true, 1],
    ["closed", false, 0],
  ])("handles composer focus when the hold ends with the popover %s", (_name, open, calls) => {
    const onRequestComposerFocus = vi.fn();
    const control = (
      <WakeupHoldControl
        hasRunningJobs
        sessionId={SESSION_ID}
        onRequestComposerFocus={onRequestComposerFocus}
      />
    );
    const { rerender } = render(<div>{control}</div>);
    if (open) openHeldControl();
    mocks.hold = null;
    rerender(
      <div>
        <WakeupHoldControl
          hasRunningJobs
          sessionId={SESSION_ID}
          onRequestComposerFocus={onRequestComposerFocus}
        />
      </div>,
    );
    expect(onRequestComposerFocus).toHaveBeenCalledTimes(calls);
  });

  it("leaves focus alone when the open popover unmounts while the hold remains", () => {
    const onRequestComposerFocus = vi.fn();
    const { unmount } = render(
      <WakeupHoldControl
        hasRunningJobs
        sessionId={SESSION_ID}
        onRequestComposerFocus={onRequestComposerFocus}
      />,
    );
    openHeldControl();
    unmount();
    expect(onRequestComposerFocus).not.toHaveBeenCalled();
  });

  it("does not render malformed or arming hold metadata", () => {
    const { rerender } = render(<WakeupHoldControl hasRunningJobs sessionId={SESSION_ID} />);
    mocks.hold = { revision: "arming-1", state: "arming" };
    rerender(<WakeupHoldControl hasRunningJobs sessionId={SESSION_ID} />);
    expect(screen.queryByTestId(HELD_ID)).toBeNull();
    expect(screen.queryByTestId("wakeup-hold-blocked")).toBeNull();
    mocks.hold = { revision: "", state: "held" };
    rerender(<WakeupHoldControl hasRunningJobs sessionId={SESSION_ID} />);
    expect(screen.queryByRole("button")).toBeNull();
  });
});
