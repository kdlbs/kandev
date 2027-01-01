import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { CleanupStorageStatus } from "@/lib/types/database-cleanup";
import {
  CleanupTestProviders,
  cleanupController,
  cleanupStats,
  cleanupStatus,
  readyCleanupStatus,
} from "./cleanup-test-fixtures";
import { DatabaseCleanupView } from "./database-cleanup";

const GIB = 1024 ** 3;
const ID = {
  review: "database-cleanup-review",
  dialog: "cleanup-review-dialog",
  backup: "cleanup-review-backup",
  blocked: "cleanup-review-backup-blocked",
  shrinkWarning: "cleanup-review-shrink-warning",
  destination: "cleanup-review-backup-destination",
  skipAck: "cleanup-review-skip-ack",
  shrink: "cleanup-review-shrink",
  confirm: "cleanup-review-confirm",
  spaceBackup: "cleanup-review-space-backup",
  spaceShrink: "cleanup-review-space-shrink",
  warning: "cleanup-review-warning",
};

function renderView(overrides: Partial<CleanupStorageStatus> = {}) {
  const status = readyCleanupStatus({
    storage: {
      ...cleanupStatus().storage,
      backup_directory: "/data/backups",
      free_bytes: 8 * GIB,
      backup_requirement_bytes: 3 * GIB,
      shrink_requirement_bytes: 5 * GIB,
      ...overrides,
    } as CleanupStorageStatus,
  });
  const controller = cleanupController({ status });
  const stats = cleanupStats();
  render(
    <CleanupTestProviders>
      <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
    </CleanupTestProviders>,
  );
  fireEvent.click(screen.getByTestId(ID.review));
  const dialog = within(screen.getByTestId(ID.dialog));
  return { controller, dialog };
}

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState({}, "", "/settings/system/data-storage?tab=database");
});

afterEach(() => {
  cleanup();
  window.localStorage.clear();
  window.history.replaceState({}, "", "/");
});

describe("review capacity when a backup is selected", () => {
  it("shows destination, space needs and backup recovery", async () => {
    const { controller, dialog } = renderView();
    expect(dialog.getByTestId(ID.backup).getAttribute("aria-checked")).toBe("true");
    expect(dialog.getByTestId(ID.destination).textContent).toContain("/data/backups");
    expect(dialog.getByTestId(ID.spaceBackup).textContent).toBe("Needs 3.0 GB, 8.0 GB free");
    expect(dialog.getByTestId(ID.spaceShrink).textContent).toBe("Needs 5.0 GB, 5.0 GB left");
    expect(dialog.getByTestId(ID.warning).textContent).toContain(
      "Recovery: restore the verified backup from Backups",
    );
    expect(dialog.getByTestId(ID.warning).textContent).toContain(
      "Restoring a backup replaces the whole database",
    );
    fireEvent.click(dialog.getByTestId(ID.shrink));
    expect(dialog.queryByTestId(ID.shrinkWarning)).toBeNull();
    fireEvent.click(dialog.getByTestId(ID.confirm));
    await waitFor(() => expect(controller.run).toHaveBeenCalledTimes(1));
    expect(vi.mocked(controller.run).mock.calls[0][0]).toMatchObject({
      backup_choice: "backup",
      shrink: true,
    });
  });

  it("blocks an insufficient backup until the user skips it explicitly", () => {
    const { controller, dialog } = renderView({
      free_bytes: 1 * GIB,
      backup_requirement_bytes: 3 * GIB,
      shrink_requirement_bytes: 5 * GIB,
    });
    const confirm = dialog.getByTestId(ID.confirm) as HTMLButtonElement;
    expect(dialog.getByTestId(ID.blocked).textContent).toContain("Not enough free space");
    expect(confirm.disabled).toBe(true);
    fireEvent.click(dialog.getByTestId(ID.backup));
    expect(dialog.queryByTestId(ID.spaceBackup)).toBeNull();
    expect(dialog.queryByTestId(ID.blocked)).toBeNull();
    expect(confirm.disabled).toBe(true);
    fireEvent.click(dialog.getByTestId(ID.skipAck));
    expect(confirm.disabled).toBe(false);
    fireEvent.click(dialog.getByTestId(ID.shrink));
    expect(dialog.getByTestId(ID.shrinkWarning).textContent).toBe(
      "Not enough free space to shrink.",
    );
    fireEvent.click(confirm);
    expect(controller.run).toHaveBeenCalledWith(
      expect.objectContaining({ backup_choice: "skip", shrink: true }),
    );
  });
});

describe("review capacity when backup and shrink do not both fit", () => {
  it("warns that shrink will not fit after the backup without blocking the run", () => {
    const { dialog } = renderView({ free_bytes: 6 * GIB });
    expect(dialog.queryByTestId(ID.shrinkWarning)).toBeNull();
    fireEvent.click(dialog.getByTestId(ID.shrink));
    expect(dialog.getByTestId(ID.spaceShrink).textContent).toBe("Needs 5.0 GB, 3.0 GB left");
    expect(dialog.getByTestId(ID.shrinkWarning).textContent).toContain("after the backup");
    expect((dialog.getByTestId(ID.confirm) as HTMLButtonElement).disabled).toBe(false);
  });
});

describe("review capacity when backup is skipped or unknown", () => {
  it("switches to skipped choice, no-backup recovery and acknowledgement", () => {
    const { controller, dialog } = renderView();
    fireEvent.click(dialog.getByTestId(ID.backup));
    expect(dialog.queryByTestId(ID.destination)).toBeNull();
    expect(dialog.queryByTestId(ID.spaceBackup)).toBeNull();
    expect(dialog.getByTestId(ID.warning).textContent).toContain("no new backup will be created");
    const confirm = dialog.getByTestId(ID.confirm) as HTMLButtonElement;
    expect(confirm.disabled).toBe(true);
    fireEvent.click(dialog.getByTestId(ID.skipAck));
    expect(confirm.disabled).toBe(false);
    fireEvent.click(confirm);
    expect(controller.run).toHaveBeenCalledWith(
      expect.objectContaining({ backup_choice: "skip", shrink: false }),
    );
  });

  it("states unknown destination and capacity explicitly", () => {
    const { dialog } = renderView({
      backup_directory: undefined,
      database: { ...cleanupStats().database!, backup_directory: "" },
      free_bytes: undefined,
      backup_requirement_bytes: undefined,
      shrink_requirement_bytes: undefined,
    });
    expect(dialog.getByTestId(ID.destination).textContent).toContain("unknown");
    expect(dialog.getByTestId(ID.spaceBackup).textContent).toBe("Space is checked when it runs");
    expect(dialog.getByTestId(ID.spaceBackup).textContent).not.toMatch(/\d+ GB/);
    fireEvent.click(dialog.getByTestId(ID.shrink));
    expect(dialog.getByTestId(ID.spaceShrink).textContent).toBe("Space is checked when it runs");
    expect((dialog.getByTestId(ID.confirm) as HTMLButtonElement).disabled).toBe(false);
  });
});
