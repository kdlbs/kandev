import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { RuntimeFlagState } from "@/lib/types/runtime-flags";
import type { SettingsSaveContributor } from "../settings-save-provider";
import { FeatureTogglesSettings } from "./feature-toggles-settings";

const fetchRuntimeFlagsMock = vi.fn();
const updateRuntimeFlagMock = vi.fn();
const toastMock = vi.fn();
let saveContributor: SettingsSaveContributor | null = null;
const DEBUG_MODE_LABEL = "Debug mode";
const AUTH_TOGGLE_LABEL = "Toggle Authentication & users";
const ORGANIZATIONS_TOGGLE_LABEL = "Toggle Organizations";
const SAVE_CONTRIBUTOR_MISSING = "Save contributor was not registered";
const FEATURE_TOGGLES_LOAD_FAILURE = "Feature toggles could not be loaded.";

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
}));

beforeEach(() => {
  fetchRuntimeFlagsMock.mockReset();
  updateRuntimeFlagMock.mockReset();
  toastMock.mockReset();
  saveContributor = null;
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("browser demo action", () => {
  it("offers the browser demo in a separate tab during debug development", () => {
    render(
      <TooltipProvider>
        <FeatureTogglesSettings
          initialFlags={[flagState({ requires_restart_to_apply: false })]}
          restartCapability={null}
          browserDemoAvailable
        />
      </TooltipProvider>,
    );

    const card = screen.getByTestId("feature-toggle-debug.devMode");
    const toggle = card.querySelector<HTMLButtonElement>("button[aria-expanded]");
    if (!toggle) throw new Error("feature toggle disclosure missing");
    fireEvent.click(toggle);
    const link = screen.getByRole("link", { name: "Open browser demo" });
    expect(link.getAttribute("href")).toBe("/demo");
    expect(link.getAttribute("target")).toBe("_blank");
  });
});

describe("FeatureTogglesSettings", () => {
  it("stages an override until the route save contributor runs", async () => {
    const initial = flagState({
      override_value: null,
      effective_value: false,
      source: "default",
      requires_restart_to_apply: false,
    });
    const persisted = flagState({ override_value: true, effective_value: true });
    updateRuntimeFlagMock.mockResolvedValueOnce({ flags: [persisted] });

    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={[initial]} restartCapability={null} />
      </TooltipProvider>,
    );

    fireEvent.click(screen.getByRole("button", { name: `Toggle ${DEBUG_MODE_LABEL}` }));

    expect(updateRuntimeFlagMock).not.toHaveBeenCalled();
    expect(saveContributor?.isDirty).toBe(true);
    expect(
      screen.getByTestId(`feature-toggle-${initial.key}`).getAttribute("data-settings-dirty"),
    ).toBe("true");
    if (!saveContributor) throw new Error(SAVE_CONTRIBUTOR_MISSING);

    await saveContributor.save(saveContributor.revision);

    expect(updateRuntimeFlagMock).toHaveBeenCalledWith(initial.key, true);
  });

  it("offers the restart action when the supervisor supports restart", () => {
    render(
      <TooltipProvider>
        <FeatureTogglesSettings
          initialFlags={[flagState()]}
          restartCapability={{ supported: true, mode: "supervisor", adapter: "supervisor" }}
        />
      </TooltipProvider>,
    );

    expect(screen.getByText("Restart required")).not.toBeNull();
    expect(screen.getByRole("button", { name: "Restart" })).not.toBeNull();
    expect(screen.queryByText(/terminal or service manager/)).toBeNull();
  });

  it("shows restart support details without offering restart when unsupported", () => {
    render(
      <TooltipProvider>
        <FeatureTogglesSettings
          initialFlags={[flagState()]}
          restartCapability={{
            supported: false,
            mode: "manual",
            reason: "Automatic restart is not available for this launch mode.",
          }}
        />
      </TooltipProvider>,
    );

    expect(screen.getByText("Restart required")).not.toBeNull();
    expect(screen.getByLabelText("Restart support details")).not.toBeNull();
    expect(screen.queryByRole("button", { name: "Restart" })).toBeNull();
    expect(screen.getByText(/terminal or service manager/)).not.toBeNull();
  });

  it("automatically reloads when the initial runtime flags payload is empty", async () => {
    fetchRuntimeFlagsMock.mockResolvedValueOnce({
      flags: [flagState({ requires_restart_to_apply: false })],
    });

    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={[]} restartCapability={null} />
      </TooltipProvider>,
    );

    await waitFor(() => expect(fetchRuntimeFlagsMock).toHaveBeenCalledTimes(1));
    expect(await screen.findByText(DEBUG_MODE_LABEL)).not.toBeNull();
    expect(screen.queryByText(FEATURE_TOGGLES_LOAD_FAILURE)).toBeNull();
  });
});

