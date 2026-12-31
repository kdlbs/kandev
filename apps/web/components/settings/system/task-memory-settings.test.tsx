import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { SettingsSaveContributor } from "../settings-save-provider";
import type {
  TaskMemorySettingsResponse,
  TaskMemorySettingsValue,
  TaskMemoryState,
} from "@/lib/types/system-task-memory";

const GIB = 1024 ** 3;
const LOCAL_LABEL = "Limit memory for tasks on this computer";
const REMOTE_LABEL = "Limit memory for remote tasks";
const SAVE_FAILED = "save failed";
const MODE_BADGE = "task-memory-mode-badge";
const STATE_BADGE = "task-memory-state-badge";
const STATE_DESCRIPTION = "task-memory-state-description";
const REMOTE_WARNING = "task-memory-remote-warning";
const ARIA_PRESSED = "aria-pressed";
const fetchSettingsMock = vi.fn();
const updateSettingsMock = vi.fn();
const copyToClipboardMock = vi.fn();
let saveContributor: SettingsSaveContributor | null = null;
let currentRole: "admin" | "member" | undefined;

vi.mock("@/lib/api/domains/settings-api", () => ({
  fetchTaskMemorySettings: (...args: unknown[]) => fetchSettingsMock(...args),
  updateTaskMemorySettings: (...args: unknown[]) => updateSettingsMock(...args),
}));
vi.mock("@/lib/utils/copy-to-clipboard", () => ({
  copyToClipboard: (...args: unknown[]) => copyToClipboardMock(...args),
}));
vi.mock("@/components/state-provider", () => ({
  useAppStore: (selector: (state: { auth: { user?: { role: string } } }) => unknown) =>
    selector({ auth: { user: currentRole ? { role: currentRole } : undefined } }),
}));
vi.mock("../settings-save-provider", () => ({
  useSettingsSaveContributor: (contributor: SettingsSaveContributor) => {
    saveContributor = contributor;
  },
}));
vi.mock("@kandev/ui/switch", () => ({
  Switch: ({
    checked,
    disabled,
    "aria-label": ariaLabel,
    "data-testid": testId,
    onCheckedChange,
  }: {
    checked: boolean;
    disabled: boolean;
    "aria-label": string;
    "data-testid": string;
    onCheckedChange: (checked: boolean) => void;
  }) => (
    <button
      aria-label={ariaLabel}
      data-testid={testId}
      aria-pressed={checked}
      disabled={disabled}
      type="button"
      onClick={() => onCheckedChange(!checked)}
    />
  ),
}));
vi.mock("@kandev/ui/slider", () => ({
  Slider: ({
    value,
    min,
    max,
    disabled,
    "aria-label": ariaLabel,
    "aria-valuetext": valueText,
    "data-testid": testId,
    onValueChange,
  }: {
    value: number[];
    min: number;
    max: number;
    disabled?: boolean;
    "aria-label": string;
    "aria-valuetext": string;
    "data-testid": string;
    onValueChange: (value: number[]) => void;
  }) => (
    <input
      type="range"
      data-testid={testId}
      aria-label={ariaLabel}
      aria-valuetext={valueText}
      min={min}
      max={max}
      value={value[0]}
      disabled={disabled}
      onChange={(event) => onValueChange([Number(event.target.value)])}
    />
  ),
}));

import { TaskMemorySettings } from "./task-memory-settings";

type ResponseOverrides = {
  settings?: Partial<TaskMemorySettingsValue>;
  usable_bytes?: number;
  automatic_bytes?: number;
  effective_bytes?: number | null;
  state?: TaskMemoryState;
  reason?: TaskMemorySettingsResponse["reason"];
  enable_command?: string;
  kill_count?: number | null;
};

