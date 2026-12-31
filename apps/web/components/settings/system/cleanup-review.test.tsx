import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ApiError } from "@/lib/api/client";
import type { DatabaseCleanupController } from "@/hooks/domains/system/use-database-cleanup";
import type { CleanupRunView } from "@/lib/types/database-cleanup";
import {
  CLEANUP_MEMBER_AUTH,
  CleanupTestProviders,
  cleanupCategoryEstimate,
  cleanupController,
  cleanupStats,
  cleanupStatus,
  readyCleanupOperation,
  readyCleanupStatus,
  terminalRun,
} from "./cleanup-test-fixtures";
import { DatabaseCleanupView } from "./database-cleanup";
import { CleanupReview } from "./cleanup-review";

function renderInteractive(initial: Partial<DatabaseCleanupController> = {}) {
  const controller = cleanupController(initial);
  const stats = cleanupStats();
  const view = () => (
    <CleanupTestProviders>
      <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
    </CleanupTestProviders>
  );
  const result = render(view());
  return {
    ...result,
    controller,
    stats,
    rerenderView: () => result.rerender(view()),
  };
}

const CHECKED_ATTR = "aria-checked";
const SHRINK_FAILED = "shrink_failed";
const RETRY_SHRINK = "cleanup-run-retry-shrink";
const RETRY_ANALYSIS = "cleanup-run-retry-analysis";
const RUN_PANEL = "database-cleanup-run";
const SCHEDULE_STATE = "database-cleanup-schedule-state";
const TOOL_PAYLOAD_RULE = "cleanup-schedule-rule-legacy-tool-payload-retention";

function failedShrinkRun(overrides: Partial<CleanupRunView> = {}): CleanupRunView {
  return terminalRun({
    state: "partial",
    phase: SHRINK_FAILED,
    error: SHRINK_FAILED,
    cleanup: {
      state: "succeeded",
      applied_rows: 20,
      removed_bytes: 1792 * 1024 ** 2,
      pages_committed: 4,
    },
    shrink: {
      state: "failed",
      requested: true,
      error: "insufficient_space",
      size_before: 2 * 1024 ** 3,
      size_after: 2 * 1024 ** 3,
    },
    ...overrides,
  });
}

const ID = {
  review: "database-cleanup-review",
  analyze: "database-cleanup-analyze",
  options: "database-cleanup-options-toggle",
  phase: "cleanup-run-phase",
  reviewDialog: "cleanup-review-dialog",
  reviewBackup: "cleanup-review-backup",
  reviewShrink: "cleanup-review-shrink",
  reviewConfirm: "cleanup-review-confirm",
  scheduleOpen: "cleanup-schedule-open",
  scheduleDialog: "cleanup-schedule-editor-dialog",
  scheduleEnabled: "cleanup-schedule-enabled",
  scheduleSave: "cleanup-schedule-save",
  scheduleSkip: "cleanup-schedule-skip",
  scheduleBackup: "cleanup-schedule-backup",
  scheduleError: "cleanup-schedule-error",
  schedulePreserved: "cleanup-schedule-preserved",
  scheduleReview: "cleanup-schedule-review-preserved",
  schedulePaused: "cleanup-schedule-paused",
};

function expectDisabled(testId: string, expected = true) {
  const element = screen.getByTestId(testId) as HTMLButtonElement;
  expect(element.disabled).toBe(expected);
}

