/* eslint-disable max-lines-per-function -- Settings interaction cases share one fixture. */
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { SystemMetricsGlobalSettings } from "@/lib/types/system";
import { revealSettingsTarget } from "@/lib/settings-discovery/target";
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
const MINIMAL = "Minimal";
const STANDARD = "Standard";
const NUMBERS = "Numbers";
const CUSTOM = "Custom";
const LETTERS = "Letters";
const ICONS = "Icons";
const RING = "Ring";
const PERCENTAGE = "Percentage";
const MEASURE_ALL = "Measure all running sessions";
const ARIA_CHECKED = "aria-checked";
const CHECKED = "checked";
const SAMPLE_VALUE = "42%";
const DATA_STATE = "data-state";
const CPU_LABEL_INPUT = "metric-label-cpu";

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
        values
        onValuesChange={vi.fn()}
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
  // @covers AC-PLATFORM-RESOURCES-003.5, AC-PLATFORM-RESOURCES-003.7
  it("derives the selected preset from stored values and shows a live sample on each row", () => {
    renderCard();

    expect(screen.queryByTestId("system-metrics-preview")).toBeNull();
    expect(screen.getByRole("radio", { name: STANDARD }).getAttribute(ARIA_CHECKED)).toBe("true");
    expect(screen.getByRole("radio", { name: MINIMAL }).getAttribute(ARIA_CHECKED)).toBe("false");
    expect(screen.getByRole("radio", { name: NUMBERS }).getAttribute(ARIA_CHECKED)).toBe("false");
    expect(screen.getByRole("radio", { name: CUSTOM }).getAttribute(ARIA_CHECKED)).toBe("false");
    const standardSample = screen.getByTestId("meter-sample-standard");
    expect(within(standardSample).getByText("C")).toBeTruthy();
    expect(within(standardSample).getByText(SAMPLE_VALUE)).toBeTruthy();
    expect(within(standardSample).getAllByTestId("system-metric-meter")).toHaveLength(3);
    const minimalSample = screen.getByTestId("meter-sample-minimal");
    expect(within(minimalSample).queryByText(SAMPLE_VALUE)).toBeNull();
    expect(within(minimalSample).getAllByTestId("system-metric-meter")).toHaveLength(3);
    const numbersSample = screen.getByTestId("meter-sample-numbers");
    expect(within(numbersSample).getByText(SAMPLE_VALUE)).toBeTruthy();
    expect(within(numbersSample).queryAllByTestId("system-metric-meter")).toHaveLength(0);
    expect(screen.queryByTestId(CPU_LABEL_INPUT)).toBeNull();
  });

  it("selects presets without replacing custom letters and shows Custom controls", () => {
    const onIndicatorChange = vi.fn();
    const onRingsChange = vi.fn();
    const onValuesChange = vi.fn();
    const onLabelsChange = vi.fn();
    renderCard({
      indicator: "labels",
      rings: true,
      values: true,
      labels: { cpu: "CPU", memory: "MEM", disk: "DSK" },
      onIndicatorChange,
      onRingsChange,
      onValuesChange,
      onLabelsChange,
    });

    expect(within(screen.getByTestId("meter-sample-standard")).getByText("CPU")).toBeTruthy();
    fireEvent.click(screen.getByRole("radio", { name: MINIMAL }));
    expect(onIndicatorChange).toHaveBeenCalledWith("none");
    expect(onRingsChange).toHaveBeenCalledWith(true);
    expect(onValuesChange).toHaveBeenCalledWith(false);
    expect(onLabelsChange).not.toHaveBeenCalled();

    cleanup();
    renderCard({
      indicator: "icons",
      rings: false,
      values: true,
      labels: { cpu: "CPU", memory: "MEM", disk: "DSK" },
      onIndicatorChange,
      onRingsChange,
      onValuesChange,
      onLabelsChange,
    });
    expect(screen.getByRole("radio", { name: NUMBERS }).getAttribute(ARIA_CHECKED)).toBe("true");
    fireEvent.click(screen.getByRole("radio", { name: STANDARD }));
    expect(onIndicatorChange).toHaveBeenCalledWith("labels");
    expect(onRingsChange).toHaveBeenCalledWith(true);
    expect(onValuesChange).toHaveBeenCalledWith(true);
    expect(onLabelsChange).not.toHaveBeenCalled();
  });

  // @covers AC-PLATFORM-RESOURCES-003.5
  it("keeps Custom expanded after choosing it without changing values", () => {
    const onIndicatorChange = vi.fn();
    const onRingsChange = vi.fn();
    const onValuesChange = vi.fn();
    renderCard({ onIndicatorChange, onRingsChange, onValuesChange });

    fireEvent.click(screen.getByRole("radio", { name: CUSTOM }));
    expect(screen.getByRole("radio", { name: CUSTOM }).getAttribute(ARIA_CHECKED)).toBe("true");
    expect(onIndicatorChange).not.toHaveBeenCalled();
    expect(onRingsChange).not.toHaveBeenCalled();
    expect(onValuesChange).not.toHaveBeenCalled();
    expect(screen.getByRole("checkbox", { name: RING }).getAttribute(DATA_STATE)).toBe(CHECKED);
    expect(screen.getByRole("checkbox", { name: PERCENTAGE }).getAttribute(DATA_STATE)).toBe(
      CHECKED,
    );
    expect(screen.getByRole("radio", { name: LETTERS }).getAttribute(ARIA_CHECKED)).toBe("true");
    expect((screen.getByTestId(CPU_LABEL_INPUT) as HTMLInputElement).value).toBe("C");

    fireEvent.click(screen.getByRole("checkbox", { name: RING }));
    expect(onRingsChange).toHaveBeenCalledWith(false);
    fireEvent.click(screen.getByRole("radio", { name: ICONS }));
    expect(onIndicatorChange).toHaveBeenCalledWith("icons");

    cleanup();
    renderCard({
      indicator: "icons",
      rings: true,
      values: true,
      onIndicatorChange,
      onLabelsChange: vi.fn(),
    });
    expect(screen.getByRole("radio", { name: CUSTOM }).getAttribute(ARIA_CHECKED)).toBe("true");
    expect(screen.queryByTestId(CPU_LABEL_INPUT)).toBeNull();
    expect(within(screen.getByTestId("meter-sample-custom")).queryByText("C")).toBeNull();
  });

  it("keeps at least one of Ring and Percentage on and edits custom letters", () => {
    const onRingsChange = vi.fn();
    const onValuesChange = vi.fn();
    const onLabelsChange = vi.fn();
    renderCard({
      indicator: "none",
      rings: true,
      values: false,
      onRingsChange,
      onValuesChange,
      onLabelsChange,
    });

    expect(screen.getByRole("radio", { name: MINIMAL }).getAttribute(ARIA_CHECKED)).toBe("true");
    fireEvent.click(screen.getByRole("radio", { name: CUSTOM }));
    const ring = screen.getByRole("checkbox", { name: RING });
    const percentage = screen.getByRole("checkbox", { name: PERCENTAGE });
    expect(ring.getAttribute(DATA_STATE)).toBe(CHECKED);
    expect(percentage.getAttribute(DATA_STATE)).toBe("unchecked");
    fireEvent.click(ring);
    expect(onRingsChange).not.toHaveBeenCalled();
    fireEvent.click(percentage);
    expect(onValuesChange).toHaveBeenCalledWith(true);

    cleanup();
    renderCard({
      indicator: "labels",
      rings: true,
      values: false,
      onLabelsChange,
    });
    expect(screen.getByRole("radio", { name: CUSTOM }).getAttribute(ARIA_CHECKED)).toBe("true");
    fireEvent.change(screen.getByTestId(CPU_LABEL_INPUT), { target: { value: "X" } });
    expect(onLabelsChange).toHaveBeenCalledWith({ cpu: "X", memory: "M", disk: "D" });
  });

  // @covers AC-PLATFORM-RESOURCES-003.1, AC-PLATFORM-RESOURCES-003.6
  it("renders Behaviour segmented session visibility and switches", () => {
    const onSessionVisibilityChange = vi.fn();
    const onSessionDetailsTriggerChange = vi.fn();
    const onShowInTopbarChange = vi.fn();
    renderCard({
      sessionVisibility: "active",
      sessionDetailsTrigger: "click",
      showInTopbar: true,
      onSessionVisibilityChange,
      onSessionDetailsTriggerChange,
      onShowInTopbarChange,
    });

    expect(screen.getByRole("radio", { name: "When busy" }).getAttribute(ARIA_CHECKED)).toBe(
      "true",
    );
    fireEvent.click(screen.getByRole("radio", { name: "Always" }));
    expect(onSessionVisibilityChange).toHaveBeenCalledWith("always");
    fireEvent.click(screen.getByRole("radio", { name: "Never" }));
    expect(onSessionVisibilityChange).toHaveBeenCalledWith("off");

    const hover = screen.getByRole("switch", { name: "Open details on hover" });
    expect(hover.getAttribute(DATA_STATE)).toBe("unchecked");
    expect(
      screen.getByText(
        "Applies to session details and machine readings. Off, both open on click or keyboard. On, hover shows details and clicking machine readings opens Task Manager.",
      ),
    ).toBeTruthy();
    fireEvent.click(hover);
    expect(onSessionDetailsTriggerChange).toHaveBeenCalledWith("hover");

    const usage = screen.getByRole("switch", { name: "Show this computer's usage" });
    expect(usage.getAttribute(DATA_STATE)).toBe(CHECKED);
    fireEvent.click(usage);
    expect(onShowInTopbarChange).toHaveBeenCalledWith(false);
  });

  it("keeps Advanced expanded by default and collapses it", () => {
    renderCard();
    const toggle = screen.getByRole("button", { name: "Advanced" });
    expect(toggle.getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByRole("switch", { name: MEASURE_ALL })).toBeTruthy();
    expect(screen.getByText("Applies to everyone on this Kandev instance")).toBeTruthy();

    fireEvent.click(toggle);
    expect(toggle.getAttribute("aria-expanded")).toBe("false");
    expect(screen.queryByRole("switch", { name: MEASURE_ALL })).toBeNull();
    fireEvent.click(toggle);
    expect(screen.getByRole("switch", { name: MEASURE_ALL })).toBeTruthy();
  });

  it("renders sampler and remote controls and saves local metric changes", async () => {
    updateSystemMetricsSettingsMock.mockImplementation(async (next) => ({ settings: next }));
    const onCollectAllSessionsChange = vi.fn();
    renderCard({
      collectAllSessions: false,
      onCollectAllSessionsChange,
    });

    const collectAll = screen.getByRole("switch", { name: MEASURE_ALL });
    expect(collectAll.getAttribute(DATA_STATE)).toBe("unchecked");
    expect(collectAll.closest('[data-settings-row="true"]')).toBeTruthy();
    fireEvent.click(collectAll);
    expect(onCollectAllSessionsChange).toHaveBeenCalledWith(true);

    const cpuMetric = await screen.findByRole("checkbox", { name: "CPU" });
    expect(screen.getByRole("checkbox", { name: "Memory" })).toBeTruthy();
    expect(screen.getByRole("checkbox", { name: "Disk" })).toBeTruthy();
    expect(screen.getByRole("checkbox", { name: "CPU temp" })).toBeTruthy();
    expect(screen.getByRole("checkbox", { name: "System load" })).toBeTruthy();
    await waitFor(() => expect(cpuMetric.getAttribute(DATA_STATE)).toBe(CHECKED));
    fireEvent.click(cpuMetric);
    expect(updateSystemMetricsSettingsMock).not.toHaveBeenCalled();
    expect(cpuMetric.getAttribute(DIRTY_ATTRIBUTE)).toBe("true");

    const interval = screen.getByLabelText("Measure every");
    fireEvent.change(interval, { target: { value: "10" } });
    expect(interval.getAttribute(DIRTY_ATTRIBUTE)).toBe("true");
    const diskPath = screen.getByLabelText("Disk path");
    fireEvent.change(diskPath, { target: { value: "/tmp" } });
    expect(diskPath.getAttribute(DIRTY_ATTRIBUTE)).toBe("true");
    const remote = screen.getByRole("switch", { name: "Measure remote environments" });
    expect(remote.getAttribute(DATA_STATE)).toBe("unchecked");
    fireEvent.click(remote);
    expect(remote.getAttribute(DIRTY_ATTRIBUTE)).toBe("true");

    const settingsRoot = screen.getByTestId("system-metrics-settings-card");
    expect(settingsRoot.getAttribute(DIRTY_ATTRIBUTE)).toBe("true");
    fireEvent.click(await screen.findByRole("button", { name: "Save changes" }));

    await waitFor(() => expect(updateSystemMetricsSettingsMock).toHaveBeenCalledTimes(1));
    const submitted = updateSystemMetricsSettingsMock.mock.calls[0]?.[0];
    expect(submitted.metrics).not.toContain("cpu_percent");
    expect(submitted.interval_seconds).toBe(10);
    expect(submitted.backend_disk_path).toBe("/tmp");
    expect(submitted.collect_execution).toBe(true);
    await waitFor(() => expect(cpuMetric.getAttribute(DIRTY_ATTRIBUTE)).toBe("false"));
    expect(settingsRoot.getAttribute(DIRTY_ATTRIBUTE)).toBe("false");
  });

  it("marks the card dirty for values and indicator changes", () => {
    renderCard({ values: false, isValuesDirty: true });
    expect(screen.getByTestId("system-metrics-settings-card").getAttribute(DIRTY_ATTRIBUTE)).toBe(
      "true",
    );
    fireEvent.click(screen.getByRole("radio", { name: CUSTOM }));
    expect(screen.getByRole("checkbox", { name: PERCENTAGE }).getAttribute(DIRTY_ATTRIBUTE)).toBe(
      "true",
    );
  });

  it("focuses the collection switch when the settings link reveals the card", async () => {
    const { container } = renderCard();
    const collect = document.getElementById("collect-execution-metrics") as HTMLButtonElement;
    await waitFor(() => expect(collect.disabled).toBe(false));

    revealSettingsTarget(container);

    expect(document.activeElement).toBe(collect);
  });
});