function response(overrides: ResponseOverrides = {}): TaskMemorySettingsResponse {
  const settings: TaskMemorySettingsValue = {
    mode: "off",
    custom_gib: 0,
    remote: false,
    ...overrides.settings,
  };
  const usable = overrides.usable_bytes ?? 22 * GIB;
  const automatic = overrides.automatic_bytes ?? 16.5 * GIB;
  const state = overrides.state ?? (settings.mode === "off" ? "off" : "active");
  let effective: number | null = overrides.effective_bytes ?? null;
  if (overrides.effective_bytes === undefined && state === "active") {
    effective = settings.mode === "custom" ? settings.custom_gib * GIB : automatic;
  }
  return {
    settings,
    usable_bytes: usable,
    automatic_bytes: automatic,
    effective_bytes: effective,
    state,
    reason: overrides.reason ?? "",
    ...(overrides.enable_command ? { enable_command: overrides.enable_command } : {}),
    kill_count: overrides.kill_count === undefined ? 3 : overrides.kill_count,
  };
}

function requireContributor(): SettingsSaveContributor {
  if (!saveContributor) throw new Error("save contributor was not registered");
  return saveContributor;
}

function localSwitch(): HTMLElement {
  return screen.getByTestId("task-memory-local-enabled");
}

function remoteSwitch(): HTMLElement {
  return screen.getByTestId("task-memory-remote-enabled");
}

beforeEach(() => {
  fetchSettingsMock.mockReset();
  updateSettingsMock.mockReset();
  copyToClipboardMock.mockReset();
  copyToClipboardMock.mockResolvedValue(true);
  fetchSettingsMock.mockResolvedValue(response());
  currentRole = "admin";
  saveContributor = null;
});

afterEach(() => {
  cleanup();
  vi.clearAllMocks();
});

describe("TaskMemorySettings — local draft and state", () => {
  it("starts off with no slider or status and loads the remote switch", async () => {
    render(<TaskMemorySettings />);
    const toggle = await screen.findByLabelText(LOCAL_LABEL);

    expect(toggle).toHaveProperty("disabled", false);
    expect(toggle.getAttribute(ARIA_PRESSED)).toBe("false");
    expect(screen.queryByRole("slider")).toBeNull();
    expect(screen.queryByTestId("task-memory-status")).toBeNull();
    expect(remoteSwitch().getAttribute(ARIA_PRESSED)).toBe("false");
    expect(screen.getByRole("button", { name: `About ${LOCAL_LABEL}` })).toBeTruthy();
  });

  it("turning on selects Automatic, shows the automatic size, and saves mode automatic", async () => {
    updateSettingsMock.mockResolvedValueOnce(
      response({
        settings: { mode: "automatic" },
        state: "unavailable",
        reason: "setup_failed",
        kill_count: null,
      }),
    );
    render(<TaskMemorySettings />);
    const toggle = await screen.findByLabelText(LOCAL_LABEL);
    fireEvent.click(toggle);

    expect(screen.getByRole("slider")).toHaveProperty("max", "22");
    expect(screen.getByRole("slider")).toHaveProperty("min", "1");
    expect(screen.getByTestId(MODE_BADGE).textContent).toBe("Automatic");
    expect(screen.queryByTestId(STATE_BADGE)).toBeNull();
    expect(screen.getByTestId("task-memory-for-tasks").textContent).toBe("16.5 GB for tasks");
    expect(screen.getByTestId("task-memory-kept-free").textContent).toBe("5.5 GB kept free");
    expect(saveContributor?.isDirty).toBe(true);

    await act(async () => {
      const contributor = requireContributor();
      await contributor.save(contributor.revision);
    });

    expect(updateSettingsMock).toHaveBeenCalledWith({ mode: "automatic" });
    expect(screen.getByTestId(STATE_BADGE).textContent).toBe("Unavailable");
    expect(screen.getByTestId(STATE_DESCRIPTION).textContent).toContain("could not apply");
    await waitFor(() => expect(saveContributor?.isDirty).toBe(false));
  });

  it("shows draft sizes while the active badge keeps the server size", async () => {
    fetchSettingsMock.mockResolvedValueOnce(
      response({ settings: { mode: "automatic" }, state: "active" }),
    );
    render(<TaskMemorySettings />);
    await screen.findByLabelText(LOCAL_LABEL);
    expect(screen.getByTestId(STATE_BADGE).textContent).toBe("Active");

    fireEvent.change(screen.getByRole("slider"), { target: { value: "12" } });

    expect(screen.getByTestId(MODE_BADGE).textContent).toBe("Custom");
    expect(screen.getByTestId("task-memory-for-tasks").textContent).toBe("12 GB for tasks");
    expect(screen.getByTestId("task-memory-kept-free").textContent).toBe("10 GB kept free");
    expect(screen.getByTestId(STATE_BADGE).textContent).toBe("Active at 16.5 GB");
    expect(screen.getByTestId("task-memory-kill-count").textContent).toBe("3 processes stopped");
  });

  it("restores Automatic with Use automatic and saves a custom size", async () => {
    fetchSettingsMock.mockResolvedValueOnce(
      response({ settings: { mode: "automatic" }, state: "active" }),
    );
    updateSettingsMock.mockResolvedValueOnce(
      response({ settings: { mode: "custom", custom_gib: 12 }, state: "active" }),
    );
    render(<TaskMemorySettings />);
    await screen.findByLabelText(LOCAL_LABEL);

    fireEvent.change(screen.getByRole("slider"), { target: { value: "12" } });
    const useAutomatic = screen.getByRole("button", { name: "Use automatic" });
    fireEvent.click(useAutomatic);
    expect(screen.getByTestId(MODE_BADGE).textContent).toBe("Automatic");
    expect(screen.getByTestId(STATE_BADGE).textContent).toBe("Active");
    expect(saveContributor?.isDirty).toBe(false);

    fireEvent.change(screen.getByRole("slider"), { target: { value: "11" } });
    fireEvent.change(screen.getByRole("slider"), { target: { value: "12" } });
    await act(async () => {
      const contributor = requireContributor();
      await contributor.save(contributor.revision);
    });

    expect(updateSettingsMock).toHaveBeenCalledWith({ mode: "custom", custom_gib: 12 });
    await waitFor(() => expect(saveContributor?.isDirty).toBe(false));
  });
});

