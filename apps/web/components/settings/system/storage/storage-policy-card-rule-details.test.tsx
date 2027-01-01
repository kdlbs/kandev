import { useState } from "react";
import { cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import { TooltipProvider } from "@kandev/ui/tooltip";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { StorageMaintenanceSettings } from "@/lib/types/system";
import { StoragePolicyCard } from "./storage-policy-card-root";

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
  detected_go_cache_path: "/home/dev/.cache/go-build",
  go_cache_adoption_available: true,
  temporary_artifacts_available: true,
  docker_available: true,
  docker_host: "",
  host_global_docker_cleanup_allowed: true,
};
const DETECTED_CACHE_PATH = capabilities.detected_go_cache_path;
const GO_CACHE_PATH_CHOICE_ID = "storage-go-cache-path-choice";

afterEach(cleanup);

function renderCard(
  currentSettings: StorageMaintenanceSettings = settings,
  validationIssues?: Array<{
    fieldId: string;
    sectionId: "go-cache";
    min: number;
    unit: "bytes";
  }>,
) {
  return render(
    <TooltipProvider>
      <StoragePolicyCard
        settings={currentSettings}
        savedSettings={settings}
        capabilities={capabilities}
        pending={false}
        onChange={vi.fn()}
        onAdopt={vi.fn()}
        validationIssues={validationIssues}
      />
    </TooltipProvider>,
  );
}

function openRule(id: string) {
  fireEvent.click(screen.getByTestId(`storage-rule-${id}-trigger`));
}

function DraftCard({
  initialSettings = settings,
}: {
  initialSettings?: StorageMaintenanceSettings;
}) {
  const [draft, setDraft] = useState(initialSettings);
  return (
    <TooltipProvider>
      <StoragePolicyCard
        settings={draft}
        savedSettings={initialSettings}
        capabilities={capabilities}
        pending={false}
        onChange={setDraft}
        onAdopt={vi.fn()}
      />
    </TooltipProvider>
  );
}

describe("expanded storage rule details", () => {
  it("retains draft after collapsing Docker", () => {
    render(<DraftCard />);
    openRule("docker");
    const keepBytes = screen.getByTestId("storage-docker-build-cache-keep-bytes");
    fireEvent.change(keepBytes, { target: { value: "20" } });
    openRule("docker");
    expect(screen.queryByTestId("storage-rule-docker-content")).toBeNull();
    openRule("docker");
    expect(
      (screen.getByTestId("storage-docker-build-cache-keep-bytes") as HTMLInputElement).value,
    ).toBe("20");
  });

  it("selects the detected cache when enabled and offers the separate cache choice", () => {
    const disabledSettings = {
      ...settings,
      go_cache: { ...settings.go_cache, enabled: false },
    };
    render(<DraftCard initialSettings={disabledSettings} />);
    openRule("go-cache");

    expect(screen.getByTestId(GO_CACHE_PATH_CHOICE_ID).textContent).toContain(DETECTED_CACHE_PATH);
    fireEvent.click(screen.getByTestId("storage-go-cache-enabled"));
    expect(screen.getByText("Uses the cache that Go already has on this machine.")).toBeTruthy();
    expect(screen.getByTestId(GO_CACHE_PATH_CHOICE_ID).textContent).toContain(
      "Older build files here are deleted permanently above the limit.",
    );

    fireEvent.click(screen.getByTestId("storage-go-cache-use-separate"));
    expect(screen.getByTestId(GO_CACHE_PATH_CHOICE_ID).textContent).toContain(
      "/data/cache/go-build",
    );
    expect(screen.getByTestId(GO_CACHE_PATH_CHOICE_ID).textContent).toContain(
      "Use the detected cache",
    );

    fireEvent.click(screen.getByTestId("storage-go-cache-use-detected"));
    expect(screen.getByTestId("storage-go-cache-path-choice").textContent).toContain(
      DETECTED_CACHE_PATH,
    );
  });

  it("does not offer the separate cache once a path is saved", () => {
    const savedSettings = {
      ...settings,
      go_cache: { ...settings.go_cache, enabled: true, adopted_path: DETECTED_CACHE_PATH },
    };
    render(<DraftCard initialSettings={savedSettings} />);
    openRule("go-cache");
    expect(screen.getByTestId(GO_CACHE_PATH_CHOICE_ID).textContent).toContain(DETECTED_CACHE_PATH);
    expect(screen.queryByTestId("storage-go-cache-use-separate")).toBeNull();
  });

  it("omits the Go goal until its invalid threshold is corrected", () => {
    renderCard({ ...settings, go_cache: { ...settings.go_cache, max_bytes: 0 } }, [
      { fieldId: "storage-go-cache-max", sectionId: "go-cache", min: 1, unit: "bytes" },
    ]);
    openRule("go-cache");
    expect(screen.getByTestId("storage-go-cache-max").getAttribute("aria-invalid")).toBe("true");
    expect(screen.queryByTestId("storage-go-cache-goal")).toBeNull();
  });

  it("reveals allowed folders without changing consent", () => {
    renderCard();
    openRule("dependencies");
    const folders = screen.getByTestId("storage-dependency-folders");
    expect(folders.getAttribute("open")).toBeNull();
    const consent = screen.getByTestId("storage-workspace-dependencies-enabled");
    expect(consent.getAttribute("data-state")).toBe("checked");

    fireEvent.click(screen.getByTestId("storage-dependency-folders-trigger"));
    expect(folders.hasAttribute("open")).toBe(true);
    expect(within(folders).getByText("node_modules")).toBeTruthy();
    expect(consent.getAttribute("data-state")).toBe("checked");
  });
});
