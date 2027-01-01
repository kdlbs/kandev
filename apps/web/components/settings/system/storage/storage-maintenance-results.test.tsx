import type { ReactNode } from "react";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { StorageMaintenanceRun, StorageOverviewResponse } from "@/lib/types/system";
import { SettingsSaveProvider } from "../../settings-save-provider";
import { disk, overview, TIMESTAMP } from "./storage-maintenance-test-fixtures";
import { StorageMaintenanceSettings } from "./storage-maintenance-settings";

const mocks = vi.hoisted(() => ({
  useStorageMaintenance: vi.fn(),
  useSystemJob: vi.fn(),
}));
const INTERVAL_TEST_ID = "storage-check-interval";
const SAVE_BUTTON_NAME = "Save changes";
const REVIEW_OPEN_TEST_ID = "storage-review-open";
const ORPHAN_GRACE_TEST_ID = "storage-orphan-grace";
const WORKSPACE_RULE_TRIGGER = "storage-rule-workspaces-trigger";
const REVIEW_GO_OPTION_ID = "storage-review-option-go_cache";
const REVIEW_WORKSPACES_OPTION_ID = "storage-review-option-workspaces";
const REVIEW_CONFIRM_ID = "storage-review-confirm";
const REVIEW_DIALOG_ID = "storage-review-dialog";
const REVIEW_RESULT_ID = "storage-review-result";
const REVIEW_CONTINUE_ID = "storage-review-continue";
const REVIEW_CLOSE_ID = "storage-review-close";
const REVIEW_HISTORY_ID = "storage-review-view-history";
const REVIEW_FREED_ID = "storage-review-freed";
const CLEANUP_JOB_KIND = "storage-cleanup";
const DATA_STATUS_ATTRIBUTE = "data-status";
const SUCCEEDED = "succeeded";
const INCOMPLETE = "incomplete";
let currentRole: "admin" | "member" | undefined;
const currentMode: "disabled" | "setup" | "enabled" = "enabled";

vi.mock("@/components/state-provider", () => ({
  useAppStore: (
    selector: (state: { auth: { mode: string; user?: { role: string } } }) => unknown,
  ) =>
    selector({
      auth: { mode: currentMode, user: currentRole ? { role: currentRole } : undefined },
    }),
}));

vi.mock("@/hooks/domains/system/use-storage-maintenance", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/hooks/domains/system/use-storage-maintenance")>()),
  useStorageMaintenance: mocks.useStorageMaintenance,
}));

vi.mock("@/hooks/domains/system/use-system-jobs", () => ({
  useSystemJob: mocks.useSystemJob,
  useTrackedSystemJob: mocks.useSystemJob,
  useSystemJobs: () => [],
}));

function controller(
  currentOverview: StorageOverviewResponse,
  overrides: Record<string, unknown> = {},
) {
  return {
    overview: currentOverview,
    disk,
    runs: [] as StorageMaintenanceRun[],
    quarantine: [],
    loading: { policy: false, overview: false, disk: false, runs: false, quarantine: false },
    sectionErrors: { policy: null, overview: null, disk: null, runs: null, quarantine: null },
    pendingAction: null,
    persistenceRetrying: false,
    error: null,
    busy: null,
    analysisJob: undefined,
    cleanupJob: undefined,
    deleteJob: undefined,
    analyze: vi.fn(),
    runNow: vi.fn().mockResolvedValue(undefined),
    runAnyway: vi.fn().mockResolvedValue(undefined),
    save: vi.fn().mockResolvedValue(undefined),
    adopt: vi.fn(),
    restore: vi.fn(),
    permanentlyDelete: vi.fn(),
    clearEligible: vi.fn(),
    forceClearAll: vi.fn(),
    clearBusy: vi.fn(),
    reload: vi.fn(),
    ...overrides,
  };
}

function Providers({ children }: { children: ReactNode }) {
  return (
    <SettingsSaveProvider>
      <TooltipProvider>{children}</TooltipProvider>
    </SettingsSaveProvider>
  );
}