describe("TaskMemorySettings — server states and validation", () => {
  it("shows Restart needed and Inherited without management actions", async () => {
    fetchSettingsMock.mockResolvedValueOnce(
      response({ settings: { mode: "automatic" }, state: "restart_required" }),
    );
    const { unmount } = render(<TaskMemorySettings />);
    await screen.findByLabelText(LOCAL_LABEL);
    expect(screen.getByTestId(STATE_BADGE).textContent).toBe("Restart needed");
    expect(screen.getByTestId(STATE_DESCRIPTION).textContent).toBe(
      "The limit starts after Kandev restarts. Running tasks continue.",
    );
    expect(screen.queryByTestId("task-memory-pause")).toBeNull();
    unmount();

    fetchSettingsMock.mockResolvedValueOnce(
      response({ settings: { mode: "automatic" }, state: "inherited" }),
    );
    render(<TaskMemorySettings />);
    await screen.findByLabelText(LOCAL_LABEL);
    expect(screen.getByTestId(STATE_BADGE).textContent).toBe("Inherited");
    expect(screen.getByTestId(STATE_DESCRIPTION).textContent).toBe(
      "Set by the Kandev that runs this one.",
    );
  });

  it.each([
    ["cgroup_v2_missing", "cgroup v2 memory controller is not available"],
    ["user_manager_missing", "systemd user manager is not available"],
    ["setup_failed", "could not apply the task memory limit"],
  ] as const)("explains the %s reason", async (reason, text) => {
    fetchSettingsMock.mockResolvedValueOnce(
      response({ settings: { mode: "automatic" }, state: "unavailable", reason, kill_count: null }),
    );
    render(<TaskMemorySettings />);
    await screen.findByLabelText(LOCAL_LABEL);
    expect(screen.getByTestId(STATE_DESCRIPTION).textContent).toContain(text);
  });
});

