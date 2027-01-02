import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import type { ReactNode } from "react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { RuntimeFlagState } from "@/lib/types/runtime-flags";
import type { SettingsSaveContributor } from "../settings-save-provider";
import { InstallationControlsSettings } from "./installation-controls-settings";

const fetchRuntimeFlagsMock = vi.fn();
const updateRuntimeFlagMock = vi.fn();
const toastMock = vi.fn();
const saveAllMock = vi.fn();
let saveContributor: SettingsSaveContributor | null = null;
const AUTH_TOGGLE = "Toggle Authentication & users";
const SSH_TOGGLE = "Toggle SSH connection manager";
const MISSING_CONTRIBUTOR = "missing save contributor";
const AUTH_KEY = "features.auth";
const AUTH_CARD_TEST_ID = "feature-toggle-features.auth";
const ARIA_PRESSED = "aria-pressed";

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

vi.mock("../settings-save-provider", async () => {
  class SettingsSaveDeferredError extends Error {
    constructor(message = "Save deferred") {
      super(message);
      this.name = "SettingsSaveDeferredError";
    }
  }
  return {
    SettingsSaveDirtyScope: ({ children }: { children: (dirty: boolean) => ReactNode }) =>
      children(false),
    useSettingsSaveContributor: (contributor: SettingsSaveContributor) => {
      saveContributor = contributor;
    },
    useSettingsSaveCoordinator: () => ({ saveAll: saveAllMock }),
    SettingsSaveDeferredError,
  };
});
vi.mock("@/components/toast-provider", () => ({ useToast: () => ({ toast: toastMock }) }));
vi.mock("@/hooks/domains/system/use-kandev-restart", () => ({
  useKandevRestart: () => ({
    phase: "idle",
    errorMessage: null,
    isRestarting: false,
    start: vi.fn(),
    dismiss: vi.fn(),
  }),
}));
vi.mock("@/lib/api/domains/runtime-flags-api", () => ({
  fetchRuntimeFlags: (...args: unknown[]) => fetchRuntimeFlagsMock(...args),
  updateRuntimeFlag: (...args: unknown[]) => updateRuntimeFlagMock(...args),
}));

function flag(overrides: Partial<RuntimeFlagState>): RuntimeFlagState {
  return {
    key: AUTH_KEY,
    kind: "feature",
    label: "Authentication & users",
    description: "Requires sign-in.",
    stability: "stable",
    risk_level: "high",
    risk_description: "Turning this on locks the instance.",
    effective_value: false,
    default_value: false,
    override_value: null,
    source: "default",
    env_var: "KANDEV_FEATURES_AUTH",
    env_locked: false,
    restart_required: true,
    requires_restart_to_apply: false,
    mutable: true,
    ...overrides,
  };
}

const authOff = flag({});
const sshOn = flag({
  key: "features.sshConnectionManager",
  label: "SSH connection manager",
  description: "SSH executors.",
  env_var: "KANDEV_FEATURES_SSH_CONNECTION_MANAGER",
  effective_value: true,
  default_value: true,
});
const canvasesOn = flag({
  key: "features.canvases",
  label: "Agent-authored canvases",
  description: "Canvases.",
  env_var: "KANDEV_FEATURES_CANVASES",
  effective_value: true,
  default_value: true,
});
const organizations = flag({
  key: "features.multiTenancy",
  label: "Organizations",
  description: "Organizations.",
  stability: "experimental",
  env_var: "KANDEV_FEATURES_MULTI_TENANCY",
  effective_value: true,
  override_value: true,
  source: "override",
});

