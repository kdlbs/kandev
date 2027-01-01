import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { StateProvider, useAppStoreApi } from "@/components/state-provider";
import { CLEANUP_MEMBER_AUTH } from "@/components/settings/system/cleanup-test-fixtures";
import type { MaintenanceOperation, MaintenanceShrink } from "@/lib/types/system";

const maintenance = vi.hoisted(() => ({
  operations: [] as MaintenanceOperation[],
  shrink: null as MaintenanceShrink | null,
  error: false,
}));

vi.mock("@/hooks/domains/system/use-maintenance-progress", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/hooks/domains/system/use-maintenance-progress")>()),
  useMaintenanceProgress: () => ({
    operations: maintenance.error ? [] : maintenance.operations,
    shrink: maintenance.error ? null : maintenance.shrink,
    error: maintenance.error,
  }),
}));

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

function renderRegion(auth?: typeof CLEANUP_MEMBER_AUTH) {
  render(
    <StateProvider initialState={auth ? { auth } : {}}>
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
  maintenance.operations = [];
  maintenance.shrink = null;
  maintenance.error = false;
  window.localStorage.clear();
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

const DELIVERY = "maintenance-progress-notice-delivery_cleanup";

function maintenanceOperation(
  kind: string,
  state: MaintenanceOperation["state"],
  values: Partial<MaintenanceOperation> = {},
): MaintenanceOperation {
  return {
    kind,
    state,
    started_at: state === "idle" ? null : "2026-12-30T12:46:20Z",
    processed: 0,
    remaining: null,
    percent: null,
    estimated_seconds_remaining: null,
    ...values,
  };
}

const MEASURED = {
  processed: 561_612,
  remaining: 775_000,
  percent: 42,
  estimated_seconds_remaining: 240,
};

describe("AppNoticeRegion maintenance progress", () => {
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1
  it("shows no notice while the operation is still checking", () => {
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "checking")];
    renderRegion();
    expect(screen.queryByTestId(DELIVERY)).toBeNull();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.1
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2
  it("names the operation and omits the numbers while the remaining work is unknown", () => {
    maintenance.operations = [
      maintenanceOperation("delivery_cleanup", "running", { processed: 5 }),
    ];
    renderRegion();
    const notice = screen.getByTestId(DELIVERY);
    expect(notice.textContent).toContain("Cleaning up the database");
    expect(notice.textContent).toContain("Kandev may use more CPU until this finishes.");
    expect(notice.textContent).not.toContain("%");
    expect(within(notice).queryByRole("progressbar", { hidden: true })).toBeNull();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.2
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.7
  it("shows the percentage and time left outside the live text", () => {
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "running", MEASURED)];
    renderRegion();
    const notice = screen.getByTestId(DELIVERY);
    const summary = within(notice).getByText("42%, about 4 min left");
    expect(summary.closest('[aria-hidden="true"]')).not.toBeNull();
    expect(
      within(notice).getByRole("progressbar", { hidden: true }).getAttribute("aria-valuenow"),
    ).toBe("42");
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8
  it("keeps the lost connection first and the progress notice behind the more control", () => {
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "running", MEASURED)];
    renderRegion();
    act(() => store.getState().setConnectionIssueSeverity("lost"));
    expect(screen.getByTestId(CONNECTION)).toBeTruthy();
    expect(screen.queryByTestId(DELIVERY)).toBeNull();

    fireEvent.click(screen.getByRole("button", { name: "+1 more" }));
    expect(screen.getByTestId(DELIVERY)).toBeTruthy();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.8
  it("uses general copy for an operation the page has no text for", () => {
    maintenance.operations = [maintenanceOperation("future_operation", "running", MEASURED)];
    renderRegion();
    const notice = screen.getByTestId("maintenance-progress-notice-future_operation");
    expect(notice.textContent).toContain("Database maintenance");
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.4
  it("closes one notice for this browser until the next run", () => {
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "running", MEASURED)];
    renderRegion();
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(screen.queryByTestId(DELIVERY)).toBeNull();

    cleanup();
    renderRegion();
    expect(screen.queryByTestId(DELIVERY)).toBeNull();

    cleanup();
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "idle")];
    renderRegion();
    cleanup();
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "running", MEASURED)];
    renderRegion();
    expect(screen.getByTestId(DELIVERY)).toBeTruthy();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-001.6
  it("hides every maintenance notice when the status cannot be read", () => {
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "running", MEASURED)];
    maintenance.error = true;
    renderRegion();
    expect(screen.queryByTestId(DELIVERY)).toBeNull();
  });
});

const SHRINK = "shrink-suggestion-notice";
const FINISHED = {
  finished_at: "2026-12-30T12:46:20Z",
  reusable_bytes: 5_476_083_712,
  database_bytes: 21_474_836_480,
};

describe("AppNoticeRegion shrink suggestion", () => {
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
  it("tells an administrator how much space a shrink would return", () => {
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "idle")];
    maintenance.shrink = FINISHED;
    renderRegion();
    const notice = screen.getByTestId(SHRINK);
    expect(notice.textContent).toContain("Database cleanup finished");
    expect(notice.textContent).toContain("5.1 GB of the file is now unused.");
    expect(notice.textContent).not.toContain("Shrinking is optional");
    expect(within(notice).getByRole("link", { name: "Shrink database" })).toBeTruthy();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
  it("shows no suggestion to members", () => {
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "idle")];
    maintenance.shrink = FINISHED;
    renderRegion(CLEANUP_MEMBER_AUTH);
    expect(screen.queryByTestId(SHRINK)).toBeNull();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.4
  it("waits while an operation runs and closes for this run only", () => {
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "running", MEASURED)];
    maintenance.shrink = FINISHED;
    renderRegion();
    expect(screen.queryByTestId(SHRINK)).toBeNull();

    cleanup();
    maintenance.operations = [maintenanceOperation("delivery_cleanup", "idle")];
    renderRegion();
    fireEvent.click(within(screen.getByTestId(SHRINK)).getByRole("button", { name: "Close" }));
    expect(screen.queryByTestId(SHRINK)).toBeNull();

    cleanup();
    renderRegion();
    expect(screen.queryByTestId(SHRINK)).toBeNull();

    cleanup();
    maintenance.shrink = { ...FINISHED, finished_at: "2026-12-30T14:00:00Z" };
    renderRegion();
    expect(screen.getByTestId(SHRINK)).toBeTruthy();
  });
});