function renderPage(
  currentOverview: StorageOverviewResponse = overview,
  overrides: Record<string, unknown> = {},
) {
  const currentController = controller(currentOverview, overrides);
  mocks.useStorageMaintenance.mockReturnValue(currentController);
  render(<StorageMaintenanceSettings />, { wrapper: Providers });
  return currentController;
}

function reviewFooterActionIds(): Array<string | null> {
  return Array.from(screen.getByTestId("storage-review-footer").querySelectorAll("button")).map(
    (button) => button.getAttribute("data-testid"),
  );
}

const failedRun: StorageMaintenanceRun = {
  id: "run-failed",
  trigger: "manual",
  state: "failed",
  settings_snapshot: overview.settings,
  result: {
    go_cache: {
      result: { reclaimed_bytes: 0, partial: true, errors: ["future_code"] },
      error: "unexpected cleanup failure",
    },
  },
  message: "go_cache: unexpected cleanup failure",
  started_at: TIMESTAMP,
};

afterEach(cleanup);
beforeEach(() => {
  currentRole = "admin";
});

describe("StorageMaintenanceSettings skipped and metadata outcomes", () => {
  it("keeps review open with an incomplete outcome when a succeeded job skipped the selection", async () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    mocks.useSystemJob.mockReturnValue(undefined);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    await waitFor(() => expect(current.runNow).toHaveBeenCalledWith(["go_cache"]));
    const job = {
      id: "run-skipped",
      kind: CLEANUP_JOB_KIND,
      state: SUCCEEDED,
      result: {
        go_cache: {
          result: { reclaimed_bytes: 0, partial: true, errors: ["entry_limit_reached"] },
        },
        skipped_providers: { go_cache: { reason: "activity_busy" } },
      },
      started_at: TIMESTAMP,
    };
    current.cleanupJob = job as never;
    mocks.useSystemJob.mockReturnValue(job);
    rendered.rerender(<StorageMaintenanceSettings />);
    expect(screen.getByTestId(REVIEW_DIALOG_ID)).toBeTruthy();
    expect(screen.getByTestId(REVIEW_RESULT_ID).getAttribute(DATA_STATUS_ATTRIBUTE)).toBe(
      INCOMPLETE,
    );
  });

  it("shows a succeeded result when a job carries metadata beside providers", async () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    mocks.useSystemJob.mockReturnValue(undefined);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    await waitFor(() => expect(current.runNow).toHaveBeenCalledWith(["go_cache"]));
    const job = {
      id: "run-metadata",
      kind: CLEANUP_JOB_KIND,
      state: SUCCEEDED,
      result: {
        run_id: "run-metadata",
        state: SUCCEEDED,
        go_cache: { result: { reclaimed_bytes: 1024 } },
      },
      started_at: TIMESTAMP,
    };
    current.cleanupJob = job as never;
    mocks.useSystemJob.mockReturnValue(job);
    rendered.rerender(<StorageMaintenanceSettings />);
    await waitFor(() => expect(screen.getByTestId(REVIEW_RESULT_ID)).toBeTruthy());
    expect(screen.getByTestId(REVIEW_RESULT_ID).getAttribute(DATA_STATUS_ATTRIBUTE)).toBe(
      SUCCEEDED,
    );
    expect(screen.queryByTestId(REVIEW_GO_OPTION_ID)).toBeNull();
    expect(reviewFooterActionIds()).toEqual([REVIEW_HISTORY_ID, REVIEW_CLOSE_ID]);
  });

  it("prefers terminal job evidence over a nonterminal stored row and shows zero freed bytes", async () => {
    let current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    mocks.useSystemJob.mockReturnValue(undefined);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    await waitFor(() => expect(current.runNow).toHaveBeenCalledTimes(1));

    const job = {
      id: "run-terminal-job",
      kind: CLEANUP_JOB_KIND,
      state: SUCCEEDED,
      result: { run_id: "run-terminal-job", go_cache: { result: { reclaimed_bytes: 0 } } },
      started_at: TIMESTAMP,
    };
    const runningRun: StorageMaintenanceRun = {
      id: "run-terminal-job",
      trigger: "manual",
      state: "running",
      settings_snapshot: overview.settings,
      result: { go_cache: { result: { reclaimed_bytes: 8 * 1024 ** 3 } } },
      message: "Still cleaning",
      started_at: TIMESTAMP,
    };
    current = { ...current, cleanupJob: job as never, runs: [runningRun] };
    mocks.useStorageMaintenance.mockReturnValue(current);
    mocks.useSystemJob.mockReturnValue(job);
    rendered.rerender(<StorageMaintenanceSettings />);

    await waitFor(() => expect(screen.getByTestId(REVIEW_RESULT_ID)).toBeTruthy());
    expect(screen.getByTestId(REVIEW_RESULT_ID).getAttribute(DATA_STATUS_ATTRIBUTE)).toBe(
      SUCCEEDED,
    );
    expect(screen.getByTestId(REVIEW_FREED_ID).textContent).toBe("Freed 0 GB");
  });
});