describe("TaskMemorySettings — remote switch and failures", () => {
  it("warns while the remote draft differs and clears after saving", async () => {
    updateSettingsMock.mockResolvedValueOnce(
      response({ settings: { remote: true }, state: "off" }),
    );
    render(<TaskMemorySettings />);
    await screen.findByLabelText(REMOTE_LABEL);
    expect(screen.queryByTestId(REMOTE_WARNING)).toBeNull();

    fireEvent.click(remoteSwitch());

    expect(screen.getByTestId(REMOTE_WARNING).textContent).toBe(
      "Running sessions keep their current limit. This change applies to new sessions.",
    );
    expect(saveContributor?.isDirty).toBe(true);
    await act(async () => {
      const contributor = requireContributor();
      await contributor.save(contributor.revision);
    });

    expect(updateSettingsMock).toHaveBeenCalledWith({ remote: true });
    expect(screen.queryByTestId(REMOTE_WARNING)).toBeNull();
    expect(remoteSwitch().getAttribute(ARIA_PRESSED)).toBe("true");
    expect(localSwitch().getAttribute(ARIA_PRESSED)).toBe("false");
  });

  it("keeps the draft after a failed save and allows retry", async () => {
    fetchSettingsMock.mockResolvedValueOnce(
      response({ settings: { mode: "automatic" }, state: "active" }),
    );
    updateSettingsMock.mockRejectedValueOnce(new Error(SAVE_FAILED));
    updateSettingsMock.mockResolvedValueOnce(
      response({ settings: { mode: "custom", custom_gib: 8 }, state: "active" }),
    );
    render(<TaskMemorySettings />);
    await screen.findByLabelText(LOCAL_LABEL);
    const slider = screen.getByRole("slider");
    fireEvent.change(slider, { target: { value: "8" } });
    const contributor = requireContributor();

    await act(async () => {
      await expect(contributor.save(contributor.revision)).rejects.toThrow(SAVE_FAILED);
    });

    expect(screen.getByText("Failed to save task memory settings.")).toBeTruthy();
    expect(saveContributor?.isDirty).toBe(true);
    expect(screen.getByRole("slider")).toHaveProperty("value", "8");
    expect(screen.getByTestId(MODE_BADGE).textContent).toBe("Custom");

    await act(async () => {
      await contributor.save(contributor.revision);
    });

    expect(updateSettingsMock).toHaveBeenCalledTimes(2);
    expect(updateSettingsMock).toHaveBeenLastCalledWith({ mode: "custom", custom_gib: 8 });
    expect(screen.queryByText("Failed to save task memory settings.")).toBeNull();
    await waitFor(() => expect(saveContributor?.isDirty).toBe(false));
  });

  it("shows a retryable load error", async () => {
    fetchSettingsMock.mockRejectedValueOnce(new Error("offline"));
    render(<TaskMemorySettings />);
    expect(await screen.findByText("Task memory settings could not be loaded.")).toBeTruthy();

    fetchSettingsMock.mockResolvedValueOnce(response());
    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(await screen.findByLabelText(LOCAL_LABEL)).toBeTruthy();
  });
});

describe("TaskMemorySettings — pause, resume, and platform", () => {
  it("pauses and resumes immediately with only paused while keeping the draft", async () => {
    fetchSettingsMock.mockResolvedValueOnce(
      response({ settings: { mode: "automatic" }, state: "active", kill_count: 2 }),
    );
    updateSettingsMock.mockImplementation(async (payload: { paused?: boolean }) =>
      response({
        settings: { mode: "automatic" },
        state: payload.paused ? "paused" : "active",
        kill_count: 2,
      }),
    );
    render(<TaskMemorySettings />);
    await screen.findByLabelText(LOCAL_LABEL);
    fireEvent.change(screen.getByRole("slider"), { target: { value: "12" } });
    const contributor = requireContributor();
    expect(contributor.isDirty).toBe(true);

    fireEvent.click(screen.getByRole("button", { name: "Pause limit" }));
    await waitFor(() => expect(screen.getByTestId(STATE_BADGE).textContent).toBe("Paused"));

    expect(updateSettingsMock).toHaveBeenLastCalledWith({ paused: true });
    expect(screen.getByTestId(STATE_DESCRIPTION).textContent).toBe(
      "No limit until you resume or Kandev restarts.",
    );
    expect(screen.getByRole("slider")).toHaveProperty("value", "12");
    expect(screen.getByTestId(MODE_BADGE).textContent).toBe("Custom");
    expect(saveContributor?.isDirty).toBe(true);

    fireEvent.click(screen.getByRole("button", { name: "Resume" }));
    await waitFor(() =>
      expect(screen.getByTestId(STATE_BADGE).textContent).toBe("Active at 16.5 GB"),
    );

    expect(updateSettingsMock).toHaveBeenLastCalledWith({ paused: false });
    expect(screen.getByRole("slider")).toHaveProperty("value", "12");
    expect(saveContributor?.isDirty).toBe(true);
  });
});

