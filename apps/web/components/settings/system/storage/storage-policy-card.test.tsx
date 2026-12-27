import { useState } from "react";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";
import { SettingsTargetProvider } from "../../settings-target-provider";
import { emitSettingsTargetRequest } from "@/lib/settings-discovery/target";
import type { StorageMaintenanceSettings } from "@/lib/types/system";
import { StoragePolicyCard } from "./storage-policy-card-root";
import type { StorageRuleSection, StorageValidationIssue } from "./storage-presets";

const settings: StorageMaintenanceSettings = {
  enabled: true,
  check_interval_hours: 24,
  idle_for_minutes: 10,
  orphan_grace_hours: 168,
  quarantine_retention_hours: 168,
  workspaces: { enabled: true, dependency_cleanup_enabled: true },
  kandev_containers: { enabled: true },
  temporary_artifacts: { enabled: false },
  go_cache: {
    enabled: true,
    max_bytes: 60 * 1024 ** 3,
    adopted_path: "",
    allow_cleanup_while_busy: false,
  },
  docker: {
    dedicated_daemon_acknowledged: true,
    build_cache_enabled: true,
    build_cache_keep_bytes: 10 * 1024 ** 3,
    build_cache_unused_hours: 168,
    unused_images_enabled: true,
    unused_images_hours: 168,
  },
};

const capabilities = {
  managed_go_cache_path: "/data/cache/go-build",
  go_cache_adoption_available: true,
  temporary_artifacts_available: true,
  docker_available: true,
  docker_host: "",
  host_global_docker_cleanup_allowed: true,
};

const ADOPTION_PATH_TEST_ID = "storage-go-cache-adopt-path";
const ARIA_CHECKED = "aria-checked";
const TRUE_ATTR = "true";
const CUSTOM_PRESET_TEST_ID = "storage-preset-custom";
const CUSTOM_SCHEDULE_TEST_ID = "storage-custom-schedule";
const CHECK_INTERVAL_TEST_ID = "storage-check-interval";
const ADOPT_BUTTON_TEST_ID = "storage-go-cache-adopt";
const ORPHAN_GRACE_TEST_ID = "storage-orphan-grace";
const GO_ADVANCED_TEST_ID = "storage-go-cache-advanced";

afterEach(cleanup);

function renderCard(
  pending = false,
  onChange = vi.fn(),
  currentSettings: StorageMaintenanceSettings = settings,
  savedSettings: StorageMaintenanceSettings = settings,
  extra: {
    onCleanDependencies?: () => void;
    onCleanTemporaryArtifacts?: () => void;
    onReviewCleanup?: (resources: string[]) => void;
    validationIssues?: StorageValidationIssue[];
    revealIssue?: { fieldId: string; sectionId: StorageRuleSection; nonce: number } | null;
    reviewDisabledReason?: string;
    resetRevision?: number;
  } = {},
) {
  const result = render(
    <TooltipProvider>
      <StoragePolicyCard
        settings={currentSettings}
        savedSettings={savedSettings}
        capabilities={capabilities}
        pending={pending}
        onChange={onChange}
        onAdopt={vi.fn()}
        onCleanDependencies={extra.onCleanDependencies}
        onCleanTemporaryArtifacts={extra.onCleanTemporaryArtifacts}
        onReviewCleanup={extra.onReviewCleanup}
        validationIssues={extra.validationIssues}
        revealIssue={extra.revealIssue}
        reviewDisabledReason={extra.reviewDisabledReason}
        resetRevision={extra.resetRevision}
        sizes={{
          goCache: 84 * 1024 ** 3,
          workspaces: 2.4 * 1024 ** 3,
          quarantine: 280 * 1024 ** 2,
        }}
      />
    </TooltipProvider>,
  );
  return { onChange, ...result };
}

function openRule(id: string) {
  fireEvent.click(screen.getByTestId(`storage-rule-${id}-trigger`));
}