function legacyRules() {
  return [
    {
      id: "legacy-tool-payload-retention",
      source: "tool_payload_retention",
      scope: "inactive" as const,
      age: { value: 2, unit: "weeks" as const },
      categories: [
        { id: "tool_payloads" as const, enabled: true, age: { value: 2, unit: "weeks" as const } },
        {
          id: "historical_diffs" as const,
          enabled: true,
          age: { value: 2, unit: "weeks" as const },
        },
      ],
      enabled: true,
      backup_choice: "backup",
      preparation_state: "ready",
      policy_revision: 3,
      approved_revision: 3,
      next_due_at: "2026-12-20T10:00:00Z",
      last_outcome: "due",
    },
    {
      id: "legacy-archived-data-retention",
      source: "archived_data_retention",
      scope: "finished_or_archived" as const,
      age: { value: 14, unit: "days" as const },
      categories: [
        { id: "cleanup_jobs" as const, enabled: true, age: { value: 7, unit: "days" as const } },
        { id: "tool_payloads" as const, enabled: true, age: { value: 14, unit: "days" as const } },
      ],
      enabled: true,
      backup_choice: "skip",
      preparation_state: "ready",
      policy_revision: 1,
      approved_revision: 1,
      next_due_at: "2026-12-21T11:00:00Z",
      last_outcome: "due",
    },
  ];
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

/** A wider-scope review with one type that has nothing to remove. */
function renderWideScopeReview() {
  render(
    <CleanupReview
      open
      onOpenChange={vi.fn()}
      draft={{
        scope: "inactive",
        age: { value: 30, unit: "days" },
        categories: [
          { id: "tool_payloads", enabled: true },
          { id: "cleanup_jobs", enabled: true },
        ],
      }}
      outcome={{
        kind: "ready",
        fresh: true,
        previewId: "preview-wide",
        selectedBytes: 1024,
        totalRows: 1,
        estimates: {
          tool_payloads: {
            id: "tool_payloads",
            enabled: true,
            age: { value: 30, unit: "days" },
            cutoff: "2026-11-18T12:00:00Z",
            rows: 1,
            logical_removal_bytes: 1024,
            allocated_bytes: 1024,
            external_storage_bytes: 0,
            disk_savings_known: false,
            available: true,
            complete: true,
          },
          cleanup_jobs: cleanupCategoryEstimate({
            id: "cleanup_jobs",
            rows: 0,
            logical_removal_bytes: 0,
          }),
        },
        consumed: false,
        expired: false,
        checked: 1,
      }}
      pending={false}
      errorText={null}
      onConfirm={vi.fn().mockResolvedValue(undefined)}
    />,
  );
}

describe("confirm one time", () => {
  it("discloses losses, protected usage and choices, then confirms once and returns focus", async () => {
    const { controller } = renderInteractive();
    const reviewButton = screen.getByTestId(ID.review);
    expectDisabled(ID.review, false);
    fireEvent.click(reviewButton);
    const dialog = await screen.findByTestId(ID.reviewDialog);
    expect(dialog.textContent).toContain("of old data?");
    expect(dialog.textContent).toContain("Finished or archived tasks");
    expect(dialog.textContent).toContain("Tool results and terminal output");
    expect(within(dialog).getByTestId(ID.reviewConfirm).textContent).toMatch(/Remove \d/);
    const details = within(dialog).getByTestId("cleanup-review-details") as HTMLDetailsElement;
    expect(details.open).toBe(false);
    expect(within(dialog).getByTestId("cleanup-review-impact-count").textContent).toContain(
      "20 matching items",
    );
    expect(within(dialog).getByTestId("cleanup-review-loss-tool_payloads").textContent).toMatch(
      /\d (B|KB|MB|GB)$/,
    );
    expect(dialog.textContent).toContain("Conversations, attachments and costs are kept.");
    expect(dialog.textContent).toContain("Restoring a backup replaces the whole database");
    expect(within(dialog).getByTestId(ID.reviewBackup).getAttribute(CHECKED_ATTR)).toBe("true");
    expect(within(dialog).getByTestId(ID.reviewShrink).getAttribute(CHECKED_ATTR)).toBe("false");

    fireEvent.click(within(dialog).getByTestId(ID.reviewShrink));
    expect(within(dialog).getByTestId(ID.reviewShrink).getAttribute(CHECKED_ATTR)).toBe("true");
    const run = vi.mocked(controller.run);
    run.mockRejectedValueOnce(new Error("network"));
    fireEvent.click(within(dialog).getByTestId(ID.reviewConfirm));
    await waitFor(() => expect(run).toHaveBeenCalledTimes(1));
    const firstRequest = run.mock.calls[0][0];
    expect(firstRequest).toMatchObject({
      preview_id: "preview-1",
      backup_choice: "backup",
      shrink: true,
    });
    expect(firstRequest.request_id).toBeTruthy();
    expect(screen.getByTestId(ID.reviewDialog)).toBeTruthy();

    // A retry of the same confirmation reuses the request id.
    run.mockResolvedValueOnce("run-new");
    fireEvent.click(within(dialog).getByTestId(ID.reviewConfirm));
    await waitFor(() => expect(run).toHaveBeenCalledTimes(2));
    expect(run.mock.calls[1][0].request_id).toBe(firstRequest.request_id);
    await waitFor(() => expect(screen.queryByTestId(ID.reviewDialog)).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(reviewButton));
  });

  it("requires an explicit skip acknowledgement and warns about wider scope", async () => {
    renderInteractive();
    fireEvent.click(screen.getByTestId(ID.review));
    const dialog = await screen.findByTestId(ID.reviewDialog);
    fireEvent.click(within(dialog).getByTestId(ID.reviewBackup));
    expectDisabled(ID.reviewConfirm);
    fireEvent.click(within(dialog).getByTestId("cleanup-review-skip-ack"));
    expectDisabled(ID.reviewConfirm, false);
    fireEvent.click(within(dialog).getByTestId("cleanup-review-back"));
    await waitFor(() => expect(screen.queryByTestId(ID.reviewDialog)).toBeNull());

    renderWideScopeReview();
    // A selected type with nothing to remove is not listed.
    expect(screen.getByTestId("cleanup-review-loss-tool_payloads")).toBeTruthy();
    expect(screen.queryByTestId("cleanup-review-loss-cleanup_jobs")).toBeNull();
    expect(screen.getByTestId("cleanup-review-wider-scope").textContent).toContain(
      "unfinished tasks",
    );
  });
});

describe("recover each stage: live progress", () => {
  it("reconnects to progress with phase-specific cancellation and shrink lock", () => {
    const controller = cleanupController({
      status: cleanupStatus({
        run: terminalRun({
          state: "running",
          phase: "backing_up",
          finished_at: undefined,
          cancel_allowed: true,
          backup: { choice: "backup", state: "pending", verified: false },
          cleanup: { state: "pending", applied_rows: 0, removed_bytes: 0, pages_committed: 0 },
          shrink: { state: "pending", requested: true },
        }),
      }),
    });
    const stats = cleanupStats();
    const view = () => (
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>
    );
    const { rerender } = render(view());
    expect(screen.getByTestId(ID.phase).textContent).toBe("Creating backup...");
    fireEvent.click(screen.getByTestId("cleanup-run-cancel"));
    expect(controller.cancel).toHaveBeenCalledWith("run-1");

    controller.status = cleanupStatus({
      run: terminalRun({
        state: "running",
        phase: "removing",
        finished_at: undefined,
        cancel_allowed: true,
        shrink: { state: "pending", requested: true },
      }),
    });
    rerender(view());
    expect(screen.getByTestId(ID.phase).textContent).toBe("Removing details...");
    expect(screen.getByTestId("cleanup-run-cancel").textContent).toBe("Stop cleanup");

    controller.status = cleanupStatus({
      run: terminalRun({
        state: "running",
        phase: "shrinking",
        finished_at: undefined,
        cancel_allowed: false,
        shrink: { state: "pending", requested: true },
      }),
    });
    rerender(view());
    expect(screen.getByTestId(ID.phase).textContent).toBe("Shrinking database file...");
    expect(screen.queryByTestId("cleanup-run-cancel")).toBeNull();
    expect(screen.getByTestId("cleanup-run-cannot-cancel").textContent).toContain(
      "It cannot be cancelled.",
    );

    // A newly accepted run that has not appeared in status yet still shows progress.
    const awaiting = cleanupController({
      status: cleanupStatus({ run: undefined }),
      acceptedOperationId: "run-new",
      acceptedKind: "run",
    });
    rerender(
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={awaiting} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId(RUN_PANEL).textContent).toContain("Preparing cleanup...");
  });
});

describe("recover each stage: receipts", () => {
  it("reports shrink failure outcomes, deltas, and retry", () => {
    const { controller, rerenderView } = renderInteractive({
      status: cleanupStatus({
        run: failedShrinkRun({
          measurements: {
            available: true,
            database_delta: -(1536 * 1024 ** 2),
            net_disk_delta: 1024 ** 2,
          },
        }),
      }),
    });
    expect(screen.getByTestId("cleanup-run-backup").textContent).toContain("Verified backup");
    expect(screen.getByTestId("cleanup-run-cleanup").textContent).toContain("20 rows");
    expect(screen.getByTestId("cleanup-run-shrink").textContent).toContain("Shrink failed");
    expect(screen.getByTestId(RUN_PANEL).textContent).toContain("Not enough free disk space");
    expect(screen.getByTestId(RUN_PANEL).querySelectorAll("[data-error-code]")).toHaveLength(1);
    expect(screen.getByTestId("cleanup-run-database-delta").textContent).toBe(
      "Database down 1.5 GB",
    );
    expect(screen.getByTestId("cleanup-run-net-delta").textContent).toBe("Disk use up 1.0 MB");
    expect(screen.getByTestId(ID.phase).textContent).toContain("Free up disk space and retry.");
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.getByTestId(RETRY_SHRINK)).toBeTruthy();
    fireEvent.click(screen.getByTestId(RETRY_SHRINK));
    expect(controller.shrink).toHaveBeenCalledWith("run-1");
    expect(screen.queryByTestId(RETRY_ANALYSIS)).toBeNull();
    expect(screen.getByTestId(ID.analyze)).toBeTruthy();

    controller.status = cleanupStatus({ run: terminalRun() });
    rerenderView();
    expect(screen.getByTestId("cleanup-run-database-delta").textContent).toBe(
      "Database down 1.5 GB",
    );
    expect(screen.getByTestId(ID.phase).textContent).toMatch(/^Removed /);
    expect(screen.queryByTestId(RETRY_SHRINK)).toBeNull();
    expect(screen.queryByTestId(RETRY_ANALYSIS)).toBeNull();
    expect(screen.getByTestId(ID.analyze)).toBeTruthy();
  });

  it("reports failed backup and cleanup receipts with safe actions", () => {
    const { controller, rerenderView } = renderInteractive({
      status: cleanupStatus({
        run: terminalRun({
          state: "failed",
          phase: "backup_failed",
          error: "backup_failed",
          applied_rows: 0,
          removed_bytes: 0,
          backup: {
            choice: "backup",
            state: "failed",
            verified: false,
            error: "insufficient_space",
          },
          cleanup: { state: "not_started", applied_rows: 0, removed_bytes: 0, pages_committed: 0 },
          shrink: { state: "not_requested", requested: false },
          measurements: { available: true, database_delta: 0, net_disk_delta: 32 * 1024 },
        }),
      }),
    });
    expect(screen.getByTestId("cleanup-run-backup").textContent).toContain("Backup failed");
    expect(screen.getByTestId("cleanup-run-backup").textContent).toContain(
      "No details were removed",
    );
    expect(screen.getByTestId("cleanup-run-cleanup").textContent).toBe("Cleanup: Not started");
    expect(screen.getByTestId("cleanup-run-net-delta").textContent).toContain("Disk use up");
    expect(screen.getByTestId("cleanup-run-receipt").textContent).toContain(
      "A disk-use increase does not confirm that a backup was saved.",
    );
    expect(screen.getByTestId(RUN_PANEL).querySelectorAll("[data-error-code]")).toHaveLength(1);
    expect(screen.queryByTestId(RETRY_SHRINK)).toBeNull();
    fireEvent.click(screen.getByTestId(RETRY_ANALYSIS));
    expect(controller.analyze).toHaveBeenCalled();

    controller.status = cleanupStatus({
      run: terminalRun({
        state: "partial",
        phase: "cleanup_failed",
        error: "cleanup_failed",
        applied_rows: 5,
        removed_bytes: 1024,
        cleanup: { state: "failed", applied_rows: 5, removed_bytes: 1024, pages_committed: 1 },
        shrink: { state: "not_requested", requested: false },
      }),
    });
    rerenderView();
    expect(screen.getByTestId("cleanup-run-cleanup").textContent).toContain("5 rows");
  });

  it("hides retry shrink for a stale receipt", () => {
    renderInteractive({
      status: cleanupStatus({ run: failedShrinkRun({ stale: true }) }),
    });
    expect(screen.queryByTestId(RETRY_SHRINK)).toBeNull();
  });
});

