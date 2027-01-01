import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { RuntimeFlagState } from "@/lib/types/runtime-flags";
import type { SettingsSaveContributor } from "../settings-save-provider";
import { FeatureTogglesSettings } from "./feature-toggles-settings";

const fetchRuntimeFlagsMock = vi.fn();
const updateRuntimeFlagMock = vi.fn();
const updateCoordinatorLevelMock = vi.fn();
const toastMock = vi.fn();
const restartHook = vi.hoisted(() => ({ onComplete: null as (() => void) | null }));
let saveContributor: SettingsSaveContributor | null = null;
const DEBUG_MODE_LABEL = "Debug mode";
const COORDINATOR_LEVEL_LABEL = "Coordinator level";
const MISSING_SAVE_CONTRIBUTOR = "missing save contributor";

vi.mock("@kandev/ui/switch", () => ({
  Switch: ({
    checked,
    disabled,
    "aria-label": ariaLabel,
    onCheckedChange,
  }: {
    checked: boolean;
    disabled: boolean;
    "aria-label": string;
    onCheckedChange: (checked: boolean) => void;
  }) => (
    <button
      aria-label={ariaLabel}
      aria-pressed={checked}
      disabled={disabled}
      type="button"
      onClick={() => onCheckedChange(!checked)}
    />
  ),
}));

vi.mock("../settings-save-provider", () => ({
  SettingsSaveDirtyScope: ({ children }: { children: (dirty: boolean) => ReactNode }) =>
    children(false),
  useSettingsSaveContributor: (contributor: SettingsSaveContributor) => {
    saveContributor = contributor;
  },
}));

vi.mock("@/components/toast-provider", () => ({
  useToast: () => ({ toast: toastMock }),
}));

vi.mock("@/lib/api/domains/runtime-flags-api", () => ({
  fetchRuntimeFlags: (...args: unknown[]) => fetchRuntimeFlagsMock(...args),
  updateRuntimeFlag: (...args: unknown[]) => updateRuntimeFlagMock(...args),
  updateCoordinatorLevel: (...args: unknown[]) => updateCoordinatorLevelMock(...args),
}));

vi.mock("@/hooks/domains/system/use-kandev-restart", () => ({
  useKandevRestart: ({ onComplete }: { onComplete?: () => void }) => {
    restartHook.onComplete = onComplete ?? null;
    return {
      phase: "idle",
      errorMessage: null,
      isRestarting: false,
      start: vi.fn(),
      dismiss: vi.fn(),
    };
  },
}));