beforeEach(() => {
  fetchRuntimeFlagsMock.mockReset();
  updateRuntimeFlagMock.mockReset();
  toastMock.mockReset();
  saveAllMock.mockReset();
  saveAllMock.mockImplementation(async () => {
    const contributor = saveContributor;
    if (!contributor) return { canLeave: false, failedIds: new Set() };
    try {
      await contributor.save(contributor.revision);
      return { canLeave: true, failedIds: new Set() };
    } catch (error) {
      if (error instanceof Error && error.name === "SettingsSaveDeferredError") {
        return { canLeave: false, failedIds: new Set() };
      }
      return { canLeave: false, failedIds: new Set([contributor.id]) };
    }
  });
  saveContributor = null;
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

// eslint-disable-next-line max-lines-per-function -- installation scenarios share one fixture.
describe("InstallationControlsSettings", () => {
  it("renders only stable installation controls with running and requested values", () => {
    render(
      <InstallationControlsSettings
        initialFlags={[
          authOff,
          sshOn,
          canvasesOn,
          organizations,
          flag({
            key: "debug.devMode",
            kind: "debug",
            label: "Debug mode",
            stability: "stable",
          }),
        ]}
        restartCapability={null}
      />,
    );
    expect(screen.getByTestId(AUTH_CARD_TEST_ID)).not.toBeNull();
    expect(screen.getByTestId("feature-toggle-features.sshConnectionManager")).not.toBeNull();
    expect(screen.getByTestId("feature-toggle-features.canvases")).not.toBeNull();
    expect(screen.queryByTestId("feature-toggle-features.multiTenancy")).toBeNull();
    expect(screen.queryByTestId("feature-toggle-debug.devMode")).toBeNull();
  });

  it("requires confirmation before saving Auth and cancel reverts only Auth", async () => {
    render(
      <InstallationControlsSettings
        initialFlags={[authOff, sshOn, canvasesOn]}
        restartCapability={null}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: AUTH_TOGGLE }));
    fireEvent.click(screen.getByRole("button", { name: SSH_TOGGLE }));
    if (!saveContributor) throw new Error(MISSING_CONTRIBUTOR);

    await expect(saveContributor.save(saveContributor.revision)).rejects.toThrow();
    expect(updateRuntimeFlagMock).not.toHaveBeenCalled();
    expect((await screen.findByTestId("auth-change-confirmation")).textContent).toContain(
      "first visitor becomes administrator",
    );

    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.queryByTestId("auth-change-confirmation")).toBeNull();
    expect(screen.getByRole("button", { name: AUTH_TOGGLE }).getAttribute(ARIA_PRESSED)).toBe(
      "false",
    );
    expect(screen.getByRole("button", { name: SSH_TOGGLE }).getAttribute(ARIA_PRESSED)).toBe(
      "false",
    );
    expect(saveContributor?.isDirty).toBe(true);
    expect(updateRuntimeFlagMock).not.toHaveBeenCalled();
  });

  it("saves the confirmed Auth snapshot once", async () => {
    updateRuntimeFlagMock.mockImplementation(async (key: string, override: boolean) => {
      const base = [authOff, sshOn, canvasesOn].map((entry) =>
        entry.key === key
          ? { ...entry, override_value: override, effective_value: override }
          : entry,
      );
      return { flags: base };
    });
    render(
      <InstallationControlsSettings
        initialFlags={[authOff, sshOn, canvasesOn]}
        restartCapability={null}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: AUTH_TOGGLE }));
    if (!saveContributor) throw new Error(MISSING_CONTRIBUTOR);
    await expect(saveContributor.save(saveContributor.revision)).rejects.toThrow();
    fireEvent.click(await screen.findByRole("button", { name: "Enable" }));
    await waitFor(() => expect(updateRuntimeFlagMock).toHaveBeenCalledWith(AUTH_KEY, true));
  });

  it("links the Auth prerequisite when Organizations is saved on", () => {
    render(
      <InstallationControlsSettings
        initialFlags={[
          flag({ effective_value: true, override_value: true, source: "override" }),
          organizations,
          sshOn,
          canvasesOn,
        ]}
        restartCapability={null}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: AUTH_TOGGLE }));
    const notice = screen.getByTestId("installation-control-auth-blocked");
    expect(notice.textContent).toContain("Turn off Organizations");
    expect(notice.querySelector("a")?.getAttribute("href")).toBe(
      "/settings/system/feature-toggles",
    );
    expect(saveContributor?.canSave).toBe(false);
  });

  it("keeps the draft after a failed save for retry", async () => {
    fetchRuntimeFlagsMock.mockResolvedValue({ flags: [authOff, sshOn, canvasesOn] });
    updateRuntimeFlagMock.mockRejectedValueOnce(new Error("conflict"));
    render(
      <InstallationControlsSettings
        initialFlags={[authOff, sshOn, canvasesOn]}
        restartCapability={null}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: SSH_TOGGLE }));
    if (!saveContributor) throw new Error(MISSING_CONTRIBUTOR);
    await expect(saveContributor.save(saveContributor.revision)).rejects.toThrow("conflict");
    expect(screen.getByRole("button", { name: SSH_TOGGLE }).getAttribute(ARIA_PRESSED)).toBe(
      "false",
    );
    expect(saveContributor?.isDirty).toBe(true);
  });
  it("derives running values from the persisted snapshot before and after save", async () => {
    const savedAuth = flag({
      effective_value: false,
      override_value: false,
      source: "override",
      requires_restart_to_apply: false,
    });
    const savedSsh = sshOn;
    const savedCanvases = canvasesOn;
    updateRuntimeFlagMock.mockResolvedValue({
      flags: [
        {
          ...savedAuth,
          effective_value: true,
          override_value: true,
          requires_restart_to_apply: true,
        },
        savedSsh,
        savedCanvases,
      ],
    });
    render(
      <TooltipProvider>
        <InstallationControlsSettings
          initialFlags={[savedAuth, savedSsh, savedCanvases]}
          restartCapability={null}
        />
      </TooltipProvider>,
    );
    const card = () => screen.getByTestId(AUTH_CARD_TEST_ID);
    expect(card().textContent).toContain("Running: Off");
    fireEvent.click(screen.getByRole("button", { name: AUTH_TOGGLE }));
    expect(card().textContent).toContain("Running: Off");
    expect(card().textContent).toContain("Requested: On");
    if (!saveContributor) throw new Error(MISSING_CONTRIBUTOR);
    await expect(saveContributor.save(saveContributor.revision)).rejects.toThrow();
    fireEvent.click(await screen.findByRole("button", { name: "Enable" }));
    await waitFor(() => expect(updateRuntimeFlagMock).toHaveBeenCalledWith(AUTH_KEY, true));
    await waitFor(() => expect(card().textContent).toContain("Pending restart"));
    expect(card().textContent).toContain("Running: Off");
    expect(card().textContent).toContain("Requested: On");
  });

  it("requires confirmation for Auth Reset and cancels without changing other drafts", async () => {
    const savedAuth = flag({
      effective_value: true,
      override_value: true,
      source: "override",
      requires_restart_to_apply: false,
    });
    render(
      <InstallationControlsSettings
        initialFlags={[savedAuth, sshOn, canvasesOn]}
        restartCapability={null}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: SSH_TOGGLE }));
    const authCard = screen.getByTestId(AUTH_CARD_TEST_ID);
    const authToggle = authCard.querySelector<HTMLButtonElement>("button[aria-expanded]");
    if (!authToggle) throw new Error("Auth card disclosure missing");
    fireEvent.click(authToggle);
    fireEvent.click(within(authCard).getByRole("button", { name: /use default/i }));
    if (!saveContributor) throw new Error(MISSING_CONTRIBUTOR);
    await expect(saveContributor.save(saveContributor.revision)).rejects.toThrow();
    expect((await screen.findByTestId("auth-change-confirmation")).textContent).toContain(
      "Disable Authentication & users",
    );
    fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
    expect(screen.getByRole("button", { name: AUTH_TOGGLE }).getAttribute(ARIA_PRESSED)).toBe(
      "true",
    );
    expect(screen.getByRole("button", { name: SSH_TOGGLE }).getAttribute(ARIA_PRESSED)).toBe(
      "false",
    );
    expect(updateRuntimeFlagMock).not.toHaveBeenCalled();

    fireEvent.click(
      within(screen.getByTestId(AUTH_CARD_TEST_ID)).getByRole("button", {
        name: /use default/i,
      }),
    );
    await expect(saveContributor.save(saveContributor.revision)).rejects.toThrow();
    updateRuntimeFlagMock.mockResolvedValue({
      flags: [authOff, sshOn, canvasesOn],
    });
    fireEvent.click(await screen.findByRole("button", { name: "Disable" }));
    await waitFor(() => expect(updateRuntimeFlagMock).toHaveBeenCalledWith(AUTH_KEY, null));
  });

  it("prevents duplicate confirmation saves while one is pending", async () => {
    let resolveSave: (value: { flags: RuntimeFlagState[] }) => void = () => {};
    updateRuntimeFlagMock.mockReturnValueOnce(
      new Promise<{ flags: RuntimeFlagState[] }>((resolve) => {
        resolveSave = resolve;
      }),
    );
    render(
      <InstallationControlsSettings
        initialFlags={[authOff, sshOn, canvasesOn]}
        restartCapability={null}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: AUTH_TOGGLE }));
    if (!saveContributor) throw new Error(MISSING_CONTRIBUTOR);
    await expect(saveContributor.save(saveContributor.revision)).rejects.toThrow();
    const enable = await screen.findByRole("button", { name: "Enable" });
    fireEvent.click(enable);
    fireEvent.click(enable);
    await waitFor(() => expect(updateRuntimeFlagMock).toHaveBeenCalledWith(AUTH_KEY, true));
    expect(updateRuntimeFlagMock).toHaveBeenCalledTimes(1);
    expect((screen.getByRole("button", { name: "Enable" }) as HTMLButtonElement).disabled).toBe(
      true,
    );
    resolveSave({ flags: [authOff, sshOn, canvasesOn] });
    await waitFor(() => expect(screen.queryByRole("button", { name: "Enable" })).toBeNull());
  });

  it("refreshes hidden Organizations after a failed save while preserving visible edits", async () => {
    const organizationsEnabled = { ...organizations, effective_value: true, override_value: true };
    updateRuntimeFlagMock.mockRejectedValueOnce(new Error("conflict"));
    fetchRuntimeFlagsMock.mockResolvedValue({
      flags: [authOff, sshOn, canvasesOn, organizationsEnabled],
    });
    render(
      <InstallationControlsSettings
        initialFlags={[authOff, sshOn, canvasesOn, organizations]}
        restartCapability={null}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: SSH_TOGGLE }));
    if (!saveContributor) throw new Error(MISSING_CONTRIBUTOR);
    await expect(saveContributor.save(saveContributor.revision)).rejects.toThrow("conflict");
    expect(screen.getByRole("button", { name: SSH_TOGGLE }).getAttribute(ARIA_PRESSED)).toBe(
      "false",
    );
    expect(screen.getByTestId("installation-control-auth-blocked").textContent).toContain(
      "Turn off Organizations",
    );
    expect(saveContributor?.canSave).toBe(false);
  });
});