describe("StorageMaintenanceSettings review guard behavior", () => {
  it("invalidates a pending review once when its saved inputs change", async () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    mocks.useSystemJob.mockReturnValue(undefined);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    await waitFor(() => expect(current.runNow).toHaveBeenCalledTimes(1));

    current.overview = {
      ...overview,
      settings: { ...overview.settings, check_interval_hours: 12 },
    };
    mocks.useStorageMaintenance.mockReturnValue(current);
    rendered.rerender(<StorageMaintenanceSettings />);

    expect((await screen.findByTestId("storage-review-blocked-reason")).textContent).toContain(
      "Cleanup options changed. Close and review again.",
    );
    expect(current.runNow).toHaveBeenCalledTimes(1);
  });

  it("blocks Run anyway while storage policy edits are dirty", async () => {
    const current = renderPage(overview, {
      busy: {
        resources: [{ kind: "task", label: "a task is active" }],
        forceAvailable: true,
        resourceSelection: ["go_cache"],
      },
    });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(WORKSPACE_RULE_TRIGGER));
    fireEvent.change(screen.getByTestId(ORPHAN_GRACE_TEST_ID), { target: { value: "200" } });

    fireEvent.click(screen.getByTestId("storage-review-run-anyway"));

    expect(current.runAnyway).not.toHaveBeenCalled();
  });
});

