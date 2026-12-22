import { test, expect } from "../../fixtures/test-base";
import {
  expectStorageActionHitTarget,
  expectStorageActionsFit,
  expectStorageActionStatusNodesRetained,
  markStorageActionStatusNodes,
  mockStorageActionJobs,
} from "../../helpers/storage-actions-layout";
import {
  mockStorageDiskCapacity,
  mockStorageMaintenanceRuns,
  openAllDiskUsage,
  storageBarsSnapshot,
} from "../../helpers/storage-maintenance";
import type { Page } from "@playwright/test";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { dwell } from "../../helpers/causal-waits";
import { setStoreRole } from "../../helpers/session-store";
import { setOfficeAvailability } from "../../helpers/storage-office-availability";

const GIB = 1024 ** 3;

async function expectVerticalHitTarget(page: Page, id: string) {
  const points = await page.getByTestId(id).evaluate((element) => {
    const rect = element.getBoundingClientRect();
    return [rect.y + rect.height / 2 - 20, rect.y + rect.height / 2 + 20].map((y) => ({
      x: rect.x + rect.width / 2,
      y,
      hit: (() => {
        const target = document.elementFromPoint(rect.x + rect.width / 2, y);
        return target !== null && element.contains(target);
      })(),
    }));
  });
  expect(points.every((point) => point.hit)).toBe(true);
}

async function seedReviewableOverview(page: Page) {
  const jobs = await mockStorageActionJobs(page);
  jobs.setSnapshot(storageBarsSnapshot({ goCache: 84 * GIB, goCacheCleanupEligible: 84 * GIB }));
  return jobs;
}

const failedRun = {
  id: "mobile-health-failed",
  trigger: "scheduled" as const,
  state: "failed" as const,
  settings_snapshot: {} as never,
  result: {
    go_cache: {
      result: { reclaimed_bytes: 0, partial: true, errors: ["future_code"] },
      error: "boom",
    },
  },
  message: "go_cache: boom",
  started_at: "2026-07-23T12:00:00Z",
};