beforeEach(() => {
  fetchRuntimeFlagsMock.mockReset();
  updateRuntimeFlagMock.mockReset();
  updateCoordinatorLevelMock.mockReset();
  toastMock.mockReset();
  restartHook.onComplete = null;
  saveContributor = null;
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

// eslint-disable-next-line max-lines-per-function -- related coordinator level presentation and save cases share one fixture.
describe("Coordinator level control", () => {
  const coordinatorFlags = [
    "features.coordinator",
    "features.coordinatorPhase2",
    "features.coordinatorPhase3",
    "features.coordinatorPhase31",
  ];

  function coordinatorSource(options: {
    override?: boolean;
    envLocked?: boolean;
  }): RuntimeFlagState["source"] {
    if (options.envLocked) return "env";
    if (options.override === false) return "default";
    return "override";
  }

  function coordinatorState(
    bits: boolean[],
    options: { override?: boolean; envLocked?: boolean } = {},
  ) {
    return coordinatorFlags.map((key, index) =>
      flagState({
        key,
        env_var: `KANDEV_${key.toUpperCase().replace(/[^A-Z0-9]+/g, "_")}`,
        label: key,
        kind: "feature",
        stability: "experimental",
        risk_level: "low",
        risk_description: "",
        default_value: false,
        override_value: options.override === false ? null : bits[index],
        effective_value: bits[index],
        source: coordinatorSource(options),
        env_locked: Boolean(options.envLocked),
        requires_restart_to_apply: false,
      }),
    );
  }

  it("renders one level selector instead of four phase cards", () => {
    const flags = coordinatorState([true, true, true, false]);
    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={flags} restartCapability={null} />
      </TooltipProvider>,
    );

    const card = screen.getByTestId("coordinator-level-setting");
    expect(card).not.toBeNull();
    expect(screen.getByLabelText(COORDINATOR_LEVEL_LABEL)).toHaveProperty("value", "autonomy");
    expect(card.textContent).toContain("Running: Autonomy");
    for (const key of coordinatorFlags) {
      expect(screen.queryByTestId(`feature-toggle-${key}`)).toBeNull();
    }
    expect(screen.getAllByRole("option").map((option) => option.textContent)).toEqual([
      "Disabled",
      "Proposals",
      "Control",
      "Autonomy",
      "Measured autonomy",
    ]);
  });

  it("stages a higher level through confirmation and saves it with PUT", async () => {
    const flags = coordinatorState([true, false, false, false]);
    const saved = coordinatorState([true, true, false, false]);
    updateCoordinatorLevelMock.mockResolvedValueOnce({
      flags: saved,
      coordinator_level: {
        running: "proposals",
        requested: "control",
        env_locked: false,
        locking_env_vars: [],
        requires_restart_to_apply: true,
      },
    });
    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={flags} restartCapability={null} />
      </TooltipProvider>,
    );

    fireEvent.change(screen.getByLabelText(COORDINATOR_LEVEL_LABEL), {
      target: { value: "autonomy" },
    });
    expect(screen.getByTestId("coordinator-level-confirm-dialog")).not.toBeNull();
    fireEvent.click(screen.getByTestId("coordinator-level-confirm"));
    expect(screen.getByLabelText(COORDINATOR_LEVEL_LABEL)).toHaveProperty("value", "autonomy");
    expect(saveContributor?.isDirty).toBe(true);
    if (!saveContributor) throw new Error(MISSING_SAVE_CONTRIBUTOR);
    await saveContributor.save(saveContributor.revision);
    expect(updateCoordinatorLevelMock).toHaveBeenCalledWith("autonomy");
    await waitFor(() => expect(saveContributor?.isDirty).toBe(false));
  });

  it("resets the level override with explicit null", async () => {
    const flags = coordinatorState([true, true, false, false]);
    const saved = coordinatorState([false, false, false, false], { override: false });
    updateCoordinatorLevelMock.mockResolvedValueOnce({
      flags: saved,
      coordinator_level: {
        running: "control",
        requested: "disabled",
        env_locked: false,
        locking_env_vars: [],
        requires_restart_to_apply: true,
      },
    });
    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={flags} restartCapability={null} />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Reset override" }));
    if (!saveContributor) throw new Error(MISSING_SAVE_CONTRIBUTOR);
    await saveContributor.save(saveContributor.revision);
    expect(updateCoordinatorLevelMock).toHaveBeenCalledWith(null);
  });

  it("locks the selector and reset when any constituent environment controls the level", () => {
    const flags = coordinatorState([true, true, true, false], { envLocked: true });
    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={flags} restartCapability={null} />
      </TooltipProvider>,
    );
    expect(screen.getByLabelText(COORDINATOR_LEVEL_LABEL)).toHaveProperty("disabled", true);
    expect(screen.getByRole("button", { name: "Reset override" })).toHaveProperty("disabled", true);
    expect(screen.getByTestId("coordinator-level-setting").textContent).toContain(
      "Locked by environment: KANDEV_FEATURES_COORDINATOR, KANDEV_FEATURES_COORDINATORPHASE2",
    );
  });

  it("shows the profile default level on reset and confirms elevation", async () => {
    const flags = coordinatorState([false, false, false, false]).map((flag, index) => ({
      ...flag,
      default_value: index < 3,
      override_value: false,
      effective_value: false,
      source: "override" as const,
    }));
    updateCoordinatorLevelMock.mockResolvedValueOnce({
      flags: coordinatorState([true, true, true, false], { override: false }),
      coordinator_level: {
        running: "disabled",
        requested: "autonomy",
        env_locked: false,
        locking_env_vars: [],
        requires_restart_to_apply: true,
      },
    });
    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={flags} restartCapability={null} />
      </TooltipProvider>,
    );
    fireEvent.click(screen.getByRole("button", { name: "Reset override" }));
    expect(screen.getByTestId("coordinator-level-confirm-dialog")).not.toBeNull();
    fireEvent.click(screen.getByTestId("coordinator-level-confirm"));
    expect(screen.getByLabelText(COORDINATOR_LEVEL_LABEL)).toHaveProperty("value", "autonomy");
    expect(screen.getByTestId("coordinator-level-pending").textContent).toContain(
      "Pending restart: Autonomy",
    );
    if (!saveContributor) throw new Error(MISSING_SAVE_CONTRIBUTOR);
    await saveContributor.save(saveContributor.revision);
    expect(updateCoordinatorLevelMock).toHaveBeenCalledWith(null);
  });

  it("ignores orphan coordinator bits when the resolved level matches the running level", () => {
    const flags = coordinatorState([true, false, true, true]).map((flag, index) => ({
      ...flag,
      restart_required: true,
      requires_restart_to_apply: index >= 2,
    }));
    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={flags} restartCapability={null} />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("coordinator-level-running").textContent).toContain(
      "Running: Proposals",
    );
    expect(screen.queryByText("Restart required")).toBeNull();
  });

  it("preserves a newer selector edit made while a save is in flight", async () => {
    const flags = coordinatorState([true, true, true, false]);
    let resolveSave: (value: unknown) => void = () => {};
    updateCoordinatorLevelMock.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveSave = resolve;
      }),
    );
    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={flags} restartCapability={null} />
      </TooltipProvider>,
    );
    const selector = screen.getByLabelText(COORDINATOR_LEVEL_LABEL);
    fireEvent.change(selector, { target: { value: "control" } });
    if (!saveContributor) throw new Error(MISSING_SAVE_CONTRIBUTOR);
    const pendingSave = saveContributor.save(saveContributor.revision);
    await waitFor(() => expect(updateCoordinatorLevelMock).toHaveBeenCalledWith("control"));

    fireEvent.change(selector, { target: { value: "proposals" } });
    expect(selector).toHaveProperty("value", "proposals");
    resolveSave({
      flags: coordinatorState([true, true, false, false]),
      coordinator_level: {
        running: "autonomy",
        requested: "control",
        env_locked: false,
        locking_env_vars: [],
        requires_restart_to_apply: true,
      },
    });
    await pendingSave;
    await waitFor(() => expect(saveContributor?.isDirty).toBe(true));
    expect(selector).toHaveProperty("value", "proposals");
  });

  it("preserves a selector edit made while a reload is in flight", async () => {
    const flags = coordinatorState([true, true, true, false]);
    let resolveReload: (value: unknown) => void = () => {};
    fetchRuntimeFlagsMock.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveReload = resolve;
      }),
    );
    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={flags} restartCapability={null} />
      </TooltipProvider>,
    );
    const selector = screen.getByLabelText(COORDINATOR_LEVEL_LABEL);
    if (!restartHook.onComplete) throw new Error("restart hook was not registered");
    act(() => restartHook.onComplete?.());
    await waitFor(() => expect(fetchRuntimeFlagsMock).toHaveBeenCalledTimes(1));

    fireEvent.change(selector, { target: { value: "control" } });
    expect(selector).toHaveProperty("value", "control");
    await act(async () => {
      resolveReload({
        flags: coordinatorState([true, true, true, false]),
        coordinator_level: {
          running: "autonomy",
          requested: "autonomy",
          env_locked: false,
          locking_env_vars: [],
          requires_restart_to_apply: false,
        },
      });
    });
    expect(selector).toHaveProperty("value", "control");
    await waitFor(() => expect(saveContributor?.isDirty).toBe(true));
  });

  it("clears a false dirty state after a coordinator save and an undone flag edit", async () => {
    const flags = [...coordinatorState([true, true, true, false]), flagState()];
    let resolveSave: (value: unknown) => void = () => {};
    updateCoordinatorLevelMock.mockReturnValueOnce(
      new Promise((resolve) => {
        resolveSave = resolve;
      }),
    );
    render(
      <TooltipProvider>
        <FeatureTogglesSettings
          initialFlags={flags}
          restartCapability={{ supported: true, mode: "supervisor", adapter: "supervisor" }}
        />
      </TooltipProvider>,
    );
    const selector = screen.getByLabelText(COORDINATOR_LEVEL_LABEL);
    fireEvent.change(selector, { target: { value: "control" } });
    if (!saveContributor) throw new Error(MISSING_SAVE_CONTRIBUTOR);
    const pendingSave = saveContributor.save(saveContributor.revision);
    await waitFor(() => expect(updateCoordinatorLevelMock).toHaveBeenCalledWith("control"));

    const debugToggle = screen.getByRole("button", { name: `Toggle ${DEBUG_MODE_LABEL}` });
    fireEvent.click(debugToggle);
    resolveSave({
      flags: [...coordinatorState([true, true, false, false]), flagState()],
      coordinator_level: {
        running: "autonomy",
        requested: "control",
        env_locked: false,
        locking_env_vars: [],
        requires_restart_to_apply: true,
      },
    });
    await pendingSave;
    fireEvent.click(debugToggle);

    await waitFor(() => expect(saveContributor?.isDirty).toBe(false));
    expect(screen.getByRole("button", { name: "Restart" })).toHaveProperty("disabled", false);
  });

  it("reloads persisted values and keeps the running level visible when save fails", async () => {
    const flags = coordinatorState([true, false, false, false]);
    const persisted = coordinatorState([true, false, false, false]);
    updateCoordinatorLevelMock.mockRejectedValueOnce(new Error("boom"));
    fetchRuntimeFlagsMock.mockResolvedValueOnce({
      flags: persisted,
      coordinator_level: {
        running: "proposals",
        requested: "proposals",
        env_locked: false,
        locking_env_vars: [],
        requires_restart_to_apply: false,
      },
    });
    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={flags} restartCapability={null} />
      </TooltipProvider>,
    );
    fireEvent.change(screen.getByLabelText(COORDINATOR_LEVEL_LABEL), {
      target: { value: "control" },
    });
    if (!saveContributor) throw new Error(MISSING_SAVE_CONTRIBUTOR);
    await expect(saveContributor.save(saveContributor.revision)).rejects.toThrow("boom");
    expect(fetchRuntimeFlagsMock).toHaveBeenCalled();
    expect(toastMock).toHaveBeenCalledWith({
      title: "Feature toggles could not be saved",
      description: "boom",
      variant: "error",
    });
    expect(screen.getByTestId("coordinator-level-running").textContent).toContain(
      "Running: Proposals",
    );
  });
});

function flagState(overrides: Partial<RuntimeFlagState> = {}): RuntimeFlagState {
  return {
    key: "debug.devMode",
    env_var: "KANDEV_DEBUG_DEV_MODE",
    label: DEBUG_MODE_LABEL,
    description: "Enables diagnostic tools for troubleshooting.",
    kind: "debug",
    stability: "stable",
    risk_level: "high",
    risk_description: "Use only on trusted machines.",
    default_value: false,
    override_value: true,
    effective_value: true,
    source: "override",
    env_locked: false,
    restart_required: true,
    requires_restart_to_apply: true,
    mutable: true,
    ...overrides,
  };
}