describe("StorageMaintenanceSettings Continue behavior", () => {
  it("uses the retained job result before history refresh and continues only once", async () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    mocks.useSystemJob.mockReturnValue(undefined);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    await waitFor(() => expect(current.runNow).toHaveBeenCalledTimes(1));

    const job = {
      id: "run-incomplete",
      kind: CLEANUP_JOB_KIND,
      state: "failed",
      result: {
        go_cache: {
          result: {
            reclaimed_bytes: 30.5 * 1024 ** 3,
            bytes_after: 85.7 * 1024 ** 3,
            reason: "cleanup_time_limit",
            can_continue: true,
          },
        },
      },
      started_at: TIMESTAMP,
    };
    current.cleanupJob = job as never;
    mocks.useSystemJob.mockReturnValue(job);
    rendered.rerender(<StorageMaintenanceSettings />);

    await waitFor(() =>
      expect(screen.getByTestId(REVIEW_RESULT_ID).getAttribute(DATA_STATUS_ATTRIBUTE)).toBe(
        INCOMPLETE,
      ),
    );
    expect(screen.getByTestId("storage-review-freed").textContent).toBe("Freed 30.5 GB");
    expect(screen.queryByTestId(REVIEW_GO_OPTION_ID)).toBeNull();
    expect(screen.queryByTestId("storage-review-permanent-notice")).toBeNull();
    expect(screen.getByTestId(REVIEW_CONTINUE_ID)).toBeTruthy();
    expect(reviewFooterActionIds()).toEqual([
      REVIEW_HISTORY_ID,
      REVIEW_CLOSE_ID,
      REVIEW_CONTINUE_ID,
    ]);

    current.runNow.mockClear();
    const continueButton = screen.getByTestId(REVIEW_CONTINUE_ID);
    fireEvent.click(continueButton);
    fireEvent.click(continueButton);
    await waitFor(() => expect(current.runNow).toHaveBeenCalledTimes(1));
    expect(current.runNow).toHaveBeenCalledWith(["go_cache"]);
  });

  it("returns to review and blocks Continue when saved policy changes", async () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    mocks.useSystemJob.mockReturnValue(undefined);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    await waitFor(() => expect(current.runNow).toHaveBeenCalledTimes(1));

    const job = {
      id: "run-policy-change",
      kind: CLEANUP_JOB_KIND,
      state: "failed",
      result: {
        go_cache: {
          result: {
            reclaimed_bytes: 30.5 * 1024 ** 3,
            bytes_after: 85.7 * 1024 ** 3,
            reason: "cleanup_time_limit",
            can_continue: true,
          },
        },
      },
      started_at: TIMESTAMP,
    };
    current.cleanupJob = job as never;
    mocks.useSystemJob.mockReturnValue(job);
    rendered.rerender(<StorageMaintenanceSettings />);
    await waitFor(() => expect(screen.getByTestId(REVIEW_CONTINUE_ID)).toBeTruthy());

    current.overview = {
      ...overview,
      settings: {
        ...overview.settings,
        check_interval_hours: overview.settings.check_interval_hours + 1,
      },
    };
    mocks.useStorageMaintenance.mockReturnValue(current);
    rendered.rerender(<StorageMaintenanceSettings />);

    await waitFor(() =>
      expect((screen.getByTestId(INTERVAL_TEST_ID) as HTMLInputElement).value).toBe("25"),
    );
    await waitFor(() => expect(screen.queryByTestId(REVIEW_RESULT_ID)).toBeNull());
    expect(screen.queryByTestId(REVIEW_CONTINUE_ID)).toBeNull();
    expect(screen.getByTestId("storage-review-blocked-reason").textContent).toContain(
      "Cleanup options changed.",
    );
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    expect(current.runNow).toHaveBeenCalledTimes(1);
  });
});

describe("StorageMaintenanceSettings stored outcome refresh", () => {
  it("replaces a job outcome from its matching stored run and keeps that result if the row disappears", async () => {
    let current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    mocks.useSystemJob.mockReturnValue(undefined);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    await waitFor(() => expect(current.runNow).toHaveBeenCalledTimes(1));

    const job = {
      id: "run-refresh",
      kind: CLEANUP_JOB_KIND,
      state: "failed",
      result: {
        go_cache: {
          result: {
            reclaimed_bytes: 1 * 1024 ** 3,
            partial: true,
            errors: ["entry_delete_failed"],
          },
          error: "entry_delete_failed",
        },
      },
      message: "go_cache: entry_delete_failed",
      started_at: TIMESTAMP,
    };
    current = { ...current, cleanupJob: job as never };
    mocks.useSystemJob.mockReturnValue(job);
    mocks.useStorageMaintenance.mockReturnValue(current);
    rendered.rerender(<StorageMaintenanceSettings />);
    await waitFor(() =>
      expect(screen.getByTestId(REVIEW_RESULT_ID).getAttribute(DATA_STATUS_ATTRIBUTE)).toBe(
        "partial",
      ),
    );

    const successfulRun: StorageMaintenanceRun = {
      id: "run-refresh",
      trigger: "manual",
      state: SUCCEEDED,
      settings_snapshot: overview.settings,
      result: { go_cache: { result: { reclaimed_bytes: 2 * 1024 ** 3, bytes_after: 0 } } },
      message: "",
      started_at: TIMESTAMP,
    };
    current = { ...current, runs: [successfulRun] };
    mocks.useStorageMaintenance.mockReturnValue(current);
    rendered.rerender(<StorageMaintenanceSettings />);
    await waitFor(() =>
      expect(screen.getByTestId(REVIEW_RESULT_ID).getAttribute(DATA_STATUS_ATTRIBUTE)).toBe(
        SUCCEEDED,
      ),
    );
    expect(screen.getByTestId(REVIEW_FREED_ID).textContent).toBe("Freed 2 GB");

    current = { ...current, runs: [] };
    mocks.useStorageMaintenance.mockReturnValue(current);
    rendered.rerender(<StorageMaintenanceSettings />);
    expect(screen.getByTestId(REVIEW_RESULT_ID).getAttribute(DATA_STATUS_ATTRIBUTE)).toBe(
      SUCCEEDED,
    );
    expect(screen.getByTestId(REVIEW_FREED_ID).textContent).toBe("Freed 2 GB");
  });
});

