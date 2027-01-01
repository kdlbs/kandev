import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { cleanupDatabaseStats, cleanupStats } from "./cleanup-test-fixtures";
import { DatabaseStatsCard } from "./database-stats-card";

const mocks = vi.hoisted(() => ({
  vacuumDatabase: vi.fn(),
  optimizeDatabase: vi.fn(),
}));

vi.mock("@/lib/api/domains/system-api", () => ({
  vacuumDatabase: mocks.vacuumDatabase,
  optimizeDatabase: mocks.optimizeDatabase,
}));
vi.mock("./job-progress-indicator", () => ({ JobProgressIndicator: () => null }));
vi.mock("./factory-reset-dialog", () => ({
  FactoryResetDialog: ({ open }: { open: boolean }) =>
    open ? <div data-testid="reset-open" /> : null,
}));

const VACUUM = "system-vacuum-button";
const OPTIMIZE = "system-optimize-button";
const RESET = "system-factory-reset-button";

beforeEach(() => {
  vi.resetAllMocks();
  mocks.vacuumDatabase.mockResolvedValue({ job_id: "vacuum-job" });
  mocks.optimizeDatabase.mockResolvedValue({ job_id: "optimize-job" });
});

afterEach(cleanup);

function renderCard(stats = cleanupStats({ database: cleanupDatabaseStats() }), isAdmin = true) {
  return render(
    <TooltipProvider>
      <DatabaseStatsCard stats={stats} isAdmin={isAdmin} />
    </TooltipProvider>,
  );
}

describe("DatabaseStatsCard maintenance", () => {
  it("keeps maintenance and danger controls available for SQLite and runs actions", async () => {
    const stats = cleanupStats({ database: cleanupDatabaseStats() });
    renderCard(stats);
    expect(screen.getByTestId("system-database-card")).toBeTruthy();
    expect(screen.getByTestId(VACUUM)).toBeTruthy();
    expect(screen.getByTestId(OPTIMIZE)).toBeTruthy();
    fireEvent.click(screen.getByTestId(VACUUM));
    await waitFor(() => expect(mocks.vacuumDatabase).toHaveBeenCalled());
    expect(stats.reload).toHaveBeenCalled();
    fireEvent.click(screen.getByTestId(OPTIMIZE));
    await waitFor(() => expect(mocks.optimizeDatabase).toHaveBeenCalled());
    fireEvent.click(screen.getByTestId(RESET));
    expect(screen.getByTestId("reset-open")).toBeTruthy();
  });

  it("keeps the detail surface in the cleanup workspace and reports unsupported engines", () => {
    const stats = cleanupStats({
      database: cleanupDatabaseStats({ driver: "postgres", path: "", size_bytes: 2048 }),
    });
    renderCard(stats);
    expect(screen.queryByTestId(VACUUM)).toBeNull();
    expect(screen.queryByTestId("system-db-path")).toBeNull();
    expect(screen.getByTestId("system-database-maintenance-unavailable").textContent).toContain(
      "PostgreSQL",
    );
  });

  it("hides mutating maintenance controls from read-only members", () => {
    renderCard(cleanupStats({ database: cleanupDatabaseStats() }), false);
    expect(screen.getByTestId("database-maintenance-admin-only")).toBeTruthy();
    expect(screen.queryByTestId(VACUUM)).toBeNull();
    expect(screen.queryByTestId(OPTIMIZE)).toBeNull();
    expect(screen.queryByTestId(RESET)).toBeNull();
  });
});
