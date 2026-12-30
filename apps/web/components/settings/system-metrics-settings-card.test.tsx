import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { SystemMetricsGlobalSettings } from "@/lib/types/system";
import { SettingsSaveProvider } from "./settings-save-provider";
import { SystemMetricsSettingsCard } from "./system-metrics-settings-card";

const settings: SystemMetricsGlobalSettings = {
  metrics: ["cpu_percent", "memory_percent", "disk_percent"],
  interval_seconds: 5,
  backend_disk_path: "/",
  collect_execution: false,
};
const updateSystemMetricsSettingsMock = vi.fn();
const DIRTY_ATTRIBUTE = "data-settings-dirty";

vi.mock("@/lib/api", () => ({
  fetchSystemMetricsSettings: vi.fn(async () => ({ settings })),
  updateSystemMetricsSettings: (...args: unknown[]) => updateSystemMetricsSettingsMock(...args),
}));

afterEach(() => {
  cleanup();
  updateSystemMetricsSettingsMock.mockReset();
});

function renderCard(overrides: Partial<Parameters<typeof SystemMetricsSettingsCard>[0]> = {}) {
  return render(
    <SettingsSaveProvider>
      <SystemMetricsSettingsCard
        showInTopbar
        onShowInTopbarChange={vi.fn()}
        indicator="labels"
        onIndicatorChange={vi.fn()}
        rings
        onRingsChange={vi.fn()}
        sessionDetailsTrigger="click"
        onSessionDetailsTriggerChange={vi.fn()}
        collectAllSessions
        onCollectAllSessionsChange={vi.fn()}
        sessionVisibility="active"
        onSessionVisibilityChange={vi.fn()}
        labels={{ cpu: "C", memory: "M", disk: "D" }}
        onLabelsChange={vi.fn()}
        {...overrides}
      />
    </SettingsSaveProvider>,
  );
}

describe("SystemMetricsSettingsCard", () => {
  it("previews unsaved indicator and ring choices from the live components", () => {
    renderCard();

    const preview = screen.getByTestId("system-metrics-preview");
    expect(within(preview).getAllByText("C").length).toBeGreaterThan(0);
    expect(within(preview).getAllByText("M").length).toBeGreaterThan(0);
    expect(within(preview).getAllByTestId("system-metric-meter").length).toBeGreaterThan(0);
    expect(
      screen.getByTestId("metric-label-cpu").closest('[data-settings-row="true"]'),
    ).toBeTruthy();

    const onRingsChange = vi.fn();
    cleanup();
    renderCard({ indicator: "icons", isIndicatorDirty: true, rings: false, onRingsChange });

    const iconsPreview = screen.getByTestId("system-metrics-preview");
    expect(within(iconsPreview).queryByText("C")).toBeNull();
    expect(within(iconsPreview).queryAllByTestId("system-metric-meter")).toHaveLength(0);
    expect(screen.queryByTestId("metric-label-cpu")).toBeNull();
    const settingsRoot = screen.getByTestId("system-metrics-settings-card");
    expect(settingsRoot.getAttribute(DIRTY_ATTRIBUTE)).toBe("true");
    expect(
      screen.getByRole("combobox", { name: "Beside values" }).getAttribute(DIRTY_ATTRIBUTE),
    ).toBe("true");

    const rings = screen.getByRole("switch", { name: "Rings" });
    expect(rings.getAttribute("data-state")).toBe("unchecked");
    fireEvent.click(rings);
    expect(onRingsChange).toHaveBeenCalledWith(true);
  });

  it("offers click and hover details opening and background collection on SettingsRows", () => {
    const onSessionDetailsTriggerChange = vi.fn();
    const onCollectAllSessionsChange = vi.fn();
    renderCard({
      sessionDetailsTrigger: "hover",
      onSessionDetailsTriggerChange,
      collectAllSessions: false,
      isCollectAllSessionsDirty: true,
      onCollectAllSessionsChange,
    });

    const trigger = screen.getByRole("combobox", { name: "Open details" });
    expect(trigger.closest('[data-settings-row="true"]')).toBeTruthy();
    expect(trigger.textContent).toContain("On hover or click");
    expect(screen.getByRole("combobox", { name: "Session resources" })).toBeTruthy();
    const collectAll = screen.getByRole("switch", { name: "Collect all running sessions" });
    expect(collectAll.getAttribute("data-state")).toBe("unchecked");
    expect(collectAll.closest('[data-settings-row="true"]')).toBeTruthy();
    fireEvent.click(collectAll);
    expect(onCollectAllSessionsChange).toHaveBeenCalledWith(true);
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });

  it("keeps metric changes local until Save changes is pressed", async () => {
    updateSystemMetricsSettingsMock.mockImplementation(async (next) => ({ settings: next }));
    renderCard();

    const cpuMetric = await screen.findByRole("checkbox", { name: "CPU %" });
    expect(screen.getByRole("checkbox", { name: "System load (1 min)" })).toBeTruthy();
    await waitFor(() => expect(cpuMetric.getAttribute("data-state")).toBe("checked"));
    fireEvent.click(cpuMetric);

    expect(updateSystemMetricsSettingsMock).not.toHaveBeenCalled();
    expect(cpuMetric.getAttribute(DIRTY_ATTRIBUTE)).toBe("true");
    const settingsRoot = screen.getByTestId("system-metrics-settings-card");
    expect(settingsRoot.getAttribute(DIRTY_ATTRIBUTE)).toBe("true");

    fireEvent.click(await screen.findByRole("button", { name: "Save changes" }));

    await waitFor(() => expect(updateSystemMetricsSettingsMock).toHaveBeenCalledTimes(1));
    expect(updateSystemMetricsSettingsMock.mock.calls[0]?.[0].metrics).not.toContain("cpu_percent");
    await waitFor(() => expect(cpuMetric.getAttribute(DIRTY_ATTRIBUTE)).toBe("false"));
    expect(settingsRoot.getAttribute(DIRTY_ATTRIBUTE)).toBe("false");
  });
});
