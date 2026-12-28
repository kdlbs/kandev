import { useState } from "react";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { DatabaseCleanupController } from "@/hooks/domains/system/use-database-cleanup";
import type { DatabaseStatsQueryResult } from "@/hooks/domains/system/use-database-stats";
import {
  CLEANUP_ADMIN_AUTH,
  CLEANUP_MEMBER_AUTH,
  CleanupTestProviders,
  cleanupController,
  cleanupDatabaseStats,
  cleanupStats,
  cleanupStatus,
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
  options: "database-cleanup-options-toggle",
  warningActive: "database-cleanup-size-warning-active",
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
    expect(screen.queryByTestId("database-cleanup-extras")).toBeNull();
    fireEvent.click(screen.getByTestId(ID.detailsButton));
    expect(screen.getByTestId("database-cleanup-value-recovery").textContent).toBe("0 B");
    expect(screen.getByTestId("database-cleanup-value-reusable").textContent).toBe("128.0 MB");
    expect(screen.getByTestId("database-cleanup-growth").textContent).toMatch(/Grew 1\.0 MB/);
    expect(screen.getByTestId("database-cleanup-updated").textContent).toContain("12/18/26");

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

    fireEvent.click(screen.getByTestId(ID.options));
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
    expect(screen.queryByTestId(ID.warningActive)).toBeNull();
    remounted.unmount();

    const memberRender = renderView({ auth: CLEANUP_MEMBER_AUTH, cleanup: { status } });
    expect(screen.queryByTestId(ID.warningActive)).toBeNull();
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
    expect(screen.queryByTestId(ID.warningActive)).toBeNull();
  });
});

describe("storage controls: editing", () => {
  it("leaves out a category that cannot be selected instead of explaining it", () => {
    const status = readyCleanupStatus();
    renderView({
      cleanup: {
        status: {
          ...status,
          capabilities: [
            { id: "cleanup_jobs", group: "standard", available: false, reason: "schema_missing" },
          ],
        },
      },
    });
    fireEvent.click(screen.getByTestId(ID.options));
    expect(screen.getByTestId(ID.categoryTool)).toBeTruthy();
    expect(screen.queryByTestId(ID.categoryJobDetails)).toBeNull();
    expect(screen.getByTestId("database-cleanup-card").textContent).not.toContain("schema_missing");
  });

  it("edits custom category ages and wider scope while invalidating review", async () => {
    const { controller } = renderView({ cleanup: { status: readyCleanupStatus() } });
    expectDisabled(ID.review, false);
    expect(screen.queryByTestId("database-cleanup-categories")).toBeNull();
    expect(screen.getByTestId(ID.options).textContent).toBe("Options");
    fireEvent.click(screen.getByTestId(ID.options));
    fireEvent.click(screen.getByTestId(ID.customTrigger));
    const dialog = await screen.findByTestId(ID.customDialog);
    fireEvent.change(within(dialog).getByTestId(ID.customAgeTool), { target: { value: "5" } });
    fireEvent.click(within(dialog).getByTestId(ID.customApply));
    expect(screen.queryByTestId(ID.review)).toBeNull();
    expect(screen.getByTestId(ID.categoryTool).closest("label")?.textContent).toContain("5 days");

    fireEvent.click(screen.getByTestId("database-cleanup-scope"));
    const inactive = await screen.findByRole("option", { name: "Any inactive task" });
    fireEvent.click(inactive);
    expect(screen.getByTestId("database-cleanup-inactive-warning").textContent).toContain(
      "unfinished tasks",
    );
    expect(screen.getByTestId(ID.options).textContent).toContain("Options: ");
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
