import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { SystemMetricsSource } from "@/lib/types/system";
import { MachineMetricsView, type MachineMetricsDisplay } from "./machine-metrics";

const SOURCE: SystemMetricsSource = {
  id: "kandev-backend",
  label: "devbox",
  kind: "backend",
  observed_at: "2026-12-30T12:00:00Z",
  metrics: [
    { id: "cpu_percent", label: "CPU", unit: "%", value: 42, available: true },
    { id: "memory_percent", label: "Memory", unit: "%", value: 64, available: true },
    { id: "disk_percent", label: "Disk", unit: "%", value: 12, available: true },
  ],
};

const ALL_SOURCE: SystemMetricsSource = {
  ...SOURCE,
  metrics: [
    ...SOURCE.metrics,
    { id: "cpu_temp", label: "CPU temperature", unit: "°C", value: 71, available: true },
    { id: "io_load", label: "System load", value: 2.5, available: true },
  ],
};

const TRIGGER = "app-status-metrics";
const POPOVER = "machine-metrics-popover";
const CPU_LABEL = "CPU 42%";

const DISPLAY: MachineMetricsDisplay = {
  indicator: "labels",
  rings: true,
  values: true,
  labels: { cpu: "C", memory: "M", disk: "D" },
  showHostMarker: true,
  sessionDetailsTrigger: "click",
};

function renderMachine(
  remote = false,
  display: Partial<MachineMetricsDisplay> = {},
  source: SystemMetricsSource = SOURCE,
) {
  const onOpenManager = vi.fn();
  render(
    <MachineMetricsView
      source={source}
      remote={remote}
      unavailableReason={null}
      updatedAt="2026-12-30T12:00:00Z"
      metricLimit={5}
      display={{ ...DISPLAY, ...display }}
      iconSize="size-3.5"
      trends={{}}
      onOpenManager={onOpenManager}
    />,
  );
  return onOpenManager;
}

function touchClick(element: HTMLElement) {
  const event = new MouseEvent("click", { bubbles: true, cancelable: true });
  Object.defineProperty(event, "pointerType", { value: "touch" });
  fireEvent(element, event);
}

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

describe("MachineMetrics popover", () => {
  it("labels the source header, uses RAM and opens the Task Manager", () => {
    const onOpenManager = renderMachine();
    fireEvent.click(screen.getByTestId(TRIGGER));
    const popover = screen.getByTestId(POPOVER);
    expect(popover.textContent).toContain("devbox");
    expect(popover.textContent).toContain("Host, 5 min");
    expect(popover.textContent).toContain("RAM");
    expect(popover.textContent).not.toContain("Memory");
    expect(popover.textContent).toContain("Updated");
    expect(onOpenManager).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Open Task Manager" }));
    expect(onOpenManager).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId(POPOVER)).toBeNull();
  });

  it("uses the Remote label for remote sources", () => {
    renderMachine(true);
    fireEvent.click(screen.getByTestId(TRIGGER));
    expect(screen.getByTestId(POPOVER).textContent).toContain("Remote, 5 min");
  });

  // @covers AC-PLATFORM-RESOURCES-003.5
  it("hides percentages when values is off while keeping readings without a ring", () => {
    renderMachine(false, { values: false }, ALL_SOURCE);
    const trigger = screen.getByTestId(TRIGGER);
    expect(screen.getByLabelText(CPU_LABEL)).toBeTruthy();
    expect(screen.getByLabelText(CPU_LABEL).getAttribute("title")).toBe(CPU_LABEL);
    expect(within(trigger).queryByText("42%")).toBeNull();
    expect(within(trigger).queryByText("64%")).toBeNull();
    expect(within(trigger).queryByText("12%")).toBeNull();
    expect(within(trigger).getByText("71°C")).toBeTruthy();
    expect(within(trigger).getByText("2.5")).toBeTruthy();
    expect(within(trigger).getAllByTestId("system-metric-meter")).toHaveLength(3);
  });
});

describe("MachineMetrics activation", () => {
  // @covers AC-PLATFORM-RESOURCES-003.6
  it("keeps hover closed in click mode and opens details on click or keyboard", () => {
    vi.useFakeTimers();
    const onOpenManager = renderMachine();
    const trigger = screen.getByTestId(TRIGGER);
    fireEvent.pointerEnter(trigger);
    act(() => void vi.advanceTimersByTime(300));
    expect(screen.queryByTestId(POPOVER)).toBeNull();
    expect(onOpenManager).not.toHaveBeenCalled();
    fireEvent.click(trigger, { detail: 0 });
    expect(screen.getByTestId(POPOVER)).toBeTruthy();
    expect(onOpenManager).not.toHaveBeenCalled();
  });

  // @covers AC-PLATFORM-RESOURCES-003.6
  it("opens the Task Manager on click and closes hover details in hover mode", () => {
    vi.useFakeTimers();
    const onOpenManager = renderMachine(false, { sessionDetailsTrigger: "hover" });
    const trigger = screen.getByTestId(TRIGGER);
    fireEvent.pointerEnter(trigger);
    act(() => void vi.advanceTimersByTime(150));
    expect(screen.getByTestId(POPOVER)).toBeTruthy();
    fireEvent.click(trigger);
    expect(onOpenManager).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId(POPOVER)).toBeNull();
    fireEvent.focus(trigger);
    expect(screen.queryByTestId(POPOVER)).toBeNull();
  });

  it("opens the Task Manager on keyboard activation without flashing the popover", () => {
    const onOpenManager = renderMachine(false, { sessionDetailsTrigger: "hover" });
    const trigger = screen.getByTestId(TRIGGER);
    trigger.focus();
    fireEvent.click(trigger, { detail: 0 });
    expect(onOpenManager).toHaveBeenCalledTimes(1);
    expect(screen.queryByTestId(POPOVER)).toBeNull();
  });

  it("keeps touch toggling the popover in hover mode", () => {
    const onOpenManager = renderMachine(false, { sessionDetailsTrigger: "hover" });
    const trigger = screen.getByTestId(TRIGGER);
    touchClick(trigger);
    expect(screen.getByTestId(POPOVER)).toBeTruthy();
    expect(onOpenManager).not.toHaveBeenCalled();
    touchClick(trigger);
    expect(screen.queryByTestId(POPOVER)).toBeNull();
    expect(onOpenManager).not.toHaveBeenCalled();
  });
});
