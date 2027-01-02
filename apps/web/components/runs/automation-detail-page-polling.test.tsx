import { act, cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Automation, AutomationRun } from "@/lib/types/automation";
import { emitAutomationChanged } from "@/lib/automation-changed";
import { WebSocketRequestError } from "@/lib/ws/request-error";
import { AUTOMATION_CHANGED_DEBOUNCE_MS } from "./use-automation-changed";

const AUTOMATION_ID = "automation-1";
const WORKSPACE_ID = "workspace-1";
const AUTOMATION_NAME = "Nightly drift";
const RUN_TRANSCRIPT = "run-transcript";

const mocks = vi.hoisted(() => ({
  connection: { status: "connected" },
  getAutomation: vi.fn(),
  getAutomationSummary: vi.fn(),
  listAutomationRuns: vi.fn(),
}));

vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: true }),
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) =>
    selector({
      workspaces: { activeId: WORKSPACE_ID },
      connection: { status: mocks.connection.status },
    }),
  useOptionalAppStore: <T,>(_selector: (state: unknown) => T, fallback: T) => fallback,
}));
vi.mock("@/lib/api/domains/automation-api", () => ({
  getAutomation: mocks.getAutomation,
  getAutomationSummary: mocks.getAutomationSummary,
  listAutomationRuns: mocks.listAutomationRuns,
  triggerAutomation: vi.fn(),
  updateTrigger: vi.fn(),
  stopAutomationRun: vi.fn(),
}));
vi.mock("@/lib/routing/client-router", () => ({
  useRouter: () => ({ push: vi.fn() }),
  usePathname: () => `/automations/${AUTOMATION_ID}`,
}));
vi.mock("sonner", () => ({ toast: { info: vi.fn(), success: vi.fn(), error: vi.fn() } }));
vi.mock("./run-transcript", () => ({
  RunTranscript: () => <div data-testid="run-transcript" />,
}));

import { AutomationDetailPage } from "./automation-detail-page";

const AUTOMATION = {
  id: AUTOMATION_ID,
  workspace_id: WORKSPACE_ID,
  name: AUTOMATION_NAME,
  enabled: true,
  max_concurrent_runs: 1,
  triggers: [],
} as unknown as Automation;

const RUN = {
  id: "run-1",
  automation_id: AUTOMATION_ID,
  trigger_type: "manual",
  session_id: "session-1",
  status: "succeeded",
  trigger_data: {},
  created_at: "2026-11-24T22:00:00Z",
} as unknown as AutomationRun;

beforeEach(() => {
  mocks.getAutomation.mockReset().mockResolvedValue(AUTOMATION);
  mocks.getAutomationSummary.mockReset().mockResolvedValue({
    automation_id: AUTOMATION_ID,
    open_runs: 0,
  });
  mocks.listAutomationRuns.mockReset().mockResolvedValue([RUN]);
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.clearAllMocks();
});

