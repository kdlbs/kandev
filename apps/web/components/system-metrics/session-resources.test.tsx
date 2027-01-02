/* eslint-disable max-lines-per-function -- SessionResources interaction cases share one demand fixture. */
import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { SessionResourceFrame } from "@/lib/types/session-resources";
import { ResourceDemandRegistry, type ResourceDemandPayload } from "@/lib/ws/resource-demand";
import { SessionResources } from "./session-resources";

const mocks = vi.hoisted(() => ({
  state: {} as Record<string, unknown>,
  client: null as unknown,
  store: { getState: () => mocks.state },
  responsive: { isMobile: false, isFinePointer: true },
}));

vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: unknown) => unknown) => selector(mocks.state),
  useAppStoreApi: () => mocks.store,
}));
vi.mock("@/lib/ws/connection", () => ({ useWebSocketClient: () => mocks.client }));
vi.mock("@/hooks/use-responsive-breakpoint", () => ({
  useResponsiveBreakpoint: () => ({
    isMobile: mocks.responsive.isMobile,
    isFinePointer: mocks.responsive.isFinePointer,
  }),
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

function setState({
  mode = "active",
  focused = "s1",
  cpu = null as number | null,
  trigger = "click",
  values = true,
  rings = true,
  indicator = "labels",
} = {}) {
  mocks.state = {
    userSettings: {
      systemMetricsDisplay: {
        sessionVisibility: mode,
        sessionDetailsTrigger: trigger,
        values,
        rings,
        indicator,
      },
    },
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
const DETAILS = "session-resources-details";
const demanded = () => send.mock.lastCall?.[0].session_ids;
const flushDemand = () => Promise.resolve();

describe("SessionResources", () => {
  beforeEach(() => {
    vi.useFakeTimers();
    send.mockClear();
    mocks.responsive.isMobile = false;
    mocks.responsive.isFinePointer = true;
    mocks.client = { resources: new ResourceDemandRegistry(send, () => true) };
  });
  afterEach(() => {
    cleanup();
    vi.useRealTimers();
  });

  // @covers AC-PLATFORM-RESOURCES-001.4
  it("requests samples only for the focused session with meters enabled", async () => {
    setState({ focused: "other" });
    render(<SessionResources sessionId="s1" detailActive />);
    setState({ mode: "off" });
    render(<SessionResources sessionId="s1" detailActive />);
    await flushDemand();
    expect(send).not.toHaveBeenCalled();

    setState();
    const view = render(<SessionResources sessionId="s1" detailActive />);
    await flushDemand();
    expect(demanded()).toEqual(["s1"]);
    view.unmount();
    await flushDemand();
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
  it("asks for commands and shows them only once the details are open", async () => {
    setState({ mode: "always", cpu: 1 });
    const entry = (
      mocks.state.system as { resources: Record<string, { frame: SessionResourceFrame }> }
    ).resources.s1;
    entry.frame.processes = [
      { pid: 7, parent_pid: 1, birth: "1", name: "go", command: "go test ./..." },
    ];
    render(<SessionResources sessionId="s1" detailActive />);
    await flushDemand();
    expect(send.mock.lastCall?.[0].detail_session_ids).toEqual([]);
    expect(screen.queryByTitle("go test ./...")).toBeNull();

    fireEvent.click(screen.getByTestId(CONTROL));
    await flushDemand();
    expect(send.mock.lastCall?.[0].detail_session_ids).toEqual(["s1"]);
    expect(screen.getByTitle("go test ./...")).toBeTruthy();
  });

  // @covers AC-PLATFORM-RESOURCES-003.6
  it("opens on hover after 300 ms and requests details only once open", async () => {
    setState({ mode: "always", trigger: "hover", cpu: 1 });
    render(<SessionResources sessionId="s1" detailActive />);
    await flushDemand();
    const control = screen.getByTestId(CONTROL);
    expect(send.mock.lastCall?.[0]).toMatchObject({ detail_session_ids: [], active: false });

    fireEvent.pointerEnter(control);
    act(() => void vi.advanceTimersByTime(299));
    await flushDemand();
    expect(send.mock.lastCall?.[0]).toMatchObject({ detail_session_ids: [], active: true });
    expect(screen.queryByTestId(DETAILS)).toBeNull();

    act(() => void vi.advanceTimersByTime(1));
    await flushDemand();
    expect(send.mock.lastCall?.[0]).toMatchObject({ detail_session_ids: ["s1"], active: true });
    expect(screen.getByTestId(DETAILS)).toBeTruthy();

    fireEvent.pointerLeave(control);
    act(() => void vi.advanceTimersByTime(150));
    await flushDemand();
    expect(send.mock.lastCall?.[0]).toMatchObject({ detail_session_ids: [], active: false });
  });

  // @covers AC-PLATFORM-RESOURCES-003.5
  it("hides percentages when values is off, keeps titles and absolute readings", () => {
    setState({ mode: "always", cpu: 1, values: false });
    const view = render(<SessionResources sessionId="s1" detailActive />);
    const control = screen.getByTestId(CONTROL);
    expect(control.getAttribute("aria-label")).toContain("1 cores");
    expect(screen.queryByText("25%")).toBeNull();
    expect(screen.queryByText("2%")).toBeNull();
    expect(screen.getByTitle("CPU 25%")).toBeTruthy();
    expect(screen.getByTitle("Memory 2%")).toBeTruthy();
    expect(control.querySelectorAll('[data-testid="system-metric-meter"]')).toHaveLength(2);
    view.unmount();

    setState({ mode: "always", cpu: 1, values: false });
    const entry = (
      mocks.state.system as { resources: Record<string, { frame: SessionResourceFrame }> }
    ).resources.s1;
    entry.frame.cpu_capacity_cores = null;
    entry.frame.memory_limit_bytes = null;
    render(<SessionResources sessionId="s1" detailActive />);
    expect(screen.getByText("1 cores")).toBeTruthy();
    expect(screen.getByText("200.0 MB")).toBeTruthy();
  });

  // @covers AC-PLATFORM-RESOURCES-003.6
  it("shows one Open Task Manager action and truncates commands in the phone drawer", async () => {
    mocks.responsive.isMobile = true;
    mocks.responsive.isFinePointer = false;
    setState({ mode: "always", cpu: 1 });
    const entry = (
      mocks.state.system as { resources: Record<string, { frame: SessionResourceFrame }> }
    ).resources.s1;
    entry.frame.processes = [
      {
        pid: 7,
        parent_pid: 1,
        birth: "1",
        name: "go",
        command: "node_modules/.bin/vitest run --pool=forks --project=web",
      },
    ];
    const view = render(<SessionResources sessionId="s1" detailActive />);
    await flushDemand();
    fireEvent.click(screen.getByTestId(CONTROL));
    expect(screen.getByTestId(DETAILS)).toBeTruthy();
    expect(screen.getAllByRole("button", { name: "Open Task Manager" })).toHaveLength(1);
    expect(screen.queryByRole("button", { name: "Processes" })).toBeNull();
    const command = screen.getByTitle("node_modules/.bin/vitest run --pool=forks --project=web");
    expect(command.textContent).toBe("vitest run --pool=forks --project=web");
    expect(command.className).toContain("truncate");
    expect(command.className).not.toContain("break-all");
    view.unmount();
  });

  it("does not open on pointer pass in click mode and opens by keyboard activation in both modes", async () => {
    setState({ mode: "always", cpu: 1 });
    const view = render(<SessionResources sessionId="s1" detailActive />);
    await flushDemand();
    const control = screen.getByTestId(CONTROL);
    fireEvent.pointerEnter(control);
    act(() => void vi.advanceTimersByTime(500));
    await flushDemand();
    expect(send.mock.lastCall?.[0]).toMatchObject({ detail_session_ids: [], active: true });
    control.focus();
    fireEvent.click(control);
    await flushDemand();
    expect(send.mock.lastCall?.[0].detail_session_ids).toEqual(["s1"]);
    view.unmount();
    await flushDemand();

    setState({ mode: "always", trigger: "hover", cpu: 1 });
    render(<SessionResources sessionId="s1" detailActive />);
    await flushDemand();
    const hoverControl = screen.getByTestId(CONTROL);
    hoverControl.focus();
    fireEvent.click(hoverControl);
    await flushDemand();
    expect(send.mock.lastCall?.[0].detail_session_ids).toEqual(["s1"]);
    expect(screen.getByTestId(DETAILS)).toBeTruthy();
  });
});
