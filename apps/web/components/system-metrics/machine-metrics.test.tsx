import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { SystemMetricsSource } from "@/lib/types/system";
import { MachineMetricsView } from "./machine-metrics";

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

const DISPLAY = {
  indicator: "labels" as const,
  rings: true,
  labels: { cpu: "C", memory: "M", disk: "D" },
  showHostMarker: true,
};

function renderMachine(remote = false) {
  const onOpenManager = vi.fn();
  render(
    <MachineMetricsView
      source={SOURCE}
      remote={remote}
      unavailableReason={null}
      updatedAt="2026-12-30T12:00:00Z"
      metricLimit={4}
      display={DISPLAY}
      iconSize="size-3.5"
      trends={{}}
      onOpenManager={onOpenManager}
    />,
  );
  return onOpenManager;
}

afterEach(cleanup);

describe("MachineMetrics popover", () => {
  it("labels the source header, uses RAM and opens the Task Manager", () => {
    const onOpenManager = renderMachine();
    fireEvent.click(screen.getByTestId("app-status-metrics"));
    const popover = screen.getByTestId("machine-metrics-popover");
    expect(popover.textContent).toContain("devbox");
    expect(popover.textContent).toContain("Host, 5 min");
    expect(popover.textContent).toContain("RAM");
    expect(popover.textContent).not.toContain("Memory");
    expect(popover.textContent).toContain("Updated");
    fireEvent.click(screen.getByRole("button", { name: "Open Task Manager" }));
    expect(onOpenManager).toHaveBeenCalledTimes(1);
  });

  it("uses the Remote label for remote sources", () => {
    renderMachine(true);
    fireEvent.click(screen.getByTestId("app-status-metrics"));
    expect(screen.getByTestId("machine-metrics-popover").textContent).toContain("Remote, 5 min");
  });
});
