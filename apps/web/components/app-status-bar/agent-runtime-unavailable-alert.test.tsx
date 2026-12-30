import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import type { RestartCapabilityState } from "@/hooks/domains/system/use-restart-capability";
import type { KandevRestartController } from "@/hooks/domains/system/use-kandev-restart";
import type { AgentRuntimeRecoveryError } from "@/hooks/domains/system/use-agent-runtime-recovery";
import { AgentRuntimeUnavailableAlert } from "./agent-runtime-unavailable-alert";

const RESTART_BUTTON_LABEL = "Restart Kandev";

const restartCapability = vi.hoisted(() => ({
  value: {
    status: "resolved",
    capability: { supported: true, mode: "supervisor", adapter: "supervisor" },
  } as RestartCapabilityState,
}));
const restartController = vi.hoisted(() => ({
  value: {
    phase: "idle",
    errorMessage: null,
    isRestarting: false,
    start: vi.fn(),
    dismiss: vi.fn(),
  } as KandevRestartController,
}));
const runtimeRecovery = vi.hoisted(() => ({
  value: {
    canRetry: false,
    error: null as AgentRuntimeRecoveryError | null,
    isAdmin: true,
    isRecovering: false,
    isRetrying: false,
    retry: vi.fn(),
  },
}));

vi.mock("@/hooks/domains/system/use-restart-capability", () => ({
  useRestartCapability: () => restartCapability.value,
}));

vi.mock("@/hooks/domains/system/use-kandev-restart", () => ({
  useKandevRestart: () => restartController.value,
}));

vi.mock("@/hooks/domains/system/use-agent-runtime-recovery", () => ({
  useAgentRuntimeRecovery: () => runtimeRecovery.value,
}));

vi.mock("@/components/settings/system/restart-progress-dialog", () => ({
  RestartProgressDialog: ({ phase }: { phase: string }) =>
    phase === "idle" ? null : <div data-testid="restart-progress-dialog" data-phase={phase} />,
}));

function RuntimeStateControls() {
  const store = useAppStoreApi();
  return (
    <>
      <button
        type="button"
        data-testid="runtime-recover"
        onClick={() => store.getState().setAgentRuntime({ status: "available" })}
      />
      <button
        type="button"
        data-testid="connection-recover"
        onClick={() => {
          store.getState().setConnectionStatus("connected");
          store.getState().setConnectionIssueSeverity("none");
        }}
      />
    </>
  );
}

function renderAlert() {
  return render(
    <StateProvider
      initialState={{
        agentRuntime: {
          status: "unavailable",
          reason: "agentctl_exited",
          occurred_at: "2026-08-08T14:22:52Z",
        },
      }}
    >
      <AgentRuntimeUnavailableAlert />
      <div data-testid="retained-route-content">Last known task</div>
      <RuntimeStateControls />
    </StateProvider>,
  );
}

beforeEach(() => {
  restartCapability.value = {
    status: "resolved",
    capability: { supported: true, mode: "supervisor", adapter: "supervisor" },
  };
  restartController.value = {
    phase: "idle",
    errorMessage: null,
    isRestarting: false,
    start: vi.fn(),
    dismiss: vi.fn(),
  };
  runtimeRecovery.value = {
    canRetry: false,
    error: null,
    isAdmin: true,
    isRecovering: false,
    isRetrying: false,
    retry: vi.fn(),
  };
});

afterEach(cleanup);

describe("AgentRuntimeUnavailableAlert", () => {
  it("renders one persistent alert with the supported restart flow", () => {
    renderAlert();

    expect(screen.getAllByRole("alert")).toHaveLength(1);
    expect(screen.getByText("Agents are stopped")).toBeTruthy();
    expect(screen.getByText(/your work is saved/i)).toBeTruthy();
    expect(screen.getByRole("button", { name: RESTART_BUTTON_LABEL })).toBeTruthy();
    expect(screen.getByTestId("retained-route-content")).toBeTruthy();

    fireEvent.click(screen.getByRole("button", { name: RESTART_BUTTON_LABEL }));

    expect(restartController.value.start).toHaveBeenCalledOnce();
  });

  it("uses manual guidance when capability lookup is unavailable", () => {
    restartCapability.value = { status: "unavailable", capability: null };
    renderAlert();

    expect(screen.queryByRole("button", { name: RESTART_BUTTON_LABEL })).toBeNull();
    expect(screen.getByText(/terminal or service manager/i)).toBeTruthy();
  });

  it("keeps the alert through connection changes and restart errors", () => {
    restartController.value = {
      phase: "error",
      errorMessage: "restart request failed",
      isRestarting: false,
      start: vi.fn(),
      dismiss: vi.fn(),
    };
    renderAlert();

    fireEvent.click(screen.getByTestId("connection-recover"));
    expect(screen.getByRole("alert")).toBeTruthy();

    fireEvent.click(screen.getByTestId("runtime-recover"));
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it.each([
    ["failed", true, "Agents did not restart", /try again, or restart kandev\.$/i],
    ["failed", false, "Agents did not restart", /from your terminal or service manager/i],
    ["stale", true, "Agents are stopped", /status changed/i],
  ] as const)(
    "explains a %s retry when restart support is %s",
    (error, supported, title, guidance) => {
      runtimeRecovery.value.canRetry = true;
      runtimeRecovery.value.error = error;
      if (!supported) restartCapability.value = { status: "unavailable", capability: null };
      renderAlert();

      expect(screen.getByText(title)).toBeTruthy();
      expect(screen.getByText(guidance)).toBeTruthy();
      expect(screen.getByRole("button", { name: "Retry" })).toBeTruthy();
    },
  );

  it("offers administrator retry and keeps restart as the secondary fallback", () => {
    runtimeRecovery.value.canRetry = true;
    renderAlert();

    fireEvent.click(screen.getByRole("button", { name: "Retry" }));
    expect(runtimeRecovery.value.retry).toHaveBeenCalledOnce();
    expect(screen.getByRole("button", { name: RESTART_BUTTON_LABEL })).toBeTruthy();
  });

  it("shows recovery progress as a polite status without mutation controls", () => {
    runtimeRecovery.value.isRecovering = true;
    render(
      <StateProvider
        initialState={{
          agentRuntime: {
            status: "recovering",
            boot_id: "boot-1",
            runtime_epoch: 5,
            revision: 8,
          },
        }}
      >
        <AgentRuntimeUnavailableAlert />
      </StateProvider>,
    );

    const status = screen.getByRole("status");
    expect(status.getAttribute("aria-live")).toBe("polite");
    expect(status.textContent).toContain("Restarting agents");
    expect(screen.getByTestId("agent-runtime-alert").querySelector("button")).toBeNull();
  });

  it("shows administrator guidance without mutation controls to members", () => {
    runtimeRecovery.value.isAdmin = false;
    renderAlert();

    expect(screen.getByText(/workspace admin/i)).toBeTruthy();
    expect(screen.getByTestId("agent-runtime-alert").querySelector("button")).toBeNull();
  });
});
