import { useState } from "react";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { DatabaseCleanupController } from "@/hooks/domains/system/use-database-cleanup";
import type { DatabaseStatsQueryResult } from "@/hooks/domains/system/use-database-stats";
import {
  CLEANUP_ADMIN_AUTH,
  CLEANUP_MEMBER_AUTH,
  CleanupTestProviders,
  cleanupCategoryEstimate,
  cleanupController,
  cleanupDatabaseStats,
  cleanupStats,
  cleanupStatus,
  readyCleanupOperation,
  readyCleanupStatus,
  terminalRun,
} from "./cleanup-test-fixtures";
import { DatabaseCleanupView } from "./database-cleanup";

const MEASURED_AT = "2026-12-18T10:00:00Z";
const ID = {
  review: "database-cleanup-review",
  analyze: "database-cleanup-analyze",
  analysisState: "database-cleanup-analysis-state",
  detailsButton: "database-cleanup-details-button",
  detailsDialog: "database-cleanup-details-dialog",
  customTrigger: "database-cleanup-custom-ages-trigger",
  customDialog: "database-cleanup-custom-ages-dialog",
  customAgeTool: "database-cleanup-custom-age-tool_payloads",
  customApply: "database-cleanup-custom-ages-apply",
  categoryJobDetails: "database-cleanup-category-cleanup_jobs",
  categoryTool: "database-cleanup-category-tool_payloads",
  scheduleOpen: "cleanup-schedule-open",
  storageRetry: "database-cleanup-storage-retry",
  detailsRetry: "database-cleanup-retry-storage",
  storageError: "database-cleanup-storage-error",
  databaseValue: "database-cleanup-value-database",
  backupsValue: "database-cleanup-value-backups",
};

function expectDisabled(testId: string, expected = true) {
  const element = screen.getByTestId(testId) as HTMLButtonElement;
  expect(element.disabled).toBe(expected);
}

function renderView(
  options: {
    cleanup?: Partial<DatabaseCleanupController>;
    stats?: Partial<DatabaseStatsQueryResult>;
    isAdmin?: boolean;
    auth?: typeof CLEANUP_ADMIN_AUTH | typeof CLEANUP_MEMBER_AUTH;
    revealTarget?: (element: HTMLElement) => void;
  } = {},
) {
  const controller = cleanupController(options.cleanup);
  const stats = cleanupStats(options.stats);
  const result = render(
    <CleanupTestProviders auth={options.auth} revealTarget={options.revealTarget}>
      <DatabaseCleanupView
        cleanup={controller}
        stats={stats}
        isAdmin={options.isAdmin ?? true}
        onManageBackups={vi.fn()}
      />
    </CleanupTestProviders>,
  );
  return { ...result, controller, stats };
}

function TabsFixture({
  controller,
  stats,
}: {
  controller: DatabaseCleanupController;
  stats: DatabaseStatsQueryResult;
}) {
  const [tab, setTab] = useState<"database" | "backups">("database");
  return (
    <div>
      <button type="button" onClick={() => setTab("database")} data-testid="fixture-tab-database">
        Database
      </button>
      <button type="button" onClick={() => setTab("backups")} data-testid="fixture-tab-backups">
        Backups
      </button>
      <div hidden={tab !== "database"}>
        <DatabaseCleanupView
          cleanup={controller}
          stats={stats}
          isAdmin
          onManageBackups={() => setTab("backups")}
        />
      </div>
      <div hidden={tab !== "backups"} data-testid="fixture-backups-panel">
        Backups panel
      </div>
    </div>
  );
}

function measuredSource(key: string, sizeBytes: number) {
  return { key, status: "measured", size_bytes: sizeBytes, measured_at: MEASURED_AT };
}

