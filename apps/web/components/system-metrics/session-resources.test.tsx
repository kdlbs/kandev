import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { SessionResourceFrame } from "@/lib/types/session-resources";
import { ResourceDemandRegistry, type ResourceDemandPayload } from "@/lib/ws/resource-demand";
import { SessionResources } from "./session-resources";

const mocks = vi.hoisted(() => ({
  state: {} as Record<string, unknown>,
  client: null as unknown,
  store: { getState: () => mocks.state },
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) => selector(mocks.state),
  useAppStoreApi: () => mocks.store,
}));
vi.mock("@/lib/ws/connection", () => ({ useWebSocketClient: () => mocks.client }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({ isMobile: false, isFinePointer: true }),
}));

const send = vi.fn<(payload: ResourceDemandPayload) => void>();

function frame(cpu: number): SessionResourceFrame {
  return {
    generation: 1,
    session_id: "s1",
    observed_at: new Date().toISOString(),
    interval_seconds: 2,
    available: true,
    cpu_capacity_cores: 4,
    memory_limit_bytes: 8 * 1024 ** 3,
    totals: { cpu_cores: cpu, memory_bytes: 200 * 1024 ** 2 },
    workload: { memory_bytes: 0 },
  };
}

function setState({ mode = "active", focused = "s1", cpu = null as number | null } = {}) {
  mocks.state = {
    userSettings: { systemMetricsDisplay: { sessionVisibility: mode } },
    tasks: { activeSessionId: focused },
    taskSessions: { items: { s1: { state: "RUNNING" } } },
    turns: { activeBySession: {} },
    backgroundWork: { workloadsBySessionId: {} },
    system: {
      resources: cpu === null ? {} : { s1: { frame: frame(cpu), receivedAt: Date.now() } },
    },
    clearSessionResources: vi.fn(),
  };
}

const CONTROL = "session-resources";
const demanded = () => send.mock.lastCall?.[0].session_ids;

describe("SessionResources", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    send.mockClear();
    mocks.client = { resources: new ResourceDemandRegistry(send, () => true) };
  });
  afterEach(() => {
    cleanup();
    vi.useRealTimers();
  });

  // @covers AC-PLATFORM-RESOURCES-001.4
  it("requests samples only for the focused session with meters enabled", () => {
    setState({ focused: "other" });
    render(<SessionResources sessionId="s1" detailActive />);
    setState({ mode: "off" });
    render(<SessionResources sessionId="s1" detailActive />);
    expect(send).not.toHaveBeenCalled();

    setState();
    const view = render(<SessionResources sessionId="s1" detailActive />);
    expect(demanded()).toEqual(["s1"]);
    view.unmount();
    expect(demanded()).toEqual([]);
  });

  // @covers AC-PLATFORM-RESOURCES-003.2
  it("leaves no control for quiet work and reveals activity until it goes stale", () => {
    setState({ cpu: 0 });
    const view = render(<SessionResources sessionId="s1" detailActive />);
    expect(screen.queryByTestId(CONTROL)).toBeNull();

    act(() => void vi.advanceTimersByTime(10));
    setState({ cpu: 1.5 });
    view.rerender(<SessionResources sessionId="s1" detailActive />);
    expect(screen.getByTestId(CONTROL).getAttribute("aria-label")).toContain("1.5");

    act(() => void vi.advanceTimersByTime(7_000));
    expect(screen.queryByTestId(CONTROL)).toBeNull();
  });

  // @covers AC-PLATFORM-RESOURCES-003.1
  it("reserves the control while waiting when set to Always", () => {
    setState({ mode: "always" });
    render(<SessionResources sessionId="s1" detailActive />);
    expect(screen.getByTestId(CONTROL)).toBeTruthy();
  });

  // @covers AC-PLATFORM-RESOURCES-001.1
  it("asks for commands and shows them only once the details are open", () => {
    setState({ mode: "always", cpu: 1 });
    const entry = (
      mocks.state.system as { resources: Record<string, { frame: SessionResourceFrame }> }
    ).resources.s1;
    entry.frame.processes = [
      { pid: 7, parent_pid: 1, birth: "1", name: "go", command: "go test ./..." },
    ];
    render(<SessionResources sessionId="s1" detailActive />);
    expect(send.mock.lastCall?.[0].detail).toBe(false);
    expect(screen.queryByText("go test ./...")).toBeNull();

    fireEvent.click(screen.getByTestId(CONTROL));

    expect(send.mock.lastCall?.[0].detail).toBe(true);
    expect(screen.getByText("go test ./...")).toBeTruthy();
  });
});
