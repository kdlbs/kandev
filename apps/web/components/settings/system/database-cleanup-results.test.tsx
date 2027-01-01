import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { DatabaseCleanupController } from "@/hooks/domains/system/use-database-cleanup";
import type { DatabaseStatsQueryResult } from "@/hooks/domains/system/use-database-stats";
import {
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

const ID = {
  review: "database-cleanup-review",
  analyze: "database-cleanup-analyze",
  analysisState: "database-cleanup-analysis-state",
  categoryJobDetails: "database-cleanup-category-cleanup_jobs",
  storageRetry: "database-cleanup-storage-retry",
  storageError: "database-cleanup-storage-error",
  options: "database-cleanup-options-toggle",
};
const RUN_RECEIPT = "cleanup-run-receipt";
const RETRY_ANALYSIS = "cleanup-run-retry-analysis";
const RUN_DETAILS = "cleanup-run-details";
const RUN_DISMISS = "cleanup-run-dismiss";
const PERIOD = "database-cleanup-period";
const RUN_PANEL = "database-cleanup-run";
const OPTIONS_CHANGED = "Options changed.";
const RETRY_SHRINK = "cleanup-run-retry-shrink";

function expectDisabled(testId: string, expected = true) {
  const element = screen.getByTestId(testId) as HTMLButtonElement;
  expect(element.disabled).toBe(expected);
}

function renderView(
  options: {
    cleanup?: Partial<DatabaseCleanupController>;
    stats?: Partial<DatabaseStatsQueryResult>;
  } = {},
) {
  const controller = cleanupController(options.cleanup);
  const stats = cleanupStats(options.stats);
  const view = () => (
    <CleanupTestProviders>
      <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
    </CleanupTestProviders>
  );
  const result = render(view());
  return { ...result, controller, stats, rerenderView: () => result.rerender(view()) };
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

describe("single current estimate", () => {
  it("shows the latest outcome above the next step and keeps its receipt under details", () => {
    const status = readyCleanupStatus({
      run: terminalRun({ preview_id: "preview-1" }),
    });
    const { controller, rerenderView } = renderView({ cleanup: { status } });

    const analysis = screen.getByTestId("database-cleanup-analysis");
    const outcome = screen.getByTestId(RUN_PANEL);
    expect(outcome.compareDocumentPosition(analysis) & Node.DOCUMENT_POSITION_FOLLOWING).toBe(
      Node.DOCUMENT_POSITION_FOLLOWING,
    );
    const details = screen.getByTestId(RUN_DETAILS) as HTMLDetailsElement;
    expect(details.open).toBe(false);
    expect(screen.getByTestId(RUN_RECEIPT).closest("details")).toBe(details);
    expect(screen.queryByTestId(ID.review)).toBeNull();

    controller.status = readyCleanupStatus({
      run: terminalRun({ preview_id: "preview-1" }),
      active: readyCleanupOperation({
        id: "preview-running",
        preview_id: "preview-running",
        state: "running",
        phase: "analyzing",
        categories: [],
        checked: 1,
        coverage: { complete: false, partial: false, checked: 1 },
        finished_at: undefined,
      }),
    });
    rerenderView();
    expect(screen.getByTestId(ID.analysisState).textContent).toBe("Checking...");
    expect(screen.getByTestId("cleanup-run-phase")).toBeTruthy();

    controller.status = readyCleanupStatus({
      run: terminalRun({ preview_id: "preview-1" }),
      last: readyCleanupOperation({ id: "preview-2", preview_id: "preview-2" }),
      preview_id: "preview-2",
    });
    rerenderView();
    expectDisabled(ID.review, false);
    expect(screen.queryByTestId(RETRY_ANALYSIS)).toBeNull();
  });
});

describe("fresh cleanup analysis", () => {
  it("keeps a fresh analysis reviewable when a prior run receipt remains in status", () => {
    renderView({
      cleanup: {
        status: readyCleanupStatus({
          last: readyCleanupOperation({ id: "preview-new", preview_id: "preview-new" }),
          preview_id: "preview-new",
          run: terminalRun({ preview_id: "preview-old" }),
        }),
      },
    });

    expectDisabled(ID.review, false);
    expect(screen.queryByTestId(RETRY_ANALYSIS)).toBeNull();
    expect(screen.getByTestId(RUN_RECEIPT)).toBeTruthy();
  });
});

describe("cleanup review errors", () => {
  it("keeps an action error in the open review surface without duplicating it behind the dialog", () => {
    renderView({ cleanup: { actionError: new Error("request rejected") } });
    fireEvent.click(screen.getByTestId(ID.review));

    const review = screen.getByTestId("cleanup-review-dialog");
    expect(within(review).getByTestId("cleanup-review-error").textContent).toContain(
      "Refresh status",
    );
    expect(screen.queryByTestId("database-cleanup-action-error")).toBeNull();
  });
});

describe("cleanup estimate edits", () => {
  it("disables review after selection edits and drops a late successful response", () => {
    const { controller: current, rerenderView } = renderView({
      cleanup: { status: readyCleanupStatus() },
    });
    expect(screen.getByTestId("database-cleanup-selected-estimate").textContent).toContain(
      "can be removed",
    );
    expectDisabled(ID.review, false);

    fireEvent.click(screen.getByTestId(ID.options));
    fireEvent.click(screen.getByTestId(ID.categoryJobDetails));
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(OPTIONS_CHANGED);
    expect(screen.queryByTestId(ID.review)).toBeNull();
    fireEvent.click(screen.getByTestId(ID.analyze));
    expect(current.analyze).toHaveBeenCalledTimes(1);
    const submitted = vi.mocked(current.analyze).mock.calls[0][0];
    expect(submitted.scope).toBe("finished_or_archived");
    expect(submitted.age).toEqual({ value: 30, unit: "days" });
    expect(submitted.categories.find((category) => category.id === "cleanup_jobs")?.enabled).toBe(
      false,
    );

    current.status = readyCleanupStatus({
      last: readyCleanupOperation({ id: "preview-late", preview_id: "preview-late" }),
      preview_id: "preview-late",
    });
    rerenderView();
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(OPTIONS_CHANGED);
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.queryByTestId("database-cleanup-category-estimate-tool_payloads")).toBeNull();
  });

  it("keeps analysis available for changed selections beside an eligible shrink retry", () => {
    const shrinkFailedRun = terminalRun({
      state: "partial",
      phase: "shrink_failed",
      error: "shrink_failed",
      cleanup: { state: "succeeded", applied_rows: 20, removed_bytes: 4096, pages_committed: 4 },
      shrink: { state: "failed", requested: true, error: "insufficient_space" },
    });
    const { rerenderView } = renderView({
      cleanup: { status: readyCleanupStatus({ run: shrinkFailedRun }) },
    });

    expect(screen.getByTestId(RETRY_SHRINK)).toBeTruthy();
    expect(screen.queryByTestId(RETRY_ANALYSIS)).toBeNull();
    expectDisabled(ID.analyze, false);
    fireEvent.click(screen.getByTestId(ID.options));
    fireEvent.click(screen.getByTestId(ID.categoryJobDetails));

    expect(screen.getByTestId(ID.analysisState).textContent).toBe(OPTIONS_CHANGED);
    expectDisabled(ID.analyze, false);
    expect(screen.getByTestId(RETRY_SHRINK)).toBeTruthy();

    fireEvent.click(screen.getByTestId("database-cleanup-category-tool_payloads"));
    fireEvent.click(screen.getByTestId("database-cleanup-category-historical_diffs"));
    expectDisabled(ID.analyze);
    rerenderView();
    expect(screen.getByTestId(RETRY_SHRINK)).toBeTruthy();
  });
});

describe("single current estimate: progress", () => {
  it("shows analysis progress and cancels by operation id", () => {
    const current = cleanupController({
      status: cleanupStatus({
        active: readyCleanupOperation({
          id: "preview-2",
          preview_id: "preview-2",
          state: "running",
          phase: "analyzing",
          categories: [],
          selected_estimate_bytes: 0,
          coverage: { complete: false, partial: false, checked: 12 },
          checked: 12,
          finished_at: undefined,
        }),
        last: undefined,
        preview_id: "preview-2",
      }),
    });
    renderView({ cleanup: current });
    expect(screen.getByTestId("database-cleanup-analysis-checked").textContent).toBe("12 items");
    expect(screen.queryByTestId(ID.review)).toBeNull();
    fireEvent.click(screen.getByTestId("database-cleanup-cancel-analysis"));
    expect(current.cancel).toHaveBeenCalledWith("preview-2");
  });
});

describe("single current estimate: estimate states", () => {
  it("explains partial, empty, stale, and expired estimates", async () => {
    const { rerender, controller, stats } = renderView({
      cleanup: {
        status: readyCleanupStatus({
          last: readyCleanupOperation({
            state: "partial",
            phase: "partial",
            coverage: { complete: false, partial: true, checked: 482, limit_reached: true },
            checked: 482,
          }),
        }),
      },
    });
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(
      "Only part of the data was checked.",
    );
    expect(screen.queryByTestId(ID.review)).toBeNull();

    const empty = readyCleanupOperation({
      categories: [
        cleanupCategoryEstimate({ rows: 0, logical_removal_bytes: 0 }),
        cleanupCategoryEstimate({ id: "historical_diffs", rows: 0, logical_removal_bytes: 0 }),
        cleanupCategoryEstimate({ id: "cleanup_jobs", rows: 0, logical_removal_bytes: 0 }),
      ],
      selected_estimate_bytes: 0,
    });
    controller.status = readyCleanupStatus({ last: empty, preview_id: "preview-1" });
    rerender(
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(
      "Nothing to remove. Try a shorter period.",
    );
    expect(screen.queryByTestId(ID.review)).toBeNull();

    controller.status = readyCleanupStatus({ preview_stale: true });
    rerender(
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId(ID.analysisState).textContent).toBe("This estimate is out of date.");

    controller.status = readyCleanupStatus({
      last: readyCleanupOperation({ expires_at: "2020-01-01T00:00:00Z" }),
    });
    rerender(
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId(ID.analysisState).textContent).toBe("This estimate is out of date.");
  });
});

describe("single current estimate: transport states", () => {
  it("explains failed, consumed, offline, and transport error states", async () => {
    const { rerender, controller, stats } = renderView({
      cleanup: {
        status: readyCleanupStatus({
          last: readyCleanupOperation({
            state: "failed",
            phase: "failed",
            error: "analysis_failed",
          }),
        }),
      },
    });
    expect(screen.getByTestId(ID.analysisState).textContent).toBe("The check failed.");
    expectDisabled(ID.analyze, false);
    fireEvent.click(screen.getByTestId(ID.analyze));
    expect(controller.analyze).toHaveBeenCalledTimes(1);

    controller.status = readyCleanupStatus({ run: terminalRun() });
    rerender(
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>,
    );
    // A used estimate offers a new check and nothing to explain.
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expectDisabled(ID.analyze, false);
    expect(screen.queryByTestId(RETRY_ANALYSIS)).toBeNull();
    expect(screen.queryByTestId("database-cleanup-category-estimate-tool_payloads")).toBeNull();

    controller.status = readyCleanupStatus();
    rerender(
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>,
    );
    Object.defineProperty(window.navigator, "onLine", { configurable: true, value: false });
    act(() => {
      window.dispatchEvent(new Event("offline"));
    });
    expect(screen.getByTestId("database-cleanup-offline")).toBeTruthy();
    expectDisabled(ID.review);
    expect(screen.queryByTestId(ID.analyze)).toBeNull();
    Object.defineProperty(window.navigator, "onLine", { configurable: true, value: true });
    act(() => {
      window.dispatchEvent(new Event("online"));
    });
    expect(screen.queryByTestId("database-cleanup-offline")).toBeNull();
    expectDisabled(ID.review, false);

    controller.status = null;
    controller.error = "network failed";
    rerender(
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId(ID.storageError)).toBeTruthy();
    fireEvent.click(screen.getByTestId(ID.storageRetry));
    await waitFor(() => expect(controller.refresh).toHaveBeenCalled());
  });
});

describe("result dismissal", () => {
  it("keeps a dismissed result hidden after reload, shows a new run, and focuses the period", () => {
    const status = readyCleanupStatus({ run: terminalRun({ id: "run-1" }) });
    const first = renderView({ cleanup: { status } });
    expect(screen.getByTestId(RUN_DISMISS)).toBeTruthy();

    fireEvent.click(screen.getByTestId(RUN_DISMISS));
    expect(screen.queryByTestId(RUN_PANEL)).toBeNull();
    expect(document.activeElement).toBe(screen.getByTestId(PERIOD));
    const keys = Array.from({ length: window.localStorage.length }, (_, index) =>
      window.localStorage.key(index),
    );
    expect(keys.filter((key) => key?.startsWith("kandev:dismissed-cleanup-run:"))).toHaveLength(1);
    first.unmount();

    const reloaded = renderView({ cleanup: { status } });
    expect(screen.queryByTestId(RUN_PANEL)).toBeNull();
    expect(screen.getByTestId(PERIOD)).toBeTruthy();
    reloaded.unmount();

    renderView({
      cleanup: { status: readyCleanupStatus({ run: terminalRun({ id: "run-2" }) }) },
    });
    expect(screen.getByTestId("cleanup-run-phase").textContent).toContain("Removed");
    expect(screen.getByTestId(RUN_DISMISS)).toBeTruthy();
  });

  it("does not offer dismissal for a running cleanup or a shrink retry", () => {
    const running = renderView({
      cleanup: {
        status: cleanupStatus({
          run: terminalRun({
            id: "run-running",
            state: "running",
            phase: "removing",
            finished_at: undefined,
          }),
        }),
      },
    });
    expect(screen.getByTestId(RUN_PANEL).getAttribute("data-state")).toBe("running");
    expect(screen.queryByTestId(RUN_DISMISS)).toBeNull();
    running.unmount();

    cleanup();
    window.localStorage.clear();
    renderView({
      cleanup: {
        status: cleanupStatus({
          run: terminalRun({
            id: "run-shrink",
            state: "partial",
            phase: "shrink_failed",
            error: "shrink_failed",
            cleanup: {
              state: "succeeded",
              applied_rows: 20,
              removed_bytes: 4096,
              pages_committed: 4,
            },
            shrink: { state: "failed", requested: true, error: "insufficient_space" },
          }),
        }),
      },
    });
    expect(screen.getByTestId(RETRY_SHRINK)).toBeTruthy();
    expect(screen.queryByTestId(RUN_DISMISS)).toBeNull();
  });
});

describe("changed options tracking", () => {
  function shiftedOperation() {
    return readyCleanupOperation({
      id: "preview-90",
      preview_id: "preview-90",
      categories: [
        cleanupCategoryEstimate({ age: { value: 90, unit: "days" } }),
        cleanupCategoryEstimate({
          id: "historical_diffs",
          age: { value: 90, unit: "days" },
          rows: 5,
          logical_removal_bytes: 512 * 1024 ** 2,
          allocated_bytes: 512 * 1024 ** 2,
        }),
        cleanupCategoryEstimate({
          id: "cleanup_jobs",
          age: { value: 90, unit: "days" },
          rows: 3,
          logical_removal_bytes: 256 * 1024 ** 2,
          allocated_bytes: 256 * 1024 ** 2,
        }),
      ],
    });
  }

  it("does not claim options changed after reload, but does after an edit", () => {
    const operation = shiftedOperation();
    const { rerenderView } = renderView({
      cleanup: {
        status: readyCleanupStatus({
          last: operation,
          preview_id: operation.preview_id,
          run: terminalRun({ id: "run-90", preview_id: operation.preview_id }),
        }),
      },
    });
    expect(screen.queryByTestId(ID.analysisState)).toBeNull();
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.getByTestId(ID.analyze).textContent).toBe("Check what to remove");

    fireEvent.click(screen.getByTestId(ID.options));
    fireEvent.click(screen.getByTestId(ID.categoryJobDetails));
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(OPTIONS_CHANGED);
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.getByTestId(ID.analyze).textContent).toBe("Check again");

    rerenderView();
    expect(screen.queryByTestId(ID.review)).toBeNull();
  });

  it("keeps a mismatched estimate unreviewable without an edit in the visit", () => {
    const operation = shiftedOperation();
    const { controller, rerenderView } = renderView({
      cleanup: {
        status: readyCleanupStatus({ last: operation, preview_id: operation.preview_id }),
      },
    });
    expect(screen.queryByTestId(ID.analysisState)).toBeNull();
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.getByTestId(ID.analyze).textContent).toBe("Check what to remove");

    controller.status = readyCleanupStatus({
      last: operation,
      preview_id: operation.preview_id,
      preview_stale: true,
    });
    rerenderView();
    expect(screen.queryByTestId(ID.analysisState)).toBeNull();
    expect(screen.queryByTestId(ID.review)).toBeNull();
  });
});

describe("backup with missing history", () => {
  const backup = {
    choice: "backup" as const,
    state: "verified",
    verified: true,
    size_bytes: 8192,
    unavailable_turns: 3,
  };

  it.each([
    ["success", {}],
    ["partial", { state: "partial" as const, phase: "cancelled", applied_rows: 3 }],
    [
      "failed shrink",
      {
        state: "partial" as const,
        phase: "shrink_failed",
        shrink: { state: "failed", requested: true, error: "insufficient_space" },
      },
    ],
  ])("states the omission in the backup receipt after %s", (_name, overrides) => {
    renderView({
      cleanup: { status: cleanupStatus({ run: terminalRun({ ...overrides, backup }) }) },
    });
    expect(screen.getByTestId("cleanup-run-backup").textContent).toContain("3 old diffs");
  });
});