function unavailableDataSource() {
  return cleanupStatus({
    storage: {
      ...cleanupStatus().storage,
      sources: [
        measuredSource("database", 2 * 1024 ** 3),
        measuredSource("wal", 16 * 1024 ** 2),
        { key: "backups", status: "unavailable", reason: "permission_denied" },
        measuredSource("recovery", 0),
      ],
    },
  });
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

describe("progressive storage", () => {
  it("shows usable data progressively and keeps cached values during slow refresh", () => {
    const stats = cleanupStats();
    const first = renderView({ cleanup: { status: null, isLoading: true }, stats });
    expect(screen.getByTestId("database-cleanup-tile-database")).toBeTruthy();
    expect(screen.queryByTestId(ID.backupsValue)).toBeNull();
    first.unmount();

    const controller = cleanupController({ status: unavailableDataSource() });
    const second = render(
      <CleanupTestProviders>
        <TabsFixture controller={controller} stats={stats} />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId(ID.databaseValue).textContent).toBe("2.0 GB");
    expect(screen.getByTestId(ID.backupsValue).textContent).toBe("Unavailable");
    expect(screen.getByTestId("database-cleanup-value-recovery").textContent).toBe("0 B");
    expect(screen.getByTestId("database-cleanup-value-reusable").textContent).toBe("128.0 MB");
    expect(screen.getByTestId("database-cleanup-growth").textContent).toMatch(/Grew 1\.0 MB/);
    expect(screen.getByTestId("database-cleanup-updated").textContent).toContain("2026");

    second.rerender(
      <CleanupTestProviders>
        <TabsFixture controller={{ ...controller, isLoading: true }} stats={stats} />
      </CleanupTestProviders>,
    );
    expect(screen.getByTestId(ID.databaseValue).textContent).toBe("2.0 GB");
  });

  it("retries a failed source and preserves draft choices across tabs", async () => {
    const stats = cleanupStats();
    const controller = cleanupController({ status: unavailableDataSource() });
    render(
      <CleanupTestProviders>
        <TabsFixture controller={controller} stats={stats} />
      </CleanupTestProviders>,
    );
    fireEvent.click(screen.getByTestId(ID.detailsButton));
    const dialog = await screen.findByTestId(ID.detailsDialog);
    fireEvent.click(within(dialog).getByTestId(ID.detailsRetry));
    await waitFor(() => expect(controller.refresh).toHaveBeenCalledTimes(1));
    expect(stats.reload).toHaveBeenCalled();
    expect(stats.retry).toHaveBeenCalled();

    fireEvent.click(screen.getByTestId(ID.customTrigger));
    const ageDialog = await screen.findByTestId(ID.customDialog);
    fireEvent.change(within(ageDialog).getByTestId(ID.customAgeTool), {
      target: { value: "5" },
    });
    fireEvent.click(within(ageDialog).getByTestId(ID.customApply));
    expect(screen.getByTestId(ID.categoryTool).closest("label")?.textContent).toContain("5 days");
    fireEvent.click(screen.getByTestId("fixture-tab-backups"));
    expect(screen.getByTestId("fixture-backups-panel").hidden).toBe(false);
    fireEvent.click(screen.getByTestId("fixture-tab-database"));
    expect(screen.getByTestId(ID.categoryTool).closest("label")?.textContent).toContain("5 days");
  });
});

describe("progressive storage: navigation and access", () => {
  it("forwards backup management and resolves both legacy target ids to the cleanup anchor", async () => {
    const revealTarget = vi.fn();
    window.history.replaceState(
      {},
      "",
      "/settings/system/data-storage?tab=database#setting-system-tool-payload-retention",
    );
    render(
      <CleanupTestProviders revealTarget={revealTarget}>
        <TabsFixture controller={cleanupController()} stats={cleanupStats()} />
      </CleanupTestProviders>,
    );
    await waitFor(() => expect(revealTarget).toHaveBeenCalled());
    const anchor = screen.getByTestId("database-cleanup-card");
    const initialCalls = revealTarget.mock.calls.length;
    expect(revealTarget.mock.calls.every(([element]) => element === anchor)).toBe(true);
    expect(anchor.getAttribute("data-settings-target")).toBe("setting-system-database-cleanup");

    window.history.replaceState(
      {},
      "",
      "/settings/system/data-storage?tab=database#setting-system-archived-data-retention",
    );
    act(() => {
      window.dispatchEvent(new PopStateEvent("popstate"));
    });
    await waitFor(() => expect(revealTarget.mock.calls.length).toBeGreaterThan(initialCalls));
    expect(revealTarget.mock.calls.every(([element]) => element === anchor)).toBe(true);

    fireEvent.click(screen.getByTestId("database-cleanup-manage-backups"));
    expect(screen.getByTestId("fixture-backups-panel").hidden).toBe(false);
  });

  it("shows unsupported engines and read-only member status without mutation controls", () => {
    const unsupported = renderView({
      cleanup: { status: cleanupStatus({ supported: false }) },
    });
    expect(screen.getByTestId("database-cleanup-unsupported")).toBeTruthy();
    expect(screen.queryByTestId(ID.analyze)).toBeNull();
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.queryByTestId(ID.scheduleOpen)).toBeNull();
    unsupported.unmount();

    renderView({
      auth: CLEANUP_MEMBER_AUTH,
      isAdmin: false,
      cleanup: {
        status: cleanupStatus({
          active: {
            id: "run-1",
            kind: "cleanup",
            state: "running",
            phase: "removing",
            coverage: { complete: false, partial: false, checked: 0 },
          },
        }),
      },
    });
    expect(screen.getByTestId("database-cleanup-member-note")).toBeTruthy();
    expect(screen.getByTestId("database-cleanup-member-progress").textContent).toContain(
      "removing",
    );
    expect(screen.queryByTestId(ID.analyze)).toBeNull();
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.queryByTestId(ID.scheduleOpen)).toBeNull();
    expect(screen.getByTestId(ID.detailsButton)).toBeTruthy();
  });
});

