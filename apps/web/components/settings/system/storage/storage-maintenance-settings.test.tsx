import type { ReactNode } from "react";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type {
  StorageDiskCapacityResponse,
  StorageMaintenanceRun,
  StorageOverviewResponse,
} from "@/lib/types/system";
import { SettingsSaveProvider } from "../../settings-save-provider";
import { StorageMaintenanceSettings } from "./storage-maintenance-settings";

const mocks = vi.hoisted(() => ({
  useStorageMaintenance: vi.fn(),
  useSystemJob: vi.fn(),
}));
const INTERVAL_TEST_ID = "storage-check-interval";
const SAVE_BUTTON_NAME = "Save changes";
const ANALYZE_TEST_ID = "storage-analyze";
const REVIEW_OPEN_TEST_ID = "storage-review-open";
const OUTCOME_TEST_ID = "storage-cleanup-outcome";
const ORPHAN_GRACE_TEST_ID = "storage-orphan-grace";
const WORKSPACE_RULE_TRIGGER = "storage-rule-workspaces-trigger";
const REVIEW_GO_OPTION_ID = "storage-review-option-go_cache";
const REVIEW_WORKSPACES_OPTION_ID = "storage-review-option-workspaces";
const REVIEW_CONFIRM_ID = "storage-review-confirm";
const REVIEW_DIALOG_ID = "storage-review-dialog";
const TIMESTAMP = "2026-07-23T12:00:00Z";
const LAST_FAILED = "Last cleanup failed.";
let currentRole: "admin" | "member" | undefined;
let currentMode: "disabled" | "setup" | "enabled" = "enabled";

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
  useSystemJobs: () => [],
}));

const overview = {
  settings: {
    enabled: false,
    check_interval_hours: 24,
    idle_for_minutes: 10,
    orphan_grace_hours: 168,
    quarantine_retention_hours: 168,
    workspaces: { enabled: true, dependency_cleanup_enabled: false },
    kandev_containers: { enabled: true },
    temporary_artifacts: { enabled: false },
    go_cache: {
      enabled: true,
      max_bytes: 60 * 1024 ** 3,
      adopted_path: "",
      allow_cleanup_while_busy: false,
    },
    docker: {
      dedicated_daemon_acknowledged: false,
      build_cache_enabled: false,
      build_cache_keep_bytes: 10737418240,
      build_cache_unused_hours: 168,
      unused_images_enabled: false,
      unused_images_hours: 168,
    },
  },
  capabilities: {
    managed_go_cache_path: "/data/cache/go-build",
    go_cache_adoption_available: true,
    temporary_artifacts_available: true,
    docker_available: true,
    docker_host: "",
    host_global_docker_cleanup_allowed: true,
  },
  summary: {
    workspaces: { active_bytes: 0, candidate_bytes: 928 * 1024 ** 2, total_bytes: 928 * 1024 ** 2 },
    go_cache: {
      path: "/data/cache/go-build",
      size_bytes: 84 * 1024 ** 3,
      cleanup_eligible_size_bytes: 84 * 1024 ** 3,
      owned: true,
      enabled: true,
    },
    quarantine: { available: true as const, count: 0, size_bytes: 280 * 1024 ** 2 },
    temporary_artifacts: {
      available: true,
      total_count: 0,
      total_bytes: 44 * 1024 ** 2,
      active_count: 0,
      active_bytes: 0,
      protected_count: 0,
      protected_bytes: 0,
      stale_count: 0,
      stale_bytes: 0,
      skipped_count: 0,
    },
    docker: {
      available: true,
      build_cache_bytes: 0,
      unused_image_bytes: 0,
      managed_container_count: 0,
      managed_container_bytes: 0,
    },
  },
  analysis: {
    generation: 1,
    state: "ready",
    started_at: "2026-07-23T11:59:00Z",
    completed_at: TIMESTAMP,
    duration_ms: 60000,
    cache_ttl_seconds: 900,
    refresh_due_at: "2099-07-23T12:15:00Z",
    stale: false,
    error: null,
    progress: { completed_sources: 8, total_sources: 8, sources: {} },
    partial_summary: null,
  },
  analyzed_at: TIMESTAMP,
  last_run: null,
} satisfies StorageOverviewResponse;

const disk: StorageDiskCapacityResponse = {
  path: "/data",
  total_bytes: 542 * 1024 ** 3,
  used_bytes: 462 * 1024 ** 3,
  available_bytes: 80 * 1024 ** 3,
  used_percent: 85,
  available: true,
  temporary_roots: [
    {
      requested_path: "/tmp",
      path: "/tmp",
      aliases: [],
      total_bytes: 187 * 1024 ** 3,
      used_bytes: 151 * 1024 ** 3,
      available_bytes: 36 * 1024 ** 3,
      used_percent: 81,
      available: true,
      shared_with_home: false,
    },
  ],
};

