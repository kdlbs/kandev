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
};
const RUN_RECEIPT = "cleanup-run-receipt";
const RETRY_ANALYSIS = "cleanup-run-retry-analysis";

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
  it("shows the latest receipt immediately and collapses it while new analysis runs", () => {
    const status = readyCleanupStatus({
      run: terminalRun({ preview_id: "preview-1" }),
    });
    const { controller, rerenderView } = renderView({ cleanup: { status } });

    const analysis = screen.getByTestId("database-cleanup-analysis");
    const previousResult = screen.getByTestId("database-cleanup-last-result");
    expect(
      previousResult.compareDocumentPosition(analysis) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect((previousResult as HTMLDetailsElement).open).toBe(true);
    expect(screen.getByTestId(RUN_RECEIPT)).toBeTruthy();
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.getByTestId(RUN_RECEIPT).closest("details")).toBe(previousResult);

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
    expect((screen.getByTestId("database-cleanup-last-result") as HTMLDetailsElement).open).toBe(
      false,
    );
    expect(screen.getByTestId("database-cleanup-analysis-state").textContent).toContain(
      "Analyzing",
    );
    expect(screen.getByTestId(RUN_RECEIPT).closest("details")?.open).toBe(false);

    controller.status = readyCleanupStatus({
      run: terminalRun({ preview_id: "preview-1" }),
      last: readyCleanupOperation({ id: "preview-2", preview_id: "preview-2" }),
      preview_id: "preview-2",
    });
    rerenderView();
    expect((screen.getByTestId("database-cleanup-last-result") as HTMLDetailsElement).open).toBe(
      true,
    );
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
      "removable content",
    );
    expectDisabled(ID.review, false);

    fireEvent.click(screen.getByTestId(ID.categoryJobDetails));
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(
      "Selection changed. Analyze again.",
    );
    expectDisabled(ID.review);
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
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(
      "Selection changed. Analyze again.",
    );
    expectDisabled(ID.review);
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

    expect(screen.queryByTestId(ID.analyze)).toBeNull();
    expect(screen.getByTestId("cleanup-run-retry-shrink")).toBeTruthy();
    expectDisabled(RETRY_ANALYSIS, false);
    fireEvent.click(screen.getByTestId(ID.categoryJobDetails));

    expect(screen.getByTestId(ID.analysisState).textContent).toBe(
      "Selection changed. Analyze again.",
    );
    expect(screen.queryByTestId(ID.analyze)).toBeNull();
    expectDisabled(RETRY_ANALYSIS, false);
    expect(screen.getByTestId("cleanup-run-retry-shrink")).toBeTruthy();

    fireEvent.click(screen.getByTestId("database-cleanup-category-tool_payloads"));
    fireEvent.click(screen.getByTestId("database-cleanup-category-historical_diffs"));
    expectDisabled(RETRY_ANALYSIS);
    rerenderView();
    expect(screen.getByTestId("cleanup-run-retry-shrink")).toBeTruthy();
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
    expect(screen.getByTestId("database-cleanup-analysis-checked").textContent).toBe("12 checked");
    expectDisabled(ID.review);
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
    expect(screen.getByTestId(ID.analysisState).textContent).toContain(
      "Partial analysis: 482 checked",
    );
    expectDisabled(ID.review);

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
      "No matching details. Change the period or scope.",
    );
    fireEvent.click(screen.getByTestId("database-cleanup-change-period"));
    expect(document.activeElement).toBe(screen.getByTestId("database-cleanup-period"));
    expectDisabled(ID.review);

    controller.status = readyCleanupStatus({ preview_stale: true });
    rerender(
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(
      "This estimate is stale. Analyze again.",
    );

    controller.status = readyCleanupStatus({
      last: readyCleanupOperation({ expires_at: "2020-01-01T00:00:00Z" }),
    });
    rerender(
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(
      "This estimate expired. Analyze again.",
    );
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
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(
      "Analysis failed. Retry analysis.",
    );
    expectDisabled(ID.analyze, false);
    fireEvent.click(screen.getByTestId(ID.analyze));
    expect(controller.analyze).toHaveBeenCalledTimes(1);

    controller.status = readyCleanupStatus({ run: terminalRun() });
    rerender(
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={controller} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId(ID.analysisState).textContent).toContain("estimate was used");
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.getByTestId("cleanup-run-retry-analysis")).toBeTruthy();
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