describe("single current estimate", () => {
  it("keeps the previous run receipt secondary to the current estimate", () => {
    const status = readyCleanupStatus({
      run: terminalRun({ preview_id: "previous-preview" }),
    });
    renderView({ cleanup: { status } });

    const analysis = screen.getByTestId("database-cleanup-analysis");
    const previousResult = screen.getByTestId("database-cleanup-last-result");
    expect(
      analysis.compareDocumentPosition(previousResult) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBe(Node.DOCUMENT_POSITION_FOLLOWING);
    expect((previousResult as HTMLDetailsElement).open).toBe(false);
    expectDisabled(ID.review, false);
    expect(screen.getByTestId("cleanup-run-receipt").closest("details")).toBe(previousResult);
  });

  it("disables review after selection edits and drops a late successful response", () => {
    const current = cleanupController({ status: readyCleanupStatus() });
    const stats = cleanupStats();
    const view = () => (
      <CleanupTestProviders>
        <DatabaseCleanupView cleanup={current} stats={stats} isAdmin onManageBackups={vi.fn()} />
      </CleanupTestProviders>
    );
    const { rerender } = render(view());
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
    rerender(view());
    expect(screen.getByTestId(ID.analysisState).textContent).toBe(
      "Selection changed. Analyze again.",
    );
    expectDisabled(ID.review);
    expect(screen.queryByTestId("database-cleanup-category-estimate-tool_payloads")).toBeNull();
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
    expectDisabled(ID.review);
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
    expectDisabled(ID.analyze);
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

describe("storage controls", () => {
  it("opens logical-only details, retries, and keeps the size warning per user and database", async () => {
    const status = readyCleanupStatus({
      storage: {
        ...readyCleanupStatus().storage,
        logical_only: true,
        physical_breakdown_available: false,
        sources: [
          measuredSource("database", 2 * 1024 ** 3),
          measuredSource("wal", 16 * 1024 ** 2),
          { key: "backups", status: "unavailable" },
          measuredSource("recovery", 0),
        ],
      },
    });
    const result = renderView({
      cleanup: { status },
      stats: {
        database: cleanupDatabaseStats({
          logical_stats_state: "unavailable",
          metadata_stale: true,
        }),
      },
    });
    fireEvent.click(screen.getByTestId(ID.detailsButton));
    const dialog = await screen.findByTestId(ID.detailsDialog);
    expect(within(dialog).getByTestId("system-db-driver").textContent).toBe("SQLite");
    expect(within(dialog).getByTestId("system-db-path").textContent).toBe("/data/kandev.db");
    expect(within(dialog).getByTestId("system-db-wal-info")).toBeTruthy();
    expect(within(dialog).getByTestId("database-cleanup-storage-kind").textContent).toBe(
      "Logical sizes only. Physical attribution is unavailable on this database.",
    );
    expect(within(dialog).getByTestId("system-db-metadata-stale")).toBeTruthy();
    fireEvent.click(within(dialog).getByTestId("system-db-logical-stats-retry"));
    expect(result.stats.retry).toHaveBeenCalled();

    fireEvent.change(within(dialog).getByTestId("database-cleanup-size-warning-input"), {
      target: { value: "1.5" },
    });
    fireEvent.click(within(dialog).getByTestId("database-cleanup-size-warning-save"));
    expect(screen.getByTestId("database-cleanup-size-warning-active").textContent).toContain(
      "1.5 GiB",
    );
    result.unmount();

    const remounted = renderView({ cleanup: { status } });
    expect(screen.getByTestId("database-cleanup-size-warning-active")).toBeTruthy();
    fireEvent.click(screen.getByTestId("database-cleanup-size-warning-disable"));
    expect(screen.queryByTestId("database-cleanup-size-warning-active")).toBeNull();
    expect(screen.getByTestId("database-cleanup-set-size-warning")).toBeTruthy();
    remounted.unmount();

    const memberRender = renderView({ auth: CLEANUP_MEMBER_AUTH, cleanup: { status } });
    expect(screen.getByTestId("database-cleanup-set-size-warning")).toBeTruthy();
    memberRender.unmount();

    const setup = renderView({ cleanup: { status } });
    fireEvent.click(screen.getByTestId(ID.detailsButton));
    fireEvent.change(screen.getByTestId("database-cleanup-size-warning-input"), {
      target: { value: "1" },
    });
    fireEvent.click(screen.getByTestId("database-cleanup-size-warning-save"));
    setup.unmount();

    const otherDb = {
      ...cleanupStatus().storage,
      database: cleanupDatabaseStats({ path: "/data/other.db" }),
      sources: [
        measuredSource("database", 2 * 1024 ** 3),
        measuredSource("wal", 16 * 1024 ** 2),
        measuredSource("backups", 1024 ** 2),
        measuredSource("recovery", 0),
      ],
    };
    renderView({
      cleanup: { status: cleanupStatus({ storage: otherDb }) },
      stats: { database: cleanupDatabaseStats({ path: "/data/other.db" }) },
    });
    expect(screen.getByTestId("database-cleanup-set-size-warning")).toBeTruthy();
  });
});

describe("storage controls: editing", () => {
  it("edits custom category ages and wider scope while invalidating review", async () => {
    const { controller } = renderView({ cleanup: { status: readyCleanupStatus() } });
    expectDisabled(ID.review, false);
    fireEvent.click(screen.getByTestId(ID.customTrigger));
    const dialog = await screen.findByTestId(ID.customDialog);
    fireEvent.change(within(dialog).getByTestId(ID.customAgeTool), { target: { value: "5" } });
    fireEvent.click(within(dialog).getByTestId(ID.customApply));
    expectDisabled(ID.review);
    expect(screen.getByTestId(ID.categoryTool).closest("label")?.textContent).toContain("5 days");

    fireEvent.click(screen.getByTestId("database-cleanup-scope"));
    const inactive = await screen.findByRole("option", { name: "Any inactive task" });
    fireEvent.click(inactive);
    expect(screen.getByTestId("database-cleanup-inactive-warning").textContent).toContain(
      "unfinished tasks",
    );
    expect(controller.analyze).not.toHaveBeenCalled();
  });
});

describe("storage controls: details freshness", () => {
  it("uses the newer database sample from cleanup status over stale stats", async () => {
    const statusSample = cleanupDatabaseStats({
      path: "/data/fresh.db",
      sampled_at: "2026-12-18T10:05:00Z",
      generation: 2,
    });
    const olderStats = cleanupDatabaseStats({
      path: "/data/stale.db",
      sampled_at: "2026-12-18T10:00:00Z",
      generation: 1,
    });
    renderView({
      cleanup: {
        status: cleanupStatus({
          storage: { ...cleanupStatus().storage, database: statusSample },
        }),
      },
      stats: { database: olderStats },
    });
    fireEvent.click(screen.getByTestId(ID.detailsButton));
    const dialog = await screen.findByTestId(ID.detailsDialog);
    expect(within(dialog).getByTestId("system-db-path").textContent).toBe("/data/fresh.db");
  });

  it("keeps a newer stats sample and refreshes stats when a tracked run settles", async () => {
    const statusSample = cleanupDatabaseStats({
      path: "/data/older-status.db",
      sampled_at: "2026-12-18T10:00:00Z",
      generation: 1,
    });
    const newerStats = cleanupDatabaseStats({
      path: "/data/newer-stats.db",
      sampled_at: "2026-12-18T10:05:00Z",
      generation: 2,
    });
    const result = renderView({
      cleanup: {
        acceptedKind: "run",
        acceptedOperationId: "run-1",
        status: cleanupStatus({
          run: terminalRun({ id: "run-1", state: "succeeded" }),
          storage: { ...cleanupStatus().storage, database: statusSample },
        }),
      },
      stats: { database: newerStats },
    });
    await waitFor(() => expect(result.stats.reload).toHaveBeenCalledTimes(1));
    fireEvent.click(screen.getByTestId(ID.detailsButton));
    const dialog = await screen.findByTestId(ID.detailsDialog);
    expect(within(dialog).getByTestId("system-db-path").textContent).toBe("/data/newer-stats.db");
  });
});