describe("AutomationDetailPage polling", () => {
  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.4
  it("stops polling when the automation is not found", async () => {
    vi.useFakeTimers();
    mocks.getAutomation.mockRejectedValue(
      new WebSocketRequestError("automation not found", "NOT_FOUND"),
    );
    render(<AutomationDetailPage automationId={AUTOMATION_ID} tab="activity" />);
    await vi.waitFor(() => screen.getByTestId("automation-missing"));
    expect(screen.queryByTestId("automation-error")).toBeNull();
    const calls = mocks.getAutomation.mock.calls.length;

    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });

    expect(mocks.getAutomation).toHaveBeenCalledTimes(calls);
  });

  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.4
  it("drops retained data and stops polling when a change returns not found", async () => {
    vi.useFakeTimers();
    render(<AutomationDetailPage automationId={AUTOMATION_ID} tab="activity" />);
    await vi.waitFor(() => screen.getByTestId(RUN_TRANSCRIPT));
    expect(screen.getAllByText(AUTOMATION_NAME).length).toBeGreaterThan(0);

    mocks.getAutomation.mockRejectedValue(
      new WebSocketRequestError("automation not found", "NOT_FOUND"),
    );
    await act(async () => {
      emitAutomationChanged({ workspace_id: WORKSPACE_ID, automation_id: AUTOMATION_ID });
      await vi.advanceTimersByTimeAsync(AUTOMATION_CHANGED_DEBOUNCE_MS);
    });
    await vi.waitFor(() => screen.getByTestId("automation-missing"));
    expect(screen.queryByTestId("automation-error")).toBeNull();
    expect(screen.queryByText(AUTOMATION_NAME)).toBeNull();
    const calls = mocks.getAutomation.mock.calls.length;

    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });

    expect(mocks.getAutomation).toHaveBeenCalledTimes(calls);
  });

  it("keeps retrying after a non-not-found failure until the read succeeds", async () => {
    vi.useFakeTimers();
    mocks.getAutomation.mockRejectedValueOnce(new Error("offline")).mockResolvedValue(AUTOMATION);
    render(<AutomationDetailPage automationId={AUTOMATION_ID} tab="activity" />);
    await vi.waitFor(() =>
      expect(screen.getByTestId("automation-error").textContent).toContain("offline"),
    );
    expect(mocks.getAutomation).toHaveBeenCalledTimes(1);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    await vi.waitFor(() => screen.getByTestId(RUN_TRANSCRIPT));
    expect(mocks.getAutomation).toHaveBeenCalledTimes(2);

    await act(async () => {
      await vi.advanceTimersByTimeAsync(60_000);
    });
    expect(mocks.getAutomation).toHaveBeenCalledTimes(2);
  });

  // @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.2
  it("skips timer ticks while an event-triggered refresh is still pending", async () => {
    vi.useFakeTimers();
    mocks.getAutomationSummary.mockResolvedValue({
      automation_id: AUTOMATION_ID,
      open_runs: 1,
    });
    render(<AutomationDetailPage automationId={AUTOMATION_ID} tab="activity" />);
    await vi.waitFor(() => screen.getByTestId(RUN_TRANSCRIPT));
    const before = mocks.getAutomation.mock.calls.length;

    let resolvePending!: (value: Automation) => void;
    mocks.getAutomation.mockImplementationOnce(
      () =>
        new Promise<Automation>((resolve) => {
          resolvePending = resolve;
        }),
    );
    await act(async () => {
      emitAutomationChanged({ workspace_id: WORKSPACE_ID, automation_id: AUTOMATION_ID });
      await vi.advanceTimersByTimeAsync(AUTOMATION_CHANGED_DEBOUNCE_MS);
    });
    await vi.waitFor(() => expect(mocks.getAutomation).toHaveBeenCalledTimes(before + 1));

    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    expect(mocks.getAutomation).toHaveBeenCalledTimes(before + 1);

    await act(async () => resolvePending(AUTOMATION));
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10_000);
    });
    await vi.waitFor(() =>
      expect(mocks.getAutomation.mock.calls.length).toBeGreaterThan(before + 1),
    );
  });
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-001.3
it("reads once after a reconnect and once after a return to the foreground", async () => {
  const page = <AutomationDetailPage automationId={AUTOMATION_ID} tab="activity" />;
  const view = render(page);
  await screen.findByTestId(RUN_TRANSCRIPT);
  expect(mocks.getAutomation).toHaveBeenCalledTimes(1);

  mocks.connection.status = "disconnected";
  view.rerender(<AutomationDetailPage automationId={AUTOMATION_ID} tab="activity" />);
  mocks.connection.status = "connected";
  view.rerender(<AutomationDetailPage automationId={AUTOMATION_ID} tab="activity" />);
  await vi.waitFor(() => expect(mocks.getAutomation).toHaveBeenCalledTimes(2));
  await act(async () => undefined);

  await act(async () => {
    window.dispatchEvent(new Event("focus"));
    document.dispatchEvent(new Event("visibilitychange"));
  });
  expect(mocks.getAutomation).toHaveBeenCalledTimes(3);
});

// @covers AC-PLATFORM-IDLE-LIVE-UPDATES-003.1
it("reads again when the automation changes during the first read", async () => {
  vi.useFakeTimers();
  mocks.getAutomation.mockReturnValueOnce(new Promise(() => undefined));
  render(<AutomationDetailPage automationId={AUTOMATION_ID} tab="activity" />);
  expect(mocks.getAutomation).toHaveBeenCalledTimes(1);

  await act(async () => {
    emitAutomationChanged({ workspace_id: WORKSPACE_ID, automation_id: AUTOMATION_ID });
    await vi.advanceTimersByTimeAsync(AUTOMATION_CHANGED_DEBOUNCE_MS);
  });

  await vi.waitFor(() => screen.getByTestId(RUN_TRANSCRIPT));
  expect(mocks.getAutomation).toHaveBeenCalledTimes(2);
});