describe("FeatureTogglesSettings organization dependency", () => {
  it("links to installation controls and blocks enabling Organizations while saved Auth is off", () => {
    render(
      <TooltipProvider>
        <FeatureTogglesSettings
          initialFlags={[authFlag(false), organizationsFlag(false)]}
          restartCapability={null}
        />
      </TooltipProvider>,
    );

    expect(screen.queryByRole("button", { name: AUTH_TOGGLE_LABEL })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: ORGANIZATIONS_TOGGLE_LABEL }));

    const notice = screen.getByTestId("feature-toggle-dependency-notice");
    expect(notice.textContent).toContain("Enable Authentication & users first.");
    expect(notice.querySelector("a")?.getAttribute("href")).toBe(
      "/settings/system/installation-controls",
    );
    expect(saveContributor?.canSave).toBe(false);
    expect(saveContributor?.invalidReason).toBe("Enable Authentication & users first.");
  });

  it("saves an Organizations change without submitting hidden stable controls", async () => {
    updateRuntimeFlagMock.mockResolvedValue({ flags: [] });
    const sshFlag = flagState({
      key: "features.sshConnectionManager",
      env_var: "KANDEV_FEATURES_SSH_CONNECTION_MANAGER",
      label: "SSH connection manager",
      kind: "feature",
      stability: "stable",
      override_value: true,
      effective_value: true,
      source: "default",
    });
    render(
      <TooltipProvider>
        <FeatureTogglesSettings
          initialFlags={[authFlag(true), organizationsFlag(false), sshFlag]}
          restartCapability={null}
        />
      </TooltipProvider>,
    );

    expect(screen.queryByTestId("feature-toggle-features.sshConnectionManager")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: ORGANIZATIONS_TOGGLE_LABEL }));
    if (!saveContributor) throw new Error(SAVE_CONTRIBUTOR_MISSING);
    await saveContributor.save(saveContributor.revision);

    expect(updateRuntimeFlagMock.mock.calls.map(([key]) => key)).toEqual(["features.multiTenancy"]);
  });
});

describe("FeatureTogglesSettings bootstrap reload", () => {
  it("shows a loading state while the empty initial runtime flags payload reloads", async () => {
    let resolveFlags: (value: { flags: RuntimeFlagState[] }) => void = () => {};
    fetchRuntimeFlagsMock.mockReturnValueOnce(
      new Promise<{ flags: RuntimeFlagState[] }>((resolve) => {
        resolveFlags = resolve;
      }),
    );

    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={[]} restartCapability={null} />
      </TooltipProvider>,
    );

    await waitFor(() => expect(fetchRuntimeFlagsMock).toHaveBeenCalledTimes(1));
    expect(screen.getByText("Loading feature toggles...")).not.toBeNull();
    expect(screen.queryByText(FEATURE_TOGGLES_LOAD_FAILURE)).toBeNull();

    resolveFlags({ flags: [flagState({ requires_restart_to_apply: false })] });

    expect(await screen.findByText(DEBUG_MODE_LABEL)).not.toBeNull();
  });

  it("keeps the retry state and shows a toast when the empty initial reload fails", async () => {
    fetchRuntimeFlagsMock.mockRejectedValueOnce(new Error("boom"));

    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={[]} restartCapability={null} />
      </TooltipProvider>,
    );

    expect(await screen.findByText(FEATURE_TOGGLES_LOAD_FAILURE)).not.toBeNull();
    expect(screen.getByRole("button", { name: "Retry" })).not.toBeNull();
    expect(toastMock).toHaveBeenCalledWith({
      title: "Failed to load feature toggles",
      description: "boom",
      variant: "error",
    });
  });

  it("keeps the retry state without a toast when the empty initial reload returns no flags", async () => {
    fetchRuntimeFlagsMock.mockResolvedValueOnce({ flags: [] });

    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={[]} restartCapability={null} />
      </TooltipProvider>,
    );

    expect(await screen.findByText(FEATURE_TOGGLES_LOAD_FAILURE)).not.toBeNull();
    expect(screen.getByRole("button", { name: "Retry" })).not.toBeNull();
    expect(toastMock).not.toHaveBeenCalled();
  });

  it("deduplicates the empty initial reload across remounts while the request is in flight", async () => {
    let resolveFlags: (value: { flags: RuntimeFlagState[] }) => void = () => {};
    fetchRuntimeFlagsMock.mockReturnValueOnce(
      new Promise<{ flags: RuntimeFlagState[] }>((resolve) => {
        resolveFlags = resolve;
      }),
    );

    const firstRender = render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={[]} restartCapability={null} />
      </TooltipProvider>,
    );
    await waitFor(() => expect(fetchRuntimeFlagsMock).toHaveBeenCalledTimes(1));
    firstRender.unmount();

    render(
      <TooltipProvider>
        <FeatureTogglesSettings initialFlags={[]} restartCapability={null} />
      </TooltipProvider>,
    );
    expect(fetchRuntimeFlagsMock).toHaveBeenCalledTimes(1);

    resolveFlags({ flags: [flagState({ requires_restart_to_apply: false })] });

    expect(await screen.findByText(DEBUG_MODE_LABEL)).not.toBeNull();
  });
});

function authFlag(enabled: boolean): RuntimeFlagState {
  return flagState({
    key: "features.auth",
    env_var: "KANDEV_FEATURES_AUTH",
    label: "Authentication & users",
    description: "Requires every visitor to sign in.",
    kind: "feature",
    stability: "stable",
    risk_level: "high",
    risk_description: "Turning this on locks the instance behind a login.",
    default_value: false,
    override_value: enabled,
    effective_value: enabled,
    source: "override",
    requires_restart_to_apply: true,
  });
}

function organizationsFlag(enabled: boolean): RuntimeFlagState {
  return flagState({
    key: "features.multiTenancy",
    env_var: "KANDEV_FEATURES_MULTI_TENANCY",
    label: "Organizations",
    description: "Adds organizations above users.",
    kind: "feature",
    stability: "experimental",
    risk_level: "high",
    risk_description: "Requires Authentication & users.",
    default_value: false,
    override_value: enabled,
    effective_value: enabled,
    source: "override",
    requires_restart_to_apply: true,
  });
}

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
