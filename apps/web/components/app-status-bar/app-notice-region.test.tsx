import { act, cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";

const reloadState = vi.hoisted(() => ({
  snapshot: {
    reloadRequired: false,
    source: null,
    ownerCount: 0,
    automaticReloadStarted: false,
  },
}));

vi.mock("@/lib/platform/backend-reload-coordinator", () => ({
  backendReloadCoordinator: {
    getSnapshot: () => reloadState.snapshot,
    subscribe: () => () => undefined,
  },
}));
vi.mock("@/hooks/domains/system/use-restart-capability", () => ({
  useRestartCapability: () => ({ status: "resolved", capability: { supported: true } }),
}));
vi.mock("@/hooks/domains/system/use-kandev-restart", () => ({
  useKandevRestart: () => ({
    phase: "restarting",
    errorMessage: null,
    isRestarting: true,
    start: vi.fn(),
    dismiss: vi.fn(),
  }),
}));
vi.mock("@/components/settings/system/restart-progress-dialog", () => ({
  RestartProgressDialog: () => <div data-testid="restart-progress-dialog" />,
}));

import { AppNoticeRegion } from "./app-notice-region";

const RUNTIME = "agent-runtime-alert";
const RELOAD = "backend-reload-required-alert";
const CONNECTION = "connection-lost-notice";

let store: ReturnType<typeof useAppStoreApi>;

function CaptureStore() {
  store = useAppStoreApi();
  return null;
}

function renderRegion() {
  render(
    <StateProvider initialState={{}}>
      <CaptureStore />
      <AppNoticeRegion />
    </StateProvider>,
  );
}

function stopRuntime() {
  act(() =>
    store.getState().setAgentRuntime({
      status: "unavailable",
      reason: "agentctl_exited",
      occurred_at: "2026-08-08T14:22:52Z",
    }),
  );
}

beforeEach(() => {
  reloadState.snapshot = { ...reloadState.snapshot, reloadRequired: false };
});
afterEach(cleanup);

describe("AppNoticeRegion", () => {
  // @covers AC-UI-APPLICATION-RECOVERY-NOTICES-001.3
  it("shows the most important notice and reveals the others on request", () => {
    reloadState.snapshot = { ...reloadState.snapshot, reloadRequired: true };
    renderRegion();
    act(() => store.getState().setConnectionIssueSeverity("lost"));
    expect(screen.getByTestId(RELOAD)).toBeTruthy();
    expect(screen.queryByTestId(CONNECTION)).toBeNull();

    stopRuntime();
    expect(screen.getByTestId(RUNTIME)).toBeTruthy();
    expect(screen.queryByTestId(RELOAD)).toBeNull();
    const toggle = screen.getByRole("button", { name: "+2 more" });
    expect(toggle.getAttribute("aria-expanded")).toBe("false");

    fireEvent.click(toggle);

    expect(screen.getByTestId(RELOAD)).toBeTruthy();
    expect(screen.getByTestId(CONNECTION)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Show less" })).toBeTruthy();
    const dialog = screen.getByTestId("restart-progress-dialog");

    act(() => store.getState().setConnectionIssueSeverity("none"));
    expect(screen.queryByTestId(CONNECTION)).toBeNull();
    expect(screen.getByTestId("restart-progress-dialog")).toBe(dialog);
  });

  // @covers AC-UI-WS-CONNECTIVITY-WARNING-001.9, AC-UI-WS-CONNECTIVITY-WARNING-001.10
  it("warns about a lost connection and claims a retry only while one is active", () => {
    renderRegion();
    act(() => store.getState().setConnectionIssueSeverity("unstable"));
    expect(screen.queryByTestId(CONNECTION)).toBeNull();

    act(() => {
      store.getState().setConnectionStatus("reconnecting");
      store.getState().setConnectionIssueSeverity("lost");
    });
    expect(screen.getByRole("status").textContent).toContain("What you see may be out of date.");
    expect(screen.getByRole("status").textContent).toContain("Reconnecting");

    act(() => store.getState().setConnectionStatus("error"));
    expect(screen.getByRole("status").textContent).not.toContain("Reconnecting");

    act(() => store.getState().setConnectionIssueSeverity("none"));
    expect(screen.queryByTestId(CONNECTION)).toBeNull();
  });
});
