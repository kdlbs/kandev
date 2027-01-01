import type { ReactNode } from "react";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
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
const ANALYZE_TEST_ID = "storage-analyze";
const REVIEW_OPEN_TEST_ID = "storage-review-open";
const OUTCOME_TEST_ID = "storage-cleanup-outcome";
const ORPHAN_GRACE_TEST_ID = "storage-orphan-grace";
const WORKSPACE_RULE_TRIGGER = "storage-rule-workspaces-trigger";
const REVIEW_GO_OPTION_ID = "storage-review-option-go_cache";
const REVIEW_WORKSPACES_OPTION_ID = "storage-review-option-workspaces";
const REVIEW_CONFIRM_ID = "storage-review-confirm";
const REVIEW_DIALOG_ID = "storage-review-dialog";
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

  it("explains a busy save and its failure in the save bar, not at the page top", async () => {
    const editable = { ...overview, settings: { ...overview.settings, enabled: true } };
    let rejectSave: (error: Error) => void = () => undefined;
    const save = vi.fn(() => new Promise<void>((_resolve, reject) => (rejectSave = reject)));
    const current = controller(editable, { save });
    mocks.useStorageMaintenance.mockReturnValue(current);
    const view = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.change(screen.getByTestId(INTERVAL_TEST_ID), { target: { value: "12" } });
    fireEvent.click(screen.getByRole("button", { name: SAVE_BUTTON_NAME }));
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));

    mocks.useStorageMaintenance.mockReturnValue({
      ...current,
      pendingAction: "save",
      persistenceRetrying: true,
    });
    view.rerender(<StorageMaintenanceSettings />);
    const bar = screen.getByTestId("settings-floating-save");
    expect(bar.textContent).toContain("Kandev is busy. Still saving…");

    const message = "Kandev is busy. Your changes are not saved yet.";
    mocks.useStorageMaintenance.mockReturnValue({
      ...current,
      error: message,
      persistenceSaveFailed: true,
    });
    view.rerender(<StorageMaintenanceSettings />);
    rejectSave(new Error(message));
    await waitFor(() => expect(bar.getAttribute("data-status")).toBe("error"));
    expect(bar.textContent).toContain(message);
    expect(screen.queryByTestId("storage-error")).toBeNull();
  });

  it("keeps a failed settings draft available to save again", async () => {
    const editable = { ...overview, settings: { ...overview.settings, enabled: true } };
    const current = renderPage(editable);
    const interval = screen.getByTestId(INTERVAL_TEST_ID) as HTMLInputElement;
    fireEvent.change(interval, { target: { value: "12" } });
    current.save.mockRejectedValueOnce(
      new Error("Kandev is busy. Your changes are not saved yet."),
    );

    fireEvent.click(screen.getByRole("button", { name: SAVE_BUTTON_NAME }));
    await waitFor(() => expect(current.save).toHaveBeenCalledTimes(1));
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Retry save" }).hasAttribute("disabled")).toBe(
        false,
      ),
    );

    expect(interval.value).toBe("12");
    expect(screen.getByTestId(INTERVAL_TEST_ID).getAttribute("aria-invalid")).toBe("false");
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

  it("excludes Go from the request after a fresh below-trigger result from global and rule review", async () => {
    const belowLimit = {
      ...overview,
      summary: {
        ...overview.summary,
        go_cache: {
          ...overview.summary.go_cache,
          size_bytes: 60 * 1024 ** 3,
          cleanup_eligible_size_bytes: 59 * 1024 ** 3,
        },
      },
    };

    for (const entryPoint of ["global", "rule"] as const) {
      const current = controller(overview);
      mocks.useStorageMaintenance.mockReturnValue(current);
      const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
      if (entryPoint === "global") {
        fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
      } else {
        fireEvent.click(screen.getByTestId("storage-rule-go-cache-trigger"));
        fireEvent.click(screen.getByTestId("storage-go-cache-review-cleanup"));
      }
      fireEvent.click(screen.getByTestId(REVIEW_WORKSPACES_OPTION_ID));
      expect((screen.getByTestId(REVIEW_GO_OPTION_ID) as HTMLInputElement).checked).toBe(true);
      current.overview = belowLimit;
      rendered.rerender(<StorageMaintenanceSettings />);

      expect((screen.getByTestId(REVIEW_GO_OPTION_ID) as HTMLInputElement).disabled).toBe(true);
      fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
      await waitFor(() => expect(current.runNow).toHaveBeenCalledWith(["workspaces"]));
      cleanup();
    }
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

  it("shows workspace and Docker facts and opens the stored cleanup run", async () => {
    const current = controller(overview);
    mocks.useStorageMaintenance.mockReturnValue(current);
    const rendered = render(<StorageMaintenanceSettings />, { wrapper: Providers });
    fireEvent.click(screen.getByTestId(REVIEW_OPEN_TEST_ID));
    fireEvent.click(screen.getByTestId(REVIEW_CONFIRM_ID));
    await waitFor(() => expect(current.runNow).toHaveBeenCalledWith(["go_cache"]));
    const result = {
      run_id: "provider-run",
      workspaces: { result: { reclaimed_bytes: 3 * 1024 ** 3, quarantined: 2 } },
      docker_build_cache: { result: { deleted: 4, bytes_reclaimed: 5 * 1024 ** 3 } },
      kandev_containers: { result: { removed: 1, kept: 3 } },
    };
    const job = {
      id: "provider-job",
      kind: "storage-cleanup",
      state: "succeeded",
      result,
      started_at: TIMESTAMP,
    };
    const storedRun: StorageMaintenanceRun = {
      id: "provider-run",
      trigger: "manual",
      state: "succeeded",
      settings_snapshot: overview.settings,
      result,
      message: "",
      started_at: TIMESTAMP,
    };
    current.cleanupJob = job as never;
    current.runs = [storedRun];
    mocks.useSystemJob.mockReturnValue(job);
    rendered.rerender(<StorageMaintenanceSettings />);

    expect(
      (await screen.findByTestId("storage-review-provider-result-workspaces")).textContent,
    ).toContain("Orphan task workspaces: 3 GB moved to quarantine.");
    expect(screen.getByTestId("storage-review-provider-result-workspaces").textContent).toContain(
      "Space is freed after permanent deletion.",
    );
    expect(
      screen.getByTestId("storage-review-provider-result-docker_build_cache").textContent,
    ).toContain("Docker build cache: freed 5 GB.");
    expect(
      screen.getByTestId("storage-review-provider-result-kandev_containers").textContent,
    ).toContain("removed 1, kept 3");

    fireEvent.click(screen.getByTestId("storage-review-view-history"));
    const storedRow = screen.getByTestId("storage-run-provider-run");
    await waitFor(() =>
      expect(storedRow.querySelector("button")?.getAttribute("aria-expanded")).toBe("true"),
    );
  });
});
