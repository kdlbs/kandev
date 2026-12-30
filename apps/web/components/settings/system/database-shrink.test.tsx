import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useAppStoreApi } from "@/components/state-provider";
import type { CleanupStorageStatus } from "@/lib/types/database-cleanup";
import type { MaintenanceOperation, MaintenanceShrink, SystemJob } from "@/lib/types/system";
import { formatBytes } from "@/lib/utils/format-bytes";
import {
  CLEANUP_ADMIN_AUTH,
  CLEANUP_MEMBER_AUTH,
  CleanupTestProviders,
} from "./cleanup-test-fixtures";
import { MaintenanceProgressSection } from "./maintenance-progress-section";

const vacuum = vi.hoisted(() => ({ start: vi.fn() }));
const maintenance = vi.hoisted(() => ({
  value: {
    operations: [] as MaintenanceOperation[],
    shrink: null as MaintenanceShrink | null,
    error: false,
  },
}));

vi.mock("@/hooks/domains/system/use-maintenance-progress", () => ({
  useMaintenanceProgress: () => maintenance.value,
}));

vi.mock("@/lib/api/domains/system-api", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/api/domains/system-api")>()),
  vacuumDatabase: () => vacuum.start(),
}));

const GIB = 1024 ** 3;
const SHRINK_BUTTON = "Shrink database";
const DIALOG_TEXT =
  "Kandev cannot save changes until this finishes, and you cannot cancel it. Run it when no agents are working.";

let store: ReturnType<typeof useAppStoreApi>;

function CaptureStore() {
  store = useAppStoreApi();
  return null;
}

function storage(overrides: Partial<CleanupStorageStatus> = {}): CleanupStorageStatus {
  return {
    driver: "sqlite",
    sources: [{ key: "database", status: "measured", size_bytes: 20 * GIB }],
    logical_only: false,
    reusable_bytes: Math.round(5.1 * GIB),
    free_bytes: 50 * GIB,
    shrink_requirement_bytes: 25 * GIB,
    ...overrides,
  };
}

function shrinkTree(
  current: CleanupStorageStatus,
  onRefreshed: () => void,
  auth: typeof CLEANUP_ADMIN_AUTH | typeof CLEANUP_MEMBER_AUTH = CLEANUP_ADMIN_AUTH,
) {
  return (
    <CleanupTestProviders auth={auth}>
      <CaptureStore />
      <MaintenanceProgressSection storage={current} onRefreshed={onRefreshed} />
    </CleanupTestProviders>
  );
}

function renderShrink(
  options: {
    storage?: CleanupStorageStatus;
    auth?: typeof CLEANUP_ADMIN_AUTH | typeof CLEANUP_MEMBER_AUTH;
  } = {},
) {
  const onRefreshed = vi.fn();
  const view = render(shrinkTree(options.storage ?? storage(), onRefreshed, options.auth));
  return {
    onRefreshed,
    update: (next: CleanupStorageStatus) =>
      view.rerender(shrinkTree(next, onRefreshed, options.auth)),
  };
}

const idleCleanup: MaintenanceOperation = {
  kind: "delivery_cleanup",
  state: "idle",
  started_at: null,
  processed: 0,
  remaining: null,
  percent: null,
  estimated_seconds_remaining: null,
};

function job(state: SystemJob["state"]): SystemJob {
  return { id: "job-1", kind: "vacuum", state, started_at: "2026-12-30T12:46:20Z" };
}

function openDialog() {
  fireEvent.click(screen.getByRole("button", { name: SHRINK_BUTTON }));
  return screen.getByRole("alertdialog");
}

beforeEach(() => {
  vacuum.start.mockReset();
  maintenance.value = { operations: [], shrink: null, error: false };
});
afterEach(cleanup);