describe("automatic cleanup presets and disclosures", () => {
  it("shows one switch, four presets, schedule summary and six collapsed rules", () => {
    renderCard();

    expect(screen.getByTestId("storage-scheduling-enabled")).toBeTruthy();
    expect(screen.getByTestId(CUSTOM_PRESET_TEST_ID).getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    expect(screen.getByTestId("storage-schedule-summary").textContent).toContain("1 day");
    expect(screen.getByTestId("storage-schedule-summary").textContent).toContain("7 days");
    const triggers = [
      "go-cache",
      "workspaces",
      "docker",
      "dependencies",
      "temporary-artifacts",
      "quarantine",
    ];
    for (const id of triggers) {
      const trigger = screen.getByTestId(`storage-rule-${id}-trigger`);
      expect(trigger.getAttribute("aria-expanded")).toBe("false");
      expect(screen.queryByTestId(`storage-rule-${id}-content`)).toBeNull();
    }
    expect(screen.getByTestId("storage-rule-go-cache-trigger").textContent).toContain(
      "Clean above 60 GB",
    );
    expect(screen.getByTestId("storage-rule-go-cache-trigger").textContent).toContain("84 GB");
    expect(screen.getByTestId("storage-rule-quarantine-trigger").textContent).toContain(
      "Keep for 7 days",
    );
  });

  it("derives Balanced and Custom from saved timing without migrating", () => {
    const balanced = { ...settings, check_interval_hours: 1, orphan_grace_hours: 72 };
    const { rerender } = render(
      <TooltipProvider>
        <StoragePolicyCard
          settings={balanced}
          savedSettings={balanced}
          capabilities={capabilities}
          pending={false}
          onChange={vi.fn()}
          onAdopt={vi.fn()}
        />
      </TooltipProvider>,
    );
    expect(screen.getByTestId("storage-preset-balanced").getAttribute(ARIA_CHECKED)).toBe(
      TRUE_ATTR,
    );
    expect(screen.queryByTestId(CUSTOM_SCHEDULE_TEST_ID)).toBeNull();

    const custom = { ...settings, check_interval_hours: 12 };
    rerender(
      <TooltipProvider>
        <StoragePolicyCard
          settings={custom}
          savedSettings={custom}
          capabilities={capabilities}
          pending={false}
          onChange={vi.fn()}
          onAdopt={vi.fn()}
        />
      </TooltipProvider>,
    );
    expect(screen.getByTestId(CUSTOM_PRESET_TEST_ID).getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    expect(screen.getByTestId(CHECK_INTERVAL_TEST_ID)).toBeTruthy();
  });

  it("applies a preset to only the four timing fields and never enables permissions", () => {
    const onChange = vi.fn();
    renderCard(false, onChange, settings, settings);
    fireEvent.click(screen.getByTestId("storage-preset-conservative"));
    expect(onChange).toHaveBeenLastCalledWith({
      ...settings,
      check_interval_hours: 6,
      idle_for_minutes: 30,
      orphan_grace_hours: 168,
      quarantine_retention_hours: 336,
    });
    const next = onChange.mock.calls.at(-1)?.[0] as StorageMaintenanceSettings;
    expect(next.enabled).toBe(settings.enabled);
    expect(next.workspaces).toEqual(settings.workspaces);
    expect(next.go_cache).toEqual(settings.go_cache);
    expect(next.docker).toEqual(settings.docker);
    expect(next.temporary_artifacts).toEqual(settings.temporary_artifacts);
    fireEvent.click(screen.getByTestId("storage-preset-aggressive"));
    expect(onChange).toHaveBeenLastCalledWith({
      ...settings,
      check_interval_hours: 1,
      idle_for_minutes: 2,
      orphan_grace_hours: 24,
      quarantine_retention_hours: 24,
    });
  });
});

describe("disabled policy rules", () => {
  it("keeps disabled rules and their values reachable in the expanded row", () => {
    const disabled = {
      ...settings,
      workspaces: { ...settings.workspaces, enabled: false },
      go_cache: { ...settings.go_cache, enabled: false },
    };
    renderCard(false, vi.fn(), disabled, disabled);
    openRule("go-cache");
    expect((screen.getByTestId("storage-go-cache-max") as HTMLInputElement).disabled).toBe(true);
    expect((screen.getByTestId("storage-go-cache-max") as HTMLInputElement).value).toBe("60");
    openRule("workspaces");
    expect(
      (screen.getByTestId("storage-orphan-workspaces-enabled") as HTMLButtonElement).disabled,
    ).toBe(false);
    expect((screen.getByTestId(ORPHAN_GRACE_TEST_ID) as HTMLInputElement).disabled).toBe(true);
    expect((screen.getByTestId(ORPHAN_GRACE_TEST_ID) as HTMLInputElement).value).toBe("168");
  });
});

describe("expanded Go cache rule", () => {
  it("separates usage, trigger and 75 percent goal and keeps risks visible", () => {
    const onReviewCleanup = vi.fn();
    renderCard(false, vi.fn(), settings, settings, { onReviewCleanup });
    openRule("go-cache");

    const content = screen.getByTestId("storage-rule-go-cache-content");
    expect(within(content).getByTestId("storage-go-cache-enabled")).toBeTruthy();
    expect((within(content).getByTestId("storage-go-cache-max") as HTMLInputElement).value).toBe(
      "60",
    );
    expect(within(content).getByTestId("storage-go-cache-goal").textContent).toContain("45 GB");
    expect(within(content).getByTestId("storage-go-cache-busy-warning").textContent).toContain(
      "Cache deletion is permanent.",
    );
    expect(within(content).getByTestId("storage-go-cache-busy-warning").textContent).toContain(
      "Active builds may fail.",
    );
    expect(within(content).getByTestId(GO_ADVANCED_TEST_ID).getAttribute("aria-expanded")).toBe(
      "false",
    );
    expect(
      (within(content).getByTestId(ADOPTION_PATH_TEST_ID) as HTMLInputElement).closest("[hidden]"),
    ).not.toBeNull();
    fireEvent.click(within(content).getByTestId(GO_ADVANCED_TEST_ID));
    expect(
      (within(content).getByTestId(ADOPTION_PATH_TEST_ID) as HTMLInputElement).closest("[hidden]"),
    ).toBeNull();
    fireEvent.click(within(content).getByTestId("storage-go-cache-review-cleanup"));
    expect(onReviewCleanup).toHaveBeenCalledWith(["go_cache"]);
  });

  it("hydrates and preserves an external cache path being edited", () => {
    const first = {
      ...settings,
      go_cache: { ...settings.go_cache, adopted_path: "/var/cache/first" },
    };
    const second = {
      ...settings,
      go_cache: { ...settings.go_cache, adopted_path: "/var/cache/second" },
    };
    const props = {
      capabilities,
      pending: false,
      onChange: vi.fn(),
      onAdopt: vi.fn(),
    };
    const { rerender } = render(
      <TooltipProvider>
        <StoragePolicyCard {...props} settings={first} savedSettings={first} />
      </TooltipProvider>,
    );
    openRule("go-cache");
    expect((screen.getByTestId(ADOPTION_PATH_TEST_ID) as HTMLInputElement).value).toBe(
      "/var/cache/first",
    );
    fireEvent.change(screen.getByTestId(ADOPTION_PATH_TEST_ID), {
      target: { value: "/var/cache/draft" },
    });
    rerender(
      <TooltipProvider>
        <StoragePolicyCard {...props} settings={second} savedSettings={second} />
      </TooltipProvider>,
    );
    expect((screen.getByTestId(ADOPTION_PATH_TEST_ID) as HTMLInputElement).value).toBe(
      "/var/cache/draft",
    );
  });

  it("explains each adoption disabled reason behind Advanced options", async () => {
    const pending = renderCard(true, vi.fn());
    openRule("go-cache");
    fireEvent.click(screen.getByTestId(GO_ADVANCED_TEST_ID));
    let trigger = pending.getByTestId(ADOPT_BUTTON_TEST_ID).parentElement;
    fireEvent.focus(trigger!);
    expect((await screen.findAllByRole("tooltip"))[0]?.textContent).toBe(
      "Wait for the current storage action to finish.",
    );
    cleanup();

    renderCard(false, vi.fn(), settings, settings);
    openRule("go-cache");
    fireEvent.click(screen.getByTestId(GO_ADVANCED_TEST_ID));
    fireEvent.change(screen.getByTestId(ADOPTION_PATH_TEST_ID), {
      target: { value: "   " },
    });
    trigger = screen.getByTestId(ADOPT_BUTTON_TEST_ID).parentElement;
    fireEvent.focus(trigger!);
    expect((await screen.findAllByRole("tooltip"))[0]?.textContent).toBe(
      "Enter an absolute cache path first.",
    );
  });
});

describe("resource rule disclosures", () => {
  it("keeps every existing Docker, dependency, temporary and quarantine control reachable", () => {
    const onCleanDependencies = vi.fn();
    const onCleanTemporaryArtifacts = vi.fn();
    renderCard(false, vi.fn(), settings, settings, {
      onCleanDependencies,
      onCleanTemporaryArtifacts,
    });
    openRule("docker");
    for (const id of [
      "storage-docker-dedicated",
      "storage-docker-build-cache",
      "storage-docker-build-cache-keep-bytes",
      "storage-docker-build-cache-unused-hours",
      "storage-docker-unused-images",
      "storage-docker-unused-images-hours",
      "storage-kandev-containers-enabled",
    ]) {
      expect(screen.getByTestId(id)).toBeTruthy();
    }
    openRule("dependencies");
    const folders = screen.getByTestId("storage-dependency-folders");
    fireEvent.click(screen.getByTestId("storage-dependency-folders-trigger"));
    expect(folders.hasAttribute("open")).toBe(true);
    expect(screen.getByTestId("storage-dependency-allowlist").textContent).toContain(
      "node_modules",
    );
    fireEvent.click(screen.getByTestId("storage-clean-workspace-dependencies"));
    expect(onCleanDependencies).toHaveBeenCalledTimes(1);
    openRule("temporary-artifacts");
    expect(screen.getByTestId("storage-temporary-artifacts-enabled-target")).toBeTruthy();
    fireEvent.click(screen.getByTestId("storage-policy-temporary-artifacts-clean"));
    expect(onCleanTemporaryArtifacts).toHaveBeenCalledTimes(1);
    openRule("quarantine");
    expect((screen.getByTestId("storage-quarantine-retention") as HTMLInputElement).value).toBe(
      "168",
    );
  });

  it("marks each changed rule dirty and preserves held values", () => {
    const draft = {
      ...settings,
      check_interval_hours: 1,
      idle_for_minutes: 10,
      orphan_grace_hours: 72,
      quarantine_retention_hours: 168,
      go_cache: { ...settings.go_cache, allow_cleanup_while_busy: true },
    };
    renderCard(false, vi.fn(), draft, settings);
    expect(screen.getByTestId("storage-rule-go-cache").getAttribute("data-settings-dirty")).toBe(
      "true",
    );
    expect(screen.getByTestId("storage-rule-docker").getAttribute("data-settings-dirty")).toBe(
      "false",
    );
  });
});

describe("invalid edits and reveal", () => {
  it("reveals the owning row and focuses the invalid field with its message", () => {
    function Harness() {
      const [reveal, setReveal] = useState<{
        fieldId: string;
        sectionId: "workspaces";
        nonce: number;
      } | null>(null);
      return (
        <TooltipProvider>
          <button
            type="button"
            data-testid="try-save"
            onClick={() =>
              setReveal({ fieldId: ORPHAN_GRACE_TEST_ID, sectionId: "workspaces", nonce: 1 })
            }
          >
            try save
          </button>
          <StoragePolicyCard
            settings={{ ...settings, orphan_grace_hours: 0 }}
            savedSettings={settings}
            capabilities={capabilities}
            pending={false}
            onChange={vi.fn()}
            onAdopt={vi.fn()}
            validationIssues={[
              {
                fieldId: ORPHAN_GRACE_TEST_ID,
                sectionId: "workspaces",
                min: 24,
                max: 2160,
                unit: "hours",
              },
            ]}
            revealIssue={reveal}
          />
        </TooltipProvider>
      );
    }
    render(<Harness />);
    expect(screen.queryByTestId("storage-rule-workspaces-content")).toBeNull();
    fireEvent.click(screen.getByTestId("try-save"));
    const input = screen.getByTestId(ORPHAN_GRACE_TEST_ID) as HTMLInputElement;
    expect(document.activeElement).toBe(input);
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByText("Choose 24 to 2160 hours.")).toBeTruthy();
  });

  it("keeps the invalid custom interval visible with a range error", () => {
    renderCard(false, vi.fn(), { ...settings, check_interval_hours: 0 }, settings, {
      validationIssues: [
        {
          fieldId: CHECK_INTERVAL_TEST_ID,
          sectionId: "schedule",
          min: 1,
          max: 168,
          unit: "hours",
        },
      ],
    });
    const input = screen.getByTestId(CHECK_INTERVAL_TEST_ID) as HTMLInputElement;
    expect(input.getAttribute("aria-invalid")).toBe("true");
    expect(screen.getByText("Choose 1 to 168 hours.")).toBeTruthy();
  });

  it("focuses the enabling switch when an invalid field is disabled", () => {
    renderCard(
      false,
      vi.fn(),
      {
        ...settings,
        workspaces: { ...settings.workspaces, enabled: false },
        orphan_grace_hours: 0,
      },
      { ...settings, workspaces: { ...settings.workspaces, enabled: false } },
      {
        revealIssue: {
          fieldId: ORPHAN_GRACE_TEST_ID,
          sectionId: "workspaces",
          nonce: 1,
        },
      },
    );
    expect(document.activeElement).toBe(screen.getByTestId("storage-orphan-workspaces-enabled"));
  });
});

describe("preset selection persistence and discovery targets", () => {
  it("keeps Custom selected across manual timing edits until reset", () => {
    const balanced = {
      ...settings,
      check_interval_hours: 1,
      idle_for_minutes: 10,
      orphan_grace_hours: 72,
      quarantine_retention_hours: 168,
    };
    function Harness() {
      const [draft, setDraft] = useState(balanced);
      const [resetRevision, setResetRevision] = useState(0);
      return (
        <TooltipProvider>
          <button
            type="button"
            data-testid="reset-preset"
            onClick={() => {
              setDraft(balanced);
              setResetRevision((current) => current + 1);
            }}
          >
            reset
          </button>
          <StoragePolicyCard
            settings={draft}
            savedSettings={balanced}
            capabilities={capabilities}
            pending={false}
            onChange={setDraft}
            onAdopt={vi.fn()}
            resetRevision={resetRevision}
          />
        </TooltipProvider>
      );
    }
    render(<Harness />);
    const balancedPreset = screen.getByTestId("storage-preset-balanced");
    const customPreset = screen.getByTestId(CUSTOM_PRESET_TEST_ID);
    expect(balancedPreset.getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    fireEvent.click(customPreset);
    expect(customPreset.getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    const idle = screen.getByTestId("storage-idle-period") as HTMLInputElement;
    fireEvent.change(idle, { target: { value: "11" } });
    expect(customPreset.getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    fireEvent.change(idle, { target: { value: "10" } });
    expect(customPreset.getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    expect(screen.getByTestId(CUSTOM_SCHEDULE_TEST_ID)).toBeTruthy();
    fireEvent.click(screen.getByTestId("reset-preset"));
    expect(balancedPreset.getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    expect(screen.queryByTestId(CUSTOM_SCHEDULE_TEST_ID)).toBeNull();
  });

  it("registers schedule and rule discovery targets and expands requested rules", () => {
    const reveal = vi.fn();
    render(
      <SettingsTargetProvider revealTarget={reveal}>
        <TooltipProvider>
          <StoragePolicyCard
            settings={settings}
            savedSettings={settings}
            capabilities={capabilities}
            pending={false}
            onChange={vi.fn()}
            onAdopt={vi.fn()}
          />
        </TooltipProvider>
      </SettingsTargetProvider>,
    );
    expect(
      document.querySelector('[data-settings-target="setting-system-storage-schedule"]'),
    ).not.toBeNull();
    expect(screen.queryByTestId("storage-rule-go-cache-content")).toBeNull();
    act(() => emitSettingsTargetRequest("setting-system-storage-go-cache"));
    expect(screen.getByTestId("storage-rule-go-cache-content")).toBeTruthy();
    act(() => emitSettingsTargetRequest("setting-system-storage-schedule"));
    expect(reveal).toHaveBeenCalledWith(
      expect.objectContaining({
        textContent: expect.stringContaining("Automatic cleanup"),
      }),
    );
  });
});

describe("preset radio keyboard", () => {
  it("supports roving focus and arrow selection in the preset radio group", () => {
    function Harness() {
      const [draft, setDraft] = useState(settings);
      return (
        <TooltipProvider>
          <StoragePolicyCard
            settings={draft}
            savedSettings={settings}
            capabilities={capabilities}
            pending={false}
            onChange={setDraft}
            onAdopt={vi.fn()}
          />
        </TooltipProvider>
      );
    }
    render(<Harness />);
    const custom = screen.getByTestId(CUSTOM_PRESET_TEST_ID);
    const aggressive = screen.getByTestId("storage-preset-aggressive");
    const balanced = screen.getByTestId("storage-preset-balanced");
    expect(custom.getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    expect(custom.tabIndex).toBe(0);
    expect(aggressive.tabIndex).toBe(-1);
    custom.focus();
    fireEvent.keyDown(custom, { key: "ArrowLeft" });
    expect(aggressive.getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    expect(aggressive.tabIndex).toBe(0);
    expect(custom.tabIndex).toBe(-1);
    expect(document.activeElement).toBe(aggressive);
    fireEvent.keyDown(aggressive, { key: "ArrowLeft" });
    expect(balanced.getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    expect(document.activeElement).toBe(balanced);
    fireEvent.keyDown(balanced, { key: "End" });
    expect(custom.getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    expect(document.activeElement).toBe(custom);
    expect(screen.getByTestId(CUSTOM_SCHEDULE_TEST_ID)).toBeTruthy();
    expect((screen.getByTestId(CHECK_INTERVAL_TEST_ID) as HTMLInputElement).value).toBe("1");
    expect((screen.getByTestId("storage-idle-period") as HTMLInputElement).value).toBe("10");
    fireEvent.click(custom);
    expect(custom.getAttribute(ARIA_CHECKED)).toBe(TRUE_ATTR);
    expect(screen.getByTestId(CUSTOM_SCHEDULE_TEST_ID)).toBeTruthy();
  });
});