describe("recover each stage: schedule", () => {
  it("preserves legacy rules and requires separate schedule authorization", async () => {
    const schedule = {
      revision: 3,
      enabled: false,
      preparation_state: "none",
      rules: legacyRules(),
    };
    const { controller } = renderInteractive({ status: cleanupStatus({ schedule }) });
    expect(screen.getByTestId(SCHEDULE_STATE).textContent).toBe("Off");
    expect(screen.getByTestId(ID.schedulePreserved).textContent).toContain("History compaction");
    expect(screen.getByTestId(ID.schedulePreserved).textContent).toContain("History retention");
    expect(screen.getByTestId(TOOL_PAYLOAD_RULE)).toBeTruthy();
    expect(screen.getByTestId(TOOL_PAYLOAD_RULE).textContent).toContain(
      "Tool results and terminal output (2 weeks)",
    );
    expect(
      screen.getByTestId("cleanup-schedule-rule-legacy-archived-data-retention").textContent,
    ).toContain("Next check:");

    // One-time draft edits leave the schedule untouched.
    fireEvent.click(screen.getByTestId(ID.options));
    fireEvent.click(screen.getByTestId("database-cleanup-category-cleanup_jobs"));
    expect(controller.saveSchedule).not.toHaveBeenCalled();
    expect(screen.getByTestId(ID.schedulePreserved)).toBeTruthy();
    fireEvent.click(screen.getByTestId("database-cleanup-category-cleanup_jobs"));

    fireEvent.click(screen.getByTestId(ID.scheduleOpen));
    const editor = await screen.findByTestId(ID.scheduleDialog);
    expect(within(editor).getByTestId("cleanup-schedule-replace-warning")).toBeTruthy();
    fireEvent.click(within(editor).getByTestId(ID.scheduleEnabled));
    expect(within(editor).getByTestId(ID.scheduleEnabled).getAttribute(CHECKED_ATTR)).toBe("true");
    expectDisabled(ID.scheduleSave);
    expect(within(editor).getByText("Choose a backup option for scheduled cleanup.")).toBeTruthy();
    fireEvent.click(within(editor).getByTestId(ID.scheduleSkip));
    expectDisabled(ID.scheduleSave, false);
    vi.mocked(controller.saveSchedule).mockResolvedValueOnce({
      revision: 4,
      enabled: true,
      preparation_state: "ready",
      backup_choice: "skip",
      scope: "finished_or_archived",
      age: { value: 30, unit: "days" },
    });
    fireEvent.click(within(editor).getByTestId(ID.scheduleSave));
    await waitFor(() => expect(controller.saveSchedule).toHaveBeenCalledTimes(1));
    expect(controller.saveSchedule).toHaveBeenCalledWith(
      expect.objectContaining({
        revision: 3,
        enabled: true,
        scope: "finished_or_archived",
        age: { value: 30, unit: "days" },
        backup_choice: "skip",
      }),
    );
    await waitFor(() => expect(screen.queryByTestId(ID.scheduleDialog)).toBeNull());
  });

  it("keeps conflicts visible and saves an explicit disable without backup consent", async () => {
    const schedule = {
      revision: 3,
      enabled: false,
      preparation_state: "none",
      rules: legacyRules(),
    };
    const { controller, rerenderView } = renderInteractive({
      status: cleanupStatus({ schedule }),
    });
    vi.mocked(controller.saveSchedule).mockRejectedValueOnce(
      new ApiError("conflict", 409, { code: "conflict" }),
    );
    fireEvent.click(screen.getByTestId(ID.scheduleOpen));
    let editor = await screen.findByTestId(ID.scheduleDialog);
    fireEvent.click(within(editor).getByTestId(ID.scheduleEnabled));
    fireEvent.click(within(editor).getByTestId(ID.scheduleBackup));
    fireEvent.click(within(editor).getByTestId(ID.scheduleSave));
    expect(await within(editor).findByTestId(ID.scheduleError)).toBeTruthy();
    expect(screen.getByTestId(ID.scheduleError).textContent).toContain("changed");
    expect(screen.getByTestId(ID.scheduleDialog)).toBeTruthy();

    fireEvent.click(within(editor).getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByTestId(ID.scheduleDialog)).toBeNull());
    controller.status = cleanupStatus({
      schedule: {
        ...schedule,
        enabled: true,
        scope: "finished_or_archived",
        age: { value: 30, unit: "days" },
        categories: [{ id: "tool_payloads", enabled: true }],
      },
    });
    rerenderView();
    fireEvent.click(screen.getByTestId(ID.scheduleOpen));
    editor = await screen.findByTestId(ID.scheduleDialog);
    vi.mocked(controller.saveSchedule).mockResolvedValueOnce({ revision: 4, enabled: false });
    fireEvent.click(within(editor).getByTestId(ID.scheduleEnabled));
    fireEvent.click(within(editor).getByTestId(ID.scheduleSave));
    await waitFor(() =>
      expect(controller.saveSchedule).toHaveBeenLastCalledWith({ revision: 3, enabled: false }),
    );
  });
});