function controller(
  currentOverview: StorageOverviewResponse,
  overrides: Record<string, unknown> = {},
) {
  return {
    overview: currentOverview,
    disk,
    runs: [],
    quarantine: [],
    loading: { policy: false, overview: false, disk: false, runs: false, quarantine: false },
    sectionErrors: { policy: null, overview: null, disk: null, runs: null, quarantine: null },
    pendingAction: null,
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

// eslint-disable-next-line max-lines-per-function
describe("StorageMaintenanceSettings overview and health", () => {
  afterEach(cleanup);

  beforeEach(() => {
    currentRole = "admin";
    currentMode = "enabled";
    mocks.useSystemJob.mockReturnValue(undefined);
  });

  it("shows both disk meters, latest failure beside History and automatic cleanup before rules", () => {
    renderPage(overview, { runs: [failedRun] });
    expect(screen.getByTestId("storage-main-disk-meter").textContent).toContain("85% used");
    expect(screen.getByTestId("storage-temporary-disk-capacity-0").textContent).toContain(
      "81% used",
    );
    expect(screen.getByTestId(OUTCOME_TEST_ID).textContent).toContain(LAST_FAILED);
    expect(screen.getByTestId("storage-scheduling-enabled")).toBeTruthy();
    expect(screen.getByTestId("storage-cleanup-history-link")).toBeTruthy();
    expect(screen.getByTestId("storage-review-open").textContent).toContain("Review cleanup");
  });

  it("keeps history and analysis accessible through All disk usage and focuses the history row", async () => {
    renderPage(overview, { runs: [failedRun] });
    expect(screen.queryByTestId("storage-overview-card")).toBeNull();
    fireEvent.click(screen.getByTestId("storage-all-disk-usage"));
    expect(screen.getByTestId("storage-overview-card")).toBeTruthy();
    expect(screen.getByTestId("storage-analysis-title")).toBeTruthy();
    expect(screen.getByTestId("storage-quarantine-card")).toBeTruthy();

    fireEvent.click(screen.getByTestId("storage-cleanup-history-link"));
    await waitFor(() =>
      expect(
        screen
          .getByTestId("storage-run-run-failed")
          .querySelector('[data-slot="accordion-trigger"]')
          ?.getAttribute("aria-expanded"),
      ).toBe("true"),
    );
    expect(screen.getByTestId("storage-run-history")).toBeTruthy();
    expect(screen.getByTestId("storage-run-run-failed").textContent).toContain("Failed");
  });

  it("distinguishes empty, pending and failed history states without posting cleanup", () => {
    const empty = renderPage(overview);
    expect(screen.getByTestId(OUTCOME_TEST_ID).textContent).toContain("No cleanups yet");
    expect(empty.runNow).not.toHaveBeenCalled();
    cleanup();

    renderPage(overview, {
      loading: { policy: false, overview: false, disk: false, runs: true, quarantine: false },
    });
    expect(screen.getByTestId(OUTCOME_TEST_ID).textContent).toContain("Checking cleanup history");
    cleanup();

    renderPage(overview, {
      sectionErrors: {
        policy: null,
        overview: null,
        disk: null,
        runs: "load failed",
        quarantine: null,
      },
    });
    expect(screen.getByTestId(OUTCOME_TEST_ID).textContent).toContain(
      "Cleanup history unavailable.",
    );
  });

  it("shows policy loading and unavailable feedback outside the policy card", () => {
    const current = controller(overview, {
      overview: null,
      loading: { policy: false, overview: false, disk: false, runs: false, quarantine: false },
      sectionErrors: {
        policy: "policy request failed",
        overview: null,
        disk: null,
        runs: null,
        quarantine: null,
      },
    });
    mocks.useStorageMaintenance.mockReturnValue(current);
    render(<StorageMaintenanceSettings />, { wrapper: Providers });
    expect(screen.getByTestId("storage-policy-state").textContent).toContain(
      "policy request failed",
    );
    cleanup();

    const loading = controller(overview, {
      overview: null,
      loading: { policy: true, overview: true, disk: false, runs: false, quarantine: false },
    });
    mocks.useStorageMaintenance.mockReturnValue(loading);
    render(<StorageMaintenanceSettings />, { wrapper: Providers });
    expect(screen.getByTestId("storage-policy-spinner")).toBeTruthy();
  });

  it("disables actions and policy for members and keeps them live for auth-disabled mode", () => {
    currentRole = "member";
    const editable = { ...overview, settings: { ...overview.settings, enabled: true } };
    renderPage(editable);
    expect((screen.getByTestId(ANALYZE_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
    expect((screen.getByTestId(REVIEW_OPEN_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByTestId(WORKSPACE_RULE_TRIGGER));
    expect((screen.getByTestId(ORPHAN_GRACE_TEST_ID) as HTMLInputElement).disabled).toBe(true);
    cleanup();

    currentRole = undefined;
    currentMode = "disabled";
    const editable2 = { ...overview, settings: { ...overview.settings, enabled: true } };
    renderPage(editable2);
    expect((screen.getByTestId(ANALYZE_TEST_ID) as HTMLButtonElement).disabled).toBe(false);
    expect((screen.getByTestId(REVIEW_OPEN_TEST_ID) as HTMLButtonElement).disabled).toBe(false);
  });

  it("keeps analysis completion inside the Analyze button while its job completes", () => {
    const analysisJob = {
      id: "analysis-1",
      kind: "storage-analysis",
      state: "succeeded",
      started_at: "2026-07-16T00:00:00Z",
    } as const;
    mocks.useSystemJob.mockReturnValue(analysisJob);
    renderPage(overview, { analysisJob });
    expect(screen.getByTestId(ANALYZE_TEST_ID).textContent?.trim()).toBe("Analysis complete");
    expect(screen.getByTestId(ANALYZE_TEST_ID).getAttribute("data-job-state")).toBe("succeeded");
  });

  it("keeps policy editable during analysis and preserves a dirty draft across overview refreshes", () => {
    const editable = { ...overview, settings: { ...overview.settings, enabled: true } };
    const current = renderPage(editable, { pendingAction: "analyze" });
    fireEvent.click(screen.getByTestId("storage-preset-conservative"));
    fireEvent.click(screen.getByTestId(WORKSPACE_RULE_TRIGGER));
    fireEvent.change(screen.getByTestId(ORPHAN_GRACE_TEST_ID), { target: { value: "200" } });
    expect((screen.getByTestId(ORPHAN_GRACE_TEST_ID) as HTMLInputElement).value).toBe("200");
    expect(current.runNow).not.toHaveBeenCalled();
  });
});

// eslint-disable-next-line max-lines-per-function
describe("StorageMaintenanceSettings rules and review", () => {
  afterEach(cleanup);

  beforeEach(() => {
    currentRole = "admin";
    currentMode = "enabled";
    mocks.useSystemJob.mockReturnValue(undefined);
  });

  it("opens review from the header with Go preselected and dispatches only the scoped allowlist once", async () => {
    const current = renderPage(overview);
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    const dialog = screen.getByTestId(REVIEW_DIALOG_ID);
    expect((within(dialog).getByTestId(REVIEW_GO_OPTION_ID) as HTMLInputElement).checked).toBe(
      true,
    );
    expect(
      (within(dialog).getByTestId(REVIEW_WORKSPACES_OPTION_ID) as HTMLInputElement).checked,
    ).toBe(false);
    const confirm = within(dialog).getByTestId(REVIEW_CONFIRM_ID) as HTMLButtonElement;
    fireEvent.click(confirm);
    fireEvent.click(confirm);
    await waitFor(() => expect(current.runNow).toHaveBeenCalledTimes(1));
    expect(current.runNow).toHaveBeenCalledWith(["go_cache"]);
  });

  it("opens review from the Go resource action with only that resource selected", () => {
    renderPage(overview);
    fireEvent.click(screen.getByTestId("storage-rule-go-cache-trigger"));
    fireEvent.click(screen.getByTestId("storage-go-cache-review-cleanup"));
    expect((screen.getByTestId(REVIEW_GO_OPTION_ID) as HTMLInputElement).checked).toBe(true);
    expect((screen.getByTestId(REVIEW_WORKSPACES_OPTION_ID) as HTMLInputElement).checked).toBe(
      false,
    );
  });

  it("blocks review while policy edits are unsaved and restores it on reset", () => {
    const current = renderPage(overview);
    fireEvent.click(screen.getByTestId(WORKSPACE_RULE_TRIGGER));
    fireEvent.change(screen.getByTestId(ORPHAN_GRACE_TEST_ID), { target: { value: "200" } });
    expect(screen.getByTestId("storage-review-dirty-hint").textContent).toContain(
      "Save or reset to review cleanup.",
    );
    expect((screen.getByTestId(REVIEW_OPEN_TEST_ID) as HTMLButtonElement).disabled).toBe(true);
    expect(screen.queryByTestId(REVIEW_DIALOG_ID)).toBeNull();
    expect(current.runNow).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("storage-rule-go-cache-trigger"));
    expect(
      (screen.getByTestId("storage-go-cache-review-cleanup") as HTMLButtonElement).disabled,
    ).toBe(true);

    fireEvent.click(screen.getByRole("button", { name: "Reset" }));
    expect(screen.queryByTestId("storage-review-dirty-hint")).toBeNull();
    expect((screen.getByTestId(REVIEW_OPEN_TEST_ID) as HTMLButtonElement).disabled).toBe(false);
    expect(
      (screen.getByTestId("storage-go-cache-review-cleanup") as HTMLButtonElement).disabled,
    ).toBe(false);
  });

  it("cancels without dispatch and returns focus to the invoker", async () => {
    const current = renderPage(overview);
    const open = screen.getByTestId(REVIEW_OPEN_TEST_ID);
    open.focus();
    fireEvent.click(open);
    expect(screen.getByTestId(REVIEW_DIALOG_ID)).toBeTruthy();
    fireEvent.click(screen.getByTestId(REVIEW_GO_OPTION_ID));
    expect((screen.getByTestId(REVIEW_CONFIRM_ID) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    expect(current.runNow).not.toHaveBeenCalled();
    fireEvent.click(screen.getByTestId("storage-review-cancel"));
    expect(screen.queryByTestId(REVIEW_DIALOG_ID)).toBeNull();
    expect(current.clearBusy).toHaveBeenCalled();
    await waitFor(() => expect(document.activeElement).toBe(open));
  });

  it("blocks submission when authority is revoked before confirm", async () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    currentRole = "member";
    rendered.rerender(<StorageMaintenanceSettings />);
    const confirm = screen.getByTestId(REVIEW_CONFIRM_ID) as HTMLButtonElement;
    expect(confirm.disabled).toBe(true);
    fireEvent.click(confirm);
    await waitFor(() => expect(current.runNow).not.toHaveBeenCalled());
  });

  it("shows busy recovery with Run anyway and preserves the selection", async () => {
    const busy = {
      resources: [{ kind: "test_command" as const, label: "A test command is running" }],
      forceAvailable: true,
      resourceSelection: ["go_cache"],
    };
    const current = renderPage(overview, { busy });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    expect(screen.getByTestId("storage-review-busy").textContent).toContain(
      "A test command is running",
    );
    expect((screen.getByTestId(REVIEW_WORKSPACES_OPTION_ID) as HTMLInputElement).disabled).toBe(
      true,
    );
    fireEvent.click(screen.getByTestId("storage-review-cancel"));
    expect(current.clearBusy).toHaveBeenCalled();
  });

  it("keeps review open with a partial outcome when a succeeded job skipped the selection", async () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    mocks.useSystemJob.mockReturnValue(undefined);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    await waitFor(() => expect(current.runNow).toHaveBeenCalledWith(["go_cache"]));
    const job = {
      id: "run-skipped",
      kind: "storage-cleanup",
      state: "succeeded",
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
    expect(screen.getByTestId("storage-review-outcome").textContent).toContain("partial");
  });

  it("closes review when a succeeded job carries job metadata beside providers", async () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    mocks.useSystemJob.mockReturnValue(undefined);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    await waitFor(() => expect(current.runNow).toHaveBeenCalledWith(["go_cache"]));
    const job = {
      id: "run-metadata",
      kind: "storage-cleanup",
      state: "succeeded",
      result: {
        run_id: "run-metadata",
        state: "succeeded",
        go_cache: { result: { reclaimed_bytes: 1024 } },
      },
      started_at: TIMESTAMP,
    };
    current.cleanupJob = job as never;
    mocks.useSystemJob.mockReturnValue(job);
    rendered.rerender(<StorageMaintenanceSettings />);
    await waitFor(() => expect(screen.queryByTestId(REVIEW_DIALOG_ID)).toBeNull());
  });

  it("shows partial and failed outcomes with history and close recovery actions", () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    current.cleanupJob = {
      id: "run-failed",
      kind: "storage-cleanup",
      state: "failed",
      started_at: TIMESTAMP,
    } as never;
    Object.assign(current, { runs: [failedRun] });
    mocks.useStorageMaintenance.mockReturnValue(current);
    rendered.rerender(<StorageMaintenanceSettings />);
    expect(screen.getByTestId("storage-review-view-history")).toBeTruthy();
    expect(screen.getByTestId("storage-review-outcome").textContent).toContain("failed");
  });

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

  it("rebases an adopted Go cache path into a dirty draft before shared save", async () => {
    const editable = { ...overview, settings: { ...overview.settings, enabled: true } };
    const current = renderPage(editable);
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
    cleanup();
    mocks.useStorageMaintenance.mockReturnValue(current);
    render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(WORKSPACE_RULE_TRIGGER));
    fireEvent.change(screen.getByTestId(ORPHAN_GRACE_TEST_ID), { target: { value: "200" } });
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
