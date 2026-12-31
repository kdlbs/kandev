import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import {
  CleanupTestProviders,
  cleanupController,
  cleanupStats,
  cleanupStatus,
} from "./cleanup-test-fixtures";
import { DatabaseCleanupView } from "./database-cleanup";

beforeEach(() => {
  window.localStorage.clear();
});

afterEach(() => {
  cleanup();
  window.localStorage.clear();
});

describe("legacy schedule rows", () => {
  it("omits an empty category field for an active rule without categories", () => {
    render(
      <CleanupTestProviders>
        <DatabaseCleanupView
          cleanup={cleanupController({
            status: cleanupStatus({
              schedule: {
                revision: 3,
                enabled: false,
                preparation_state: "none",
                rules: [
                  {
                    id: "legacy-empty",
                    source: "tool_payload_retention",
                    scope: "inactive",
                    age: { value: 2, unit: "weeks" },
                    categories: [],
                    enabled: true,
                    next_due_at: "2026-12-20T10:00:00Z",
                  },
                ],
              },
            }),
          })}
          stats={cleanupStats()}
          isAdmin
          onManageBackups={vi.fn()}
        />
      </CleanupTestProviders>,
    );
    const row = screen.getByTestId("cleanup-schedule-rule-legacy-empty");
    expect(row.textContent).toContain("History compaction");
    expect(row.textContent).toContain("Next check:");
    expect(row.querySelector("p")).toBeNull();
    expect(screen.getByTestId("database-cleanup-schedule-state").textContent).toBe("On");
    expect(screen.queryByTestId("cleanup-schedule-paused")).toBeNull();
  });
});