describe("TaskMemorySettings — platform and permissions", () => {
  it("shows the lingering command and copies it", async () => {
    fetchSettingsMock.mockResolvedValueOnce(
      response({
        settings: { mode: "automatic" },
        state: "unavailable",
        reason: "linger_disabled",
        enable_command: "sudo loginctl enable-linger worker",
        kill_count: null,
      }),
    );
    render(<TaskMemorySettings />);
    await screen.findByLabelText(LOCAL_LABEL);

    expect(screen.getByTestId(STATE_BADGE).textContent).toBe("Unavailable");
    expect(screen.getByTestId(STATE_DESCRIPTION).textContent).toBe(
      "Linux must keep your user services running. Run this once:",
    );
    expect(screen.getByTestId("task-memory-enable-command").textContent).toBe(
      "sudo loginctl enable-linger worker",
    );
    fireEvent.click(screen.getByRole("button", { name: "Copy command" }));

    expect(copyToClipboardMock).toHaveBeenCalledWith("sudo loginctl enable-linger worker");
    expect(await screen.findByText("Command copied.")).toBeTruthy();
  });

  it("disables the local switch on unsupported platforms while remote still saves", async () => {
    fetchSettingsMock.mockResolvedValueOnce(
      response({
        settings: { mode: "off", remote: false },
        state: "unavailable",
        reason: "unsupported_platform",
        kill_count: null,
      }),
    );
    updateSettingsMock.mockResolvedValueOnce(
      response({
        settings: { mode: "off", remote: true },
        state: "unavailable",
        reason: "unsupported_platform",
        kill_count: null,
      }),
    );
    render(<TaskMemorySettings />);
    await screen.findByLabelText(LOCAL_LABEL);

    expect(localSwitch()).toHaveProperty("disabled", true);
    expect(localSwitch().getAttribute(ARIA_PRESSED)).toBe("false");
    expect(screen.getByTestId("task-memory-linux-only").textContent).toBe("Linux only");
    expect(screen.getByTestId("task-memory-local-row").textContent).toContain(
      "Not available when Kandev runs on macOS or Windows.",
    );
    expect(screen.queryByRole("slider")).toBeNull();
    expect(screen.queryByTestId("task-memory-status")).toBeNull();
    expect(remoteSwitch()).toHaveProperty("disabled", false);

    fireEvent.click(remoteSwitch());
    expect(screen.getByTestId(REMOTE_WARNING)).toBeTruthy();
    await act(async () => {
      const contributor = requireContributor();
      await contributor.save(contributor.revision);
    });

    expect(updateSettingsMock).toHaveBeenCalledWith({ remote: true });
    expect(screen.queryByTestId(REMOTE_WARNING)).toBeNull();
    expect(remoteSwitch().getAttribute(ARIA_PRESSED)).toBe("true");
  });

  it("keeps members read-only while showing the state", async () => {
    currentRole = "member";
    fetchSettingsMock.mockResolvedValueOnce(
      response({ settings: { mode: "automatic" }, state: "active" }),
    );
    render(<TaskMemorySettings />);
    await screen.findByLabelText(LOCAL_LABEL);

    expect(localSwitch()).toHaveProperty("disabled", true);
    expect(remoteSwitch()).toHaveProperty("disabled", true);
    expect(screen.getByRole("slider")).toHaveProperty("disabled", true);
    expect(screen.getByRole("button", { name: "Pause limit" })).toHaveProperty("disabled", true);
    expect(screen.getByText("Only administrators can change this setting.")).toBeTruthy();
    expect(screen.getByTestId(STATE_BADGE).textContent).toBe("Active");
    expect(saveContributor?.isDirty).toBe(false);
  });
});