describe("MaintenanceProgressSection shrink confirmation", () => {
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2
  it("offers the shrink to administrators when both limits are met", () => {
    renderShrink();
    const block = screen.getByRole("button", { name: SHRINK_BUTTON });
    expect(block.closest("[data-testid]")?.textContent).toContain(
      `${formatBytes(Math.round(5.1 * GIB))} of the database file is unused.`,
    );
    expect(block.closest("[data-testid]")?.textContent).toContain(
      "Kandev reuses this space. Shrink the file to give it back to your disk.",
    );
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2
  it("offers the shrink from the finished run while the storage status is older", () => {
    maintenance.value = {
      operations: [idleCleanup],
      shrink: {
        finished_at: "2026-12-30T12:46:20Z",
        reusable_bytes: Math.round(5.1 * GIB),
        database_bytes: 20 * GIB,
      },
      error: false,
    };
    renderShrink({ storage: storage({ reusable_bytes: 0 }) });
    expect(screen.getByRole("button", { name: SHRINK_BUTTON })).toBeTruthy();
    expect(
      screen.getByText("Cleanup finished. 5.1 GB of the database file is unused."),
    ).toBeTruthy();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
  it("shows nothing to members, to PostgreSQL, or below a limit", () => {
    renderShrink({ auth: CLEANUP_MEMBER_AUTH });
    expect(screen.queryByRole("button", { name: SHRINK_BUTTON })).toBeNull();
    cleanup();

    renderShrink({ storage: storage({ driver: "postgres" }) });
    expect(screen.queryByRole("button", { name: SHRINK_BUTTON })).toBeNull();
    cleanup();

    renderShrink({ storage: storage({ reusable_bytes: 4 * GIB }) });
    expect(screen.queryByRole("button", { name: SHRINK_BUTTON })).toBeNull();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2
  it("states the write block before anything starts and starts nothing on cancel", () => {
    renderShrink();
    const dialog = openDialog();
    expect(dialog.textContent).toContain(DIALOG_TEXT);
    fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
    expect(screen.queryByRole("alertdialog")).toBeNull();
    expect(vacuum.start).not.toHaveBeenCalled();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.3
  it("disables the action with a reason when free space is short or unknown", () => {
    renderShrink({ storage: storage({ free_bytes: 10 * GIB }) });
    const short = screen.getByRole("button", { name: SHRINK_BUTTON }) as HTMLButtonElement;
    expect(short.disabled).toBe(true);
    expect(screen.getByText(/Not enough free disk space/)).toBeTruthy();
    cleanup();

    renderShrink({ storage: storage({ free_bytes: undefined }) });
    const unknown = screen.getByRole("button", { name: SHRINK_BUTTON }) as HTMLButtonElement;
    expect(unknown.disabled).toBe(true);
    expect(screen.getByText(/Free disk space is unknown/)).toBeTruthy();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.2
  it("starts one vacuum job on confirmation and refreshes once it succeeds", async () => {
    vacuum.start.mockResolvedValue({ job_id: "job-1" });
    const { onRefreshed } = renderShrink();
    const dialog = openDialog();
    fireEvent.click(within(dialog).getByRole("button", { name: SHRINK_BUTTON }));

    await waitFor(() => expect(vacuum.start).toHaveBeenCalledTimes(1));
    act(() => store.getState().upsertSystemJob(job("running")));
    await waitFor(() =>
      expect(screen.getByTestId("database-shrink-job").getAttribute("data-state")).toBe("running"),
    );
    expect(onRefreshed).not.toHaveBeenCalled();

    act(() => store.getState().upsertSystemJob(job("succeeded")));
    await waitFor(() => expect(onRefreshed).toHaveBeenCalledTimes(1));
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.3
  it("keeps the data and offers a retry when the shrink does not start", async () => {
    vacuum.start
      .mockRejectedValueOnce(new Error("busy"))
      .mockResolvedValueOnce({ job_id: "job-2" });
    renderShrink();
    let dialog = openDialog();
    fireEvent.click(within(dialog).getByRole("button", { name: SHRINK_BUTTON }));

    expect(
      await screen.findByText("The shrink did not start. Your data is unchanged. Try again."),
    ).toBeTruthy();
    dialog = openDialog();
    fireEvent.click(within(dialog).getByRole("button", { name: SHRINK_BUTTON }));
    await waitFor(() => expect(vacuum.start).toHaveBeenCalledTimes(2));
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.3
  it("reports a failed job and keeps the action available for a retry", async () => {
    vacuum.start.mockResolvedValue({ job_id: "job-1" });
    renderShrink();
    const dialog = openDialog();
    fireEvent.click(within(dialog).getByRole("button", { name: SHRINK_BUTTON }));
    await waitFor(() => expect(vacuum.start).toHaveBeenCalledTimes(1));

    act(() => store.getState().upsertSystemJob(job("failed")));
    expect(
      await screen.findByText("The shrink failed. Your data is unchanged. Try again."),
    ).toBeTruthy();
    expect(
      (screen.getByRole("button", { name: SHRINK_BUTTON }) as HTMLButtonElement).disabled,
    ).toBe(false);
  });
});

describe("MaintenanceProgressSection shrink dialog focus and running job", () => {
  it("moves focus to the cancel action when the confirmation opens", async () => {
    renderShrink();
    const dialog = openDialog();
    const cancel = within(dialog).getByRole("button", { name: "Cancel" });
    await waitFor(() => expect(document.activeElement).toBe(cancel));
  });

  it("disables the shrink action while the started job has not finished", async () => {
    vacuum.start.mockResolvedValue({ job_id: "job-1" });
    renderShrink();
    const dialog = openDialog();
    fireEvent.click(within(dialog).getByRole("button", { name: SHRINK_BUTTON }));
    await waitFor(() => expect(vacuum.start).toHaveBeenCalledTimes(1));

    const action = () => screen.getByRole("button", { name: SHRINK_BUTTON }) as HTMLButtonElement;
    act(() => store.getState().upsertSystemJob(job("running")));
    await waitFor(() => expect(action().disabled).toBe(true));
  });
});

describe("MaintenanceProgressSection shrink suggestion", () => {
  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
  it("replaces the state line of the only idle operation", () => {
    maintenance.value = {
      operations: [idleCleanup],
      shrink: { finished_at: "2026-12-30T12:46:20Z", reusable_bytes: 1, database_bytes: 2 },
      error: false,
    };
    renderShrink();
    const section = screen.getByTestId("maintenance-progress-section");
    expect(section.textContent).not.toContain("Up to date");
    expect(within(section).getByTestId("database-shrink").textContent).toContain(
      "Cleanup finished.",
    );
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.1
  it("keeps the up-to-date line when another operation is listed", () => {
    maintenance.value = {
      operations: [idleCleanup, { ...idleCleanup, kind: "other" }],
      shrink: null,
      error: false,
    };
    renderShrink();
    const section = screen.getByTestId("maintenance-progress-section");
    expect(section.textContent).toContain("Up to date");
    expect(within(section).getByTestId("database-shrink")).toBeTruthy();
  });

  // @covers AC-SYSTEM-PAGE-DATABASE-MAINTENANCE-PROGRESS-002.4
  it("keeps the success status after the limits stop being met", async () => {
    vacuum.start.mockResolvedValue({ job_id: "job-1" });
    const { update } = renderShrink();
    const dialog = openDialog();
    fireEvent.click(within(dialog).getByRole("button", { name: SHRINK_BUTTON }));
    await waitFor(() => expect(vacuum.start).toHaveBeenCalledTimes(1));

    act(() => store.getState().upsertSystemJob(job("succeeded")));
    update(storage({ reusable_bytes: 0 }));
    expect(await screen.findByText("Shrink finished")).toBeTruthy();
    expect(screen.getByTestId("database-shrink-job").getAttribute("data-state")).toBe("succeeded");
    expect(screen.queryByRole("button", { name: SHRINK_BUTTON })).toBeNull();
  });
});