describe("StorageMaintenanceSettings History recovery", () => {
  it("opens Review from History with only Go selected and does not start cleanup", () => {
    const current = controller(overview, {
      runs: [
        {
          id: "history-continue",
          trigger: "manual",
          state: "succeeded",
          settings_snapshot: overview.settings,
          result: {
            go_cache: {
              result: {
                reclaimed_bytes: 30.5 * 1024 ** 3,
                bytes_after: 85.7 * 1024 ** 3,
                reason: "cleanup_time_limit",
                can_continue: true,
              },
            },
          },
          message: "",
          started_at: TIMESTAMP,
        },
      ],
    });
    mocks.useStorageMaintenance.mockReturnValue(current);
    render(<StorageMaintenanceSettings />, { wrapper: Providers });

    fireEvent.click(screen.getByTestId("storage-run-history").querySelector("button")!);
    fireEvent.click(screen.getByTestId("storage-run-continue-history-continue"));
    expect((screen.getByTestId(REVIEW_GO_OPTION_ID) as HTMLInputElement).checked).toBe(true);
    expect((screen.getByTestId(REVIEW_WORKSPACES_OPTION_ID) as HTMLInputElement).checked).toBe(
      false,
    );
    expect(current.runNow).not.toHaveBeenCalled();
  });

  it("shows partial and failed outcomes with history and close recovery actions", () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    current.cleanupJob = {
      id: "run-failed",
      kind: CLEANUP_JOB_KIND,
      state: "failed",
      started_at: TIMESTAMP,
    } as never;
    Object.assign(current, { runs: [failedRun] });
    mocks.useStorageMaintenance.mockReturnValue(current);
    rendered.rerender(<StorageMaintenanceSettings />);
    expect(screen.getByTestId(REVIEW_HISTORY_ID)).toBeTruthy();
    expect(screen.getByTestId("storage-review-outcome").textContent).toContain("failed");
    expect(reviewFooterActionIds()).toEqual([REVIEW_CLOSE_ID, REVIEW_HISTORY_ID]);
  });
});

describe("StorageMaintenanceSettings shared policy save", () => {
  it("rejects an invalid custom interval, reveals and focuses it, then saves after correction", async () => {
    const editable = { ...overview, settings: { ...overview.settings, enabled: true } };
    const current = renderPage(editable);
    fireEvent.change(screen.getByTestId(INTERVAL_TEST_ID), { target: { value: "0" } });
    fireEvent.click(screen.getByRole("button", { name: SAVE_BUTTON_NAME }));
    await waitFor(() => expect(current.save).not.toHaveBeenCalled());
    await waitFor(() => expect(document.activeElement).toBe(screen.getByTestId(INTERVAL_TEST_ID)));
    const interval = screen.getByTestId(INTERVAL_TEST_ID);
    expect(interval.getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByText("Choose 1 to 168 hours.")).toBeTruthy();

    fireEvent.change(interval, { target: { value: "12" } });
    fireEvent.click(screen.getByRole("button", { name: SAVE_BUTTON_NAME }));
    await waitFor(() =>
      expect(current.save).toHaveBeenCalledWith(
        { ...editable.settings, check_interval_hours: 12 },
        undefined,
      ),
    );
  });

  it("saves a preset through the shared bar changing only timing fields", async () => {
    const editable = {
      ...overview,
      settings: {
        ...overview.settings,
        enabled: true,
        check_interval_hours: 24,
        idle_for_minutes: 10,
        orphan_grace_hours: 168,
        quarantine_retention_hours: 168,
      },
    };
    const current = renderPage(editable);
    fireEvent.click(screen.getByTestId("storage-preset-balanced"));
    fireEvent.click(screen.getByRole("button", { name: SAVE_BUTTON_NAME }));
    await waitFor(() =>
      expect(current.save).toHaveBeenCalledWith(
        {
          ...editable.settings,
          check_interval_hours: 1,
          idle_for_minutes: 10,
          orphan_grace_hours: 72,
          quarantine_retention_hours: 168,
        },
        undefined,
      ),
    );
  });
});