describe("recover each stage: preserved schedule rows", () => {
  it("shows paused rules in one line and returns focus to Review", async () => {
    const pausedRules = [
      { ...legacyRules()[0], id: "legacy-paused-a", enabled: false },
      { ...legacyRules()[1], id: "legacy-paused-b", enabled: false, categories: [] },
    ];
    const { controller, rerenderView } = renderInteractive({
      status: cleanupStatus({
        schedule: { revision: 3, enabled: false, preparation_state: "none", rules: pausedRules },
      }),
    });
    expect(screen.getByTestId(SCHEDULE_STATE).textContent).toBe("Off");
    expect(screen.getByTestId(ID.schedulePreserved).textContent).toContain(
      "2 old schedules are paused.",
    );
    expect(screen.queryByTestId("cleanup-schedule-rule-legacy-paused-a")).toBeNull();
    expect(screen.queryByTestId("cleanup-schedule-rule-legacy-paused-b")).toBeNull();

    const review = screen.getByTestId(ID.scheduleReview);
    expect(review.textContent).toBe("Review");
    fireEvent.click(review);
    const editor = await screen.findByTestId(ID.scheduleDialog);
    expect(within(editor).getByTestId("cleanup-schedule-replace-warning")).toBeTruthy();
    fireEvent.click(within(editor).getByRole("button", { name: "Cancel" }));
    await waitFor(() => expect(screen.queryByTestId(ID.scheduleDialog)).toBeNull());
    await waitFor(() => expect(document.activeElement).toBe(review));

    const active = {
      ...legacyRules()[0],
      categories: [
        {
          id: "tool_payloads" as const,
          enabled: true,
          age: { value: 3, unit: "months" as const },
        },
        {
          id: "historical_diffs" as const,
          enabled: true,
          age: { value: 3, unit: "months" as const },
        },
      ],
    };
    controller.status = cleanupStatus({
      schedule: {
        revision: 3,
        enabled: false,
        preparation_state: "none",
        rules: [active, pausedRules[1]],
      },
    });
    rerenderView();
    const activeRow = screen.getByTestId(TOOL_PAYLOAD_RULE);
    expect(activeRow.textContent).toContain("History compaction");
    expect(activeRow.textContent).toContain("Tool results and terminal output (3 months)");
    expect(activeRow.textContent).toContain("Historical diffs (3 months)");
    expect(activeRow.textContent).toContain("Next check:");
    expect(screen.getByTestId(ID.schedulePaused).textContent).toBe("1 old schedule is paused.");
    expect(screen.queryByTestId("cleanup-schedule-rule-legacy-paused-b")).toBeNull();
  });
});

describe("recover each stage: read-only", () => {
  it("rejects consumed estimates and keeps read-only members from resubmitting", async () => {
    const { controller } = renderInteractive({
      status: readyCleanupStatus({
        last: readyCleanupOperation(),
        preview_id: "preview-1",
        run: terminalRun({ preview_id: "preview-1" }),
      }),
    });
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.getByTestId(ID.analyze)).toBeTruthy();

    cleanup();
    render(
      <CleanupTestProviders auth={CLEANUP_MEMBER_AUTH}>
        <DatabaseCleanupView
          cleanup={controller}
          stats={cleanupStats()}
          isAdmin={false}
          onManageBackups={vi.fn()}
        />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId("database-cleanup-member-note")).toBeTruthy();
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.queryByTestId(ID.scheduleOpen)).toBeNull();
    expect(screen.queryByTestId(ID.analyze)).toBeNull();
    expect(screen.getByTestId("database-cleanup-storage")).toBeTruthy();
  });
});
