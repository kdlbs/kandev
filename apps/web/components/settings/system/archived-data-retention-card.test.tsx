import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { SettingsSaveContributor } from "@/components/settings/settings-save-provider";
import { StateProvider } from "@/components/state-provider";
import { SystemInfoQueryProvider } from "@/components/system-info-query-provider";
import * as api from "@/lib/api/domains/archived-data-retention-api";
import type { ArchivedDataRetentionStatus } from "@/lib/types/archived-data-retention";
import { ArchivedDataRetentionCard } from "./archived-data-retention-card";

vi.mock("@/lib/api/domains/archived-data-retention-api");
let contributor: SettingsSaveContributor | null = null;
vi.mock("@/components/settings/settings-save-provider", () => ({
  useSettingsSaveContributor: (value: SettingsSaveContributor) => {
    contributor = value;
  },
}));

const AUTH = {
  mode: "enabled" as const,
  authenticated: true,
  user: {
    id: "user-1",
    email: "user@example.com",
    display_name: "User",
    role: "admin" as const,
    status: "active" as const,
  },
};

const status: ArchivedDataRetentionStatus = {
  supported: true,
  active: false,
  policy: {
    cleanup_snapshots: { enabled: true, age: { days: 30 } },
    message_metadata: { enabled: false, age: { days: 60 } },
    revision: 1,
  },
  preparation: { state: "failed", choice: "skip" },
  last_analysis: {
    id: "analysis-1",
    kind: "analysis",
    state: "partial",
    targets: ["cleanup_snapshots", "message_metadata"],
    results: {
      cleanup_snapshots: {
        rows: 0,
        reduced: 0,
        bytes: 0,
        eligible: 0,
        oversized: 0,
        total_bytes: 0,
        skipped: {},
        complete: true,
      },
      message_metadata: {
        rows: 0,
        reduced: 0,
        bytes: 0,
        eligible: 0,
        oversized: 0,
        total_bytes: 0,
        skipped: {},
        complete: false,
      },
    },
    cutoffs: {
      cleanup_snapshots: "2025-12-01T00:00:00.000Z",
      message_metadata: "2025-10-02T00:00:00.000Z",
    },
    policy_revision: 1,
    started_at: "2026-01-01T00:00:00.000Z",
    finished_at: "2026-01-01T00:01:00.000Z",
  },
};

function renderCard() {
  return render(
    <StateProvider initialState={{ auth: AUTH }}>
      <SystemInfoQueryProvider bootId="archived-retention-card-test">
        <ArchivedDataRetentionCard />
      </SystemInfoQueryProvider>
    </StateProvider>,
  );
}

beforeEach(() => {
  vi.resetAllMocks();
  contributor = null;
  vi.mocked(api.fetchArchivedDataRetention).mockResolvedValue(status);
});

afterEach(cleanup);

it("mounts the card and distinguishes an empty target from an unfinished scan", async () => {
  renderCard();

  await screen.findByTestId("archived-data-retention-card");
  expect(screen.getAllByRole("heading", { name: "History retention" })).toHaveLength(1);
  const completed = screen.getByTestId("archived-data-result-cleanup_snapshots");
  const unfinished = screen.getByTestId("archived-data-result-message_metadata");
  expect(completed.textContent).toContain("Nothing to reduce for this window.");
  expect(unfinished.textContent).toContain("This target scan is incomplete.");
  expect(unfinished.textContent).not.toContain("Nothing to reduce for this window.");
});

it("marks analysis stale when a cutoff timestamp is invalid", async () => {
  vi.mocked(api.fetchArchivedDataRetention).mockResolvedValue({
    ...status,
    last_analysis: {
      ...status.last_analysis!,
      started_at: "2026-04-01T00:00:00.000Z",
      finished_at: new Date().toISOString(),
      cutoffs: {
        cleanup_snapshots: "2026-02-30T00:00:00.000Z",
        message_metadata: "2026-01-31T00:00:00.000Z",
      },
    },
  });
  renderCard();

  expect(await screen.findByText(/This estimate is stale/)).not.toBeNull();
});

it("cancels preparation and preserves the saved target switches", async () => {
  vi.mocked(api.fetchArchivedDataRetention).mockResolvedValue({
    ...status,
    preparation: { state: "pending", choice: "backup" },
  });
  renderCard();
  await screen.findByTestId("archived-data-cancel-preparation");
  const ageInput = screen.getByTestId("archived-data-cleanup_snapshots-age");
  fireEvent.change(ageInput, { target: { value: "31" } });
  await waitFor(() => expect(contributor?.isDirty).toBe(true));
  vi.mocked(api.cancelArchivedDataRetentionPreparation).mockResolvedValue({
    ...status,
    active: false,
    policy: { ...status.policy, revision: 1 },
    preparation: { state: "none", choice: "" },
  });

  fireEvent.click(screen.getByTestId("archived-data-cancel-preparation"));
  await waitFor(() => expect(api.cancelArchivedDataRetentionPreparation).toHaveBeenCalledWith(1));
  await act(async () => {
    await Promise.resolve();
  });
  await waitFor(() => expect(contributor?.isDirty).toBe(false));
});