describe("StorageMaintenanceSettings detected Go cache", () => {
  it("selects and confirms the detected Go cache when management is enabled", async () => {
    const detectedPath = "/home/dev/.cache/go-build";
    const editable = {
      ...overview,
      settings: {
        ...overview.settings,
        go_cache: { ...overview.settings.go_cache, enabled: false, adopted_path: "" },
      },
      capabilities: { ...overview.capabilities, detected_go_cache_path: detectedPath },
    };
    const current = renderPage(editable);
    fireEvent.click(screen.getByTestId("storage-rule-go-cache-trigger"));
    fireEvent.click(screen.getByTestId("storage-go-cache-enabled"));
    fireEvent.click(screen.getByRole("button", { name: SAVE_BUTTON_NAME }));

    await waitFor(() =>
      expect(current.save).toHaveBeenCalledWith(
        {
          ...editable.settings,
          go_cache: {
            ...editable.settings.go_cache,
            enabled: true,
            adopted_path: detectedPath,
          },
        },
        { detectedGoCachePath: detectedPath },
      ),
    );
  });

  it("keeps an unsaved detected cache choice when policy refresh returns the same offer", async () => {
    const detectedPath = "/home/dev/.cache/go-build";
    const editable = {
      ...overview,
      settings: {
        ...overview.settings,
        go_cache: { ...overview.settings.go_cache, enabled: false, adopted_path: "" },
      },
      capabilities: { ...overview.capabilities, detected_go_cache_path: detectedPath },
    };
    const current = controller(editable);
    mocks.useStorageMaintenance.mockReturnValue(current);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId("storage-rule-go-cache-trigger"));
    fireEvent.click(screen.getByTestId("storage-go-cache-enabled"));

    current.overview = {
      ...editable,
      capabilities: { ...editable.capabilities, detected_go_cache_path: detectedPath },
    };
    mocks.useStorageMaintenance.mockReturnValue(current);
    rendered.rerender(<StorageMaintenanceSettings />);

    await waitFor(() =>
      expect(screen.getByTestId("storage-go-cache-path-choice").textContent).toContain(
        detectedPath,
      ),
    );
    expect(screen.getByText("Uses the cache that Go already has on this machine.")).toBeTruthy();
    expect(screen.queryByTestId("storage-go-cache-use-detected")).toBeNull();
  });
});

describe("StorageMaintenanceSettings adopted cache path", () => {
  it("rebases an adopted Go cache path into a dirty draft before shared save", async () => {
    const editable = { ...overview, settings: { ...overview.settings, enabled: true } };
    const current = controller(editable);
    mocks.useStorageMaintenance.mockReturnValue(current);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(WORKSPACE_RULE_TRIGGER));
    fireEvent.change(screen.getByTestId(ORPHAN_GRACE_TEST_ID), { target: { value: "200" } });
    const adoptedPath = "/mnt/shared/go-build";
    current.overview = {
      ...editable,
      settings: {
        ...editable.settings,
        go_cache: { ...editable.settings.go_cache, adopted_path: adoptedPath },
      },
    };
    mocks.useStorageMaintenance.mockReturnValue(current);
    rendered.rerender(<StorageMaintenanceSettings />);
    fireEvent.click(screen.getByRole("button", { name: SAVE_BUTTON_NAME }));
    await waitFor(() =>
      expect(current.save).toHaveBeenCalledWith(
        {
          ...current.overview.settings,
          orphan_grace_hours: 200,
        },
        undefined,
      ),
    );
  });
});