test("health: shows phone meters, failure and scheduling controls with cleanup rules reachable", async ({
  testPage,
  prCapture,
}) => {
  await setOfficeAvailability(testPage, false);
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.emulateMedia({ colorScheme: "dark" });
  await mockStorageDiskCapacity(testPage, { mainUsedPercent: 85, temporaryUsedPercent: 81 });
  await mockStorageMaintenanceRuns(testPage, [failedRun]);
  await testPage.goto("/settings/system/storage");
  await expect(testPage.getByTestId("storage-main-disk-meter")).toContainText("85% used");
  await expect(testPage.getByTestId("storage-temporary-disk-capacity-0")).toContainText("81% used");
  await expect(testPage.getByTestId("storage-disk-threshold-warning")).toBeVisible();
  await expect(testPage.getByTestId("storage-temporary-disk-warning")).toBeVisible();
  await expect(testPage.getByTestId("storage-cleanup-outcome")).toContainText(
    "Last cleanup failed.",
  );
  await expect(testPage.getByTestId("storage-scheduling-enabled")).toBeVisible();
  await expect(testPage.getByTestId("storage-rule-go-cache-trigger")).toBeVisible();
  await expect(testPage.getByRole("tab", { name: "Host", exact: true })).toHaveCount(0);
  for (const id of [
    "storage-scheduling-enabled",
    "storage-preset-conservative",
    "storage-preset-balanced",
    "storage-preset-aggressive",
    "storage-preset-custom",
    "storage-schedule-summary",
  ]) {
    const box = await testPage.getByTestId(id).boundingBox();
    expect(box).not.toBeNull();
    expect(box!.y).toBeGreaterThanOrEqual(0);
    expect(box!.y + box!.height).toBeLessThanOrEqual(844);
  }
  for (const id of ["storage-scheduling-enabled", "storage-scheduling-help"]) {
    await expectVerticalHitTarget(testPage, id);
  }
  await expectStorageActionsFit(testPage);
  for (const id of ["storage-analyze", "storage-review-open"]) {
    const box = await testPage.getByTestId(id).boundingBox();
    expect(box).not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(44);
  }
  await expect
    .poll(() => testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
  await prCapture.screenshot("mobile-health", {
    caption: "Phone Storage shows both meters, latest failure and scheduling controls up front",
  });
});

test("uses a phone bottom drawer for review cleanup with touch-sized actions", async ({
  testPage,
  prCapture,
}) => {
  await testPage.setViewportSize({ width: 390, height: 844 });
  const jobs = await seedReviewableOverview(testPage);
  await mockStorageDiskCapacity(testPage);
  await testPage.goto("/settings/system/storage");
  await expectStorageActionsFit(testPage);
  await markStorageActionStatusNodes(testPage);
  jobs.setState("queued");
  await testPage.getByTestId("storage-analyze").tap();
  await expect(testPage.getByTestId("storage-analyze")).toHaveAttribute("data-job-state", "queued");
  await expect(testPage.getByTestId("storage-analyze-control").getByRole("status")).toHaveText(
    "Analyzing...",
  );
  await expectStorageActionStatusNodesRetained(testPage);

  await testPage.getByTestId("storage-review-open").tap();
  const drawer = testPage.getByTestId("storage-review-drawer");
  await expect(drawer).toBeVisible();
  for (const id of ["storage-review-cancel", "storage-review-confirm"]) {
    const box = await drawer.getByTestId(id).boundingBox();
    expect(box).not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(44);
  }
  await expect(drawer.getByTestId("storage-review-list")).toBeVisible();
  await prCapture.screenshot("mobile-review-drawer", {
    caption: "Phone cleanup review uses a bottom drawer with fixed reachable footer actions",
  });
  await drawer.getByTestId("storage-review-cancel").tap();
  await expect(drawer).toBeHidden();
  await dwell(200, "negative-assertion", "canceling cleanup review must not post a run");
  expect(jobs.requests.run).toBe(0);

  await testPage.getByTestId("storage-review-open").tap();
  const runRequest = testPage.waitForResponse(
    (response) =>
      response.request().method() === "POST" &&
      new URL(response.url()).pathname === "/api/v1/system/storage/run",
  );
  await testPage.getByTestId("storage-review-confirm").tap();
  const runResponse = await runRequest;
  expect(runResponse.status()).toBe(202);
  expect(jobs.requests.run).toBe(1);
  await expect
    .poll(() => testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);

  await setStoreRole(testPage, "member");
  await expect(testPage.getByTestId("storage-analyze")).toBeDisabled();
  await expect(testPage.getByTestId("storage-review-open")).toBeDisabled();
  await expectStorageActionsFit(testPage);
});

test("sources: phone collapses aliases, keeps failed source unknown and never posts cleanup", async ({
  testPage,
  apiClient,
  prCapture,
}) => {
  await testPage.setViewportSize({ width: 390, height: 844 });
  let runRequests = 0;
  const overviewResponse = await apiClient.rawRequest("GET", "/api/v1/system/storage");
  const overviewBody = (await overviewResponse.json()) as {
    summary?: Record<string, unknown>;
    analysis?: Record<string, unknown>;
    [key: string]: unknown;
  };
  overviewBody.summary = {
    ...(overviewBody.summary ?? {}),
    docker: { availability: false, available: false, warning: "docker unavailable" },
  };
  overviewBody.analysis = {
    ...(overviewBody.analysis ?? {}),
    state: "ready",
    stale: true,
    progress: {
      ...((overviewBody.analysis?.progress as Record<string, unknown> | undefined) ?? {}),
      sources: {
        docker: { state: "failed", error: "docker unavailable" },
        workspaces: { state: "ready", bytes_scanned: 1024 },
      },
    },
  };
  await testPage.route("**/api/v1/system/storage/run", async (route) => {
    runRequests += 1;
    await route.fulfill({ status: 500, json: { error: "must not run" } });
  });
  await testPage.route("**/api/v1/system/storage/disk", (route) =>
    route.fulfill({
      json: {
        path: "/isolated/home",
        total_bytes: 100 * 1024 ** 3,
        used_bytes: 60 * 1024 ** 3,
        available_bytes: 40 * 1024 ** 3,
        used_percent: 60,
        available: true,
        observed_at: "2026-09-28T10:00:00.000Z",
        temporary_roots: [
          {
            requested_path: "/isolated/tmp",
            path: "/isolated/tmp",
            aliases: ["/var/tmp/isolated"],
            total_bytes: 100 * 1024 ** 3,
            used_bytes: 61 * 1024 ** 3,
            available_bytes: 39 * 1024 ** 3,
            used_percent: 61,
            available: true,
            observed_at: "2026-09-28T10:00:00.000Z",
            shared_with_home: false,
          },
          {
            requested_path: "/var/tmp/isolated",
            path: "/var/tmp/isolated",
            aliases: ["/isolated/tmp"],
            total_bytes: 100 * 1024 ** 3,
            used_bytes: 61 * 1024 ** 3,
            available_bytes: 39 * 1024 ** 3,
            used_percent: 61,
            available: true,
            observed_at: "2026-09-28T10:00:00.000Z",
            shared_with_home: false,
          },
        ],
      },
    }),
  );
  await testPage.route("**/api/v1/system/storage", async (route) => {
    if (route.request().method() !== "GET") return route.continue();
    await route.fulfill({ json: overviewBody });
  });
  await mockStorageMaintenanceRuns(testPage, []);
  await testPage.goto("/settings/system/storage");
  await expect(testPage.getByTestId("storage-temporary-disk-capacity-1")).toHaveCount(0);
  await expect(testPage.getByTestId("storage-cleanup-outcome")).toContainText("No cleanups yet");
  await openAllDiskUsage(testPage);
  await expect(testPage.getByTestId("storage-analysis-title")).toBeVisible();
  const dockerSources = testPage.getByTestId("storage-analysis-source-docker");
  await expect(dockerSources.first()).toContainText("Unavailable");
  expect(await dockerSources.count()).toBeGreaterThan(0);
  await expect(testPage.getByTestId("storage-analysis-source-workspaces")).toBeVisible();
  await expect(testPage.getByTestId("storage-resource-system-temporary")).toBeVisible();
  await testPage.getByTestId("storage-overview-card").scrollIntoViewIfNeeded();
  await expect(testPage.getByTestId("storage-analysis-source-docker").first()).toBeVisible();
  await expect
    .poll(() => testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
  await prCapture.screenshot("mobile-sources", {
    caption:
      "Phone All disk usage keeps independent sources and collapsed temporary aliases readable",
    fullPage: true,
  });
  await dwell(200, "negative-assertion", "failed sources must not post a cleanup request");
  expect(runRequests).toBe(0);
});

test("keeps side-by-side actions touchable on a coarse-pointer tablet", async ({ testPage }) => {
  await testPage.setViewportSize({ width: 820, height: 1180 });
  const jobs = await seedReviewableOverview(testPage);
  await mockStorageDiskCapacity(testPage);
  await testPage.goto("/settings/system/storage");
  expect(await testPage.evaluate(() => matchMedia("(pointer: coarse)").matches)).toBe(true);
  await expectStorageActionsFit(testPage);
  const schedulingHelp = await testPage.getByTestId("storage-scheduling-help").boundingBox();
  const firstPreset = await testPage.getByTestId("storage-preset-conservative").boundingBox();
  expect(schedulingHelp).not.toBeNull();
  expect(firstPreset).not.toBeNull();
  expect(firstPreset!.y).toBeGreaterThanOrEqual(schedulingHelp!.y + schedulingHelp!.height);
  for (const id of ["storage-analyze", "storage-review-open"]) {
    await expectStorageActionHitTarget(testPage, id);
  }
  await testPage.getByTestId("storage-review-open").tap();
  const dialog = testPage.getByTestId("storage-review-dialog");
  await expect(dialog).toBeVisible();
  await waitForFiniteAnimations(dialog);
  const option = dialog.getByTestId("storage-review-option-go_cache");
  await expect(option).toBeChecked();
  for (const id of ["storage-review-cancel", "storage-review-confirm"]) {
    const box = await dialog.getByTestId(id).boundingBox();
    expect(box).not.toBeNull();
    expect(box!.height).toBeGreaterThanOrEqual(44);
  }
  await dialog.getByTestId("storage-review-cancel").tap();
  await expect(dialog).toBeHidden();
  await dwell(200, "negative-assertion", "canceling tablet cleanup review must not post a run");
  expect(jobs.requests.run).toBe(0);
  await expectStorageActionsFit(testPage);
});

test("pseudo: keeps phone Storage controls contained in dark theme", async ({
  testPage,
  prCapture,
}) => {
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.emulateMedia({ colorScheme: "dark" });
  await seedReviewableOverview(testPage);
  await mockStorageDiskCapacity(testPage);
  await testPage.goto("/settings/system/storage");
  await testPage
    .context()
    .addCookies([{ name: "kandev_locale", value: "pseudo", url: new URL(testPage.url()).origin }]);
  await testPage.reload();
  await expect(testPage.locator("html")).toHaveAttribute("lang", "pseudo");
  await expectStorageActionsFit(testPage);
  await expect
    .poll(() => testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
  await prCapture.screenshot("mobile-storage-pseudo-dark", {
    caption: "Pseudo-localized phone Storage keeps actions and rules contained in the dark theme",
    fullPage: true,
  });
});
