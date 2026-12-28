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
import { setStoreRole } from "../../helpers/session-store";
import { setOfficeAvailability } from "../../helpers/storage-office-availability";

const failedRun = {
  id: "health-failed",
  trigger: "manual" as const,
  state: "failed" as const,
  settings_snapshot: {} as never,
  result: {
    go_cache: {
      result: { reclaimed_bytes: 0, partial: true, errors: ["future_code"] },
      error: "unexpected cleanup failure",
    },
  },
  message: "go_cache: unexpected cleanup failure",
  started_at: "2026-07-23T12:00:00Z",
};

const healthDisk = {
  path: "/isolated/home",
  total_bytes: 542 * 1024 ** 3,
  used_bytes: 462 * 1024 ** 3,
  available_bytes: 80 * 1024 ** 3,
  used_percent: 85,
  available: true,
  observed_at: "2026-09-28T10:00:00.000Z",
  temporary_roots: [
    {
      requested_path: "/isolated/tmp",
      path: "/isolated/tmp",
      aliases: ["/var/tmp/isolated"],
      total_bytes: 187 * 1024 ** 3,
      used_bytes: 151 * 1024 ** 3,
      available_bytes: 36 * 1024 ** 3,
      used_percent: 81,
      available: true,
      observed_at: "2026-09-28T10:00:00.000Z",
      shared_with_home: false,
    },
  ],
};

async function expectRuleChevronsOperableWithinViewport(page: import("@playwright/test").Page) {
  const chat = page.getByRole("button", { name: "Configuration Chat" });
  await expect(chat).toBeVisible();
  const chatBox = await chat.boundingBox();
  expect(chatBox).not.toBeNull();
  for (const rule of [
    "go-cache",
    "workspaces",
    "docker",
    "dependencies",
    "temporary-artifacts",
    "quarantine",
  ]) {
    const trigger = page.getByTestId(`storage-rule-${rule}-trigger`);
    const chevron = trigger.locator("svg").last();
    const triggerBox = await trigger.boundingBox();
    const chevronBox = await chevron.boundingBox();
    expect(triggerBox).not.toBeNull();
    expect(chevronBox).not.toBeNull();
    expect(triggerBox!.y + triggerBox!.height).toBeLessThanOrEqual(900);
    expect(triggerBox!.x + triggerBox!.width).toBeLessThanOrEqual(chatBox!.x - 8);
    const center = {
      x: chevronBox!.x + chevronBox!.width / 2,
      y: chevronBox!.y + chevronBox!.height / 2,
    };
    const hitsTrigger = await trigger.evaluate((element, point) => {
      const target = document.elementFromPoint(point.x, point.y);
      return target !== null && element.contains(target);
    }, center);
    expect(hitsTrigger).toBe(true);
    await page.mouse.click(center.x, center.y);
    await expect(trigger).toHaveAttribute("aria-expanded", "true");
    await page.mouse.click(center.x, center.y);
    await expect(trigger).toHaveAttribute("aria-expanded", "false");
  }
}

test("health: shows both meters, latest failure and focused History without Host tab", async ({
  testPage,
  prCapture,
}) => {
  await setOfficeAvailability(testPage, false);
  await testPage.setViewportSize({ width: 1440, height: 900 });
  await testPage.route("**/api/v1/system/storage/disk", (route) =>
    route.fulfill({ json: healthDisk }),
  );
  await mockStorageMaintenanceRuns(testPage, [failedRun]);
  await testPage.goto("/settings/system/storage");

  await expect(testPage.getByTestId("storage-main-disk-meter")).toContainText("85% used");
  await expect(testPage.getByTestId("storage-main-disk-meter")).toContainText(
    "80 GB free of 542 GB",
  );
  await expect(testPage.getByTestId("storage-temporary-disk-capacity-0")).toContainText("81% used");
  await expect(testPage.getByTestId("storage-cleanup-outcome")).toContainText(
    "Last cleanup failed.",
  );
  await expect(testPage.getByTestId("storage-scheduling-enabled")).toBeVisible();
  await expect(testPage.getByRole("tab", { name: "Host", exact: true })).toHaveCount(0);
  await expect
    .poll(async () => testPage.getByTestId("storage-rule-go-cache-trigger").boundingBox())
    .not.toBeNull();
  const lastRule = await testPage.getByTestId("storage-rule-quarantine-trigger").boundingBox();
  expect(lastRule).not.toBeNull();
  expect(lastRule!.y + lastRule!.height).toBeLessThanOrEqual(900);
  await expectRuleChevronsOperableWithinViewport(testPage);
  await prCapture.screenshot("storage-health", {
    caption: "Desktop Storage shows both disk meters, latest failure and cleanup rules",
  });

  await testPage.getByTestId("storage-cleanup-history-link").click();
  const failedTrigger = testPage
    .getByTestId("storage-run-health-failed")
    .locator("[data-slot='accordion-trigger']");
  await expect(failedTrigger).toHaveAttribute("aria-expanded", "true");
  await expect(failedTrigger).toBeFocused();
  await prCapture.screenshot("storage-health-history", {
    caption: "History focuses the failed cleanup row opened from the outcome strip",
  });
});

test("sources: keeps sources independent, aliases collapsed and never posts cleanup", async ({
  testPage,
  apiClient,
  prCapture,
}) => {
  await testPage.setViewportSize({ width: 1440, height: 900 });
  let analyzeRequests = 0;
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
  await testPage.route("**/api/v1/system/storage/analyze", async (route) => {
    analyzeRequests += 1;
    await route.fulfill({ status: 202, json: { job_id: "sources-analysis" } });
  });
  await testPage.route("**/api/v1/system/jobs/sources-analysis", (route) =>
    route.fulfill({
      json: {
        id: "sources-analysis",
        kind: "storage-analysis",
        state: "succeeded",
        started_at: new Date().toISOString(),
      },
    }),
  );
  await testPage.route("**/api/v1/system/storage/disk", (route) =>
    route.fulfill({
      json: {
        ...healthDisk,
        temporary_roots: [
          healthDisk.temporary_roots[0],
          {
            ...healthDisk.temporary_roots[0],
            requested_path: "/var/tmp/isolated",
            aliases: ["/isolated/tmp"],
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
  await expect(testPage.getByTestId("storage-cleanup-outcome")).toContainText("No cleanups yet");
  await expect(testPage.getByTestId("storage-temporary-disk-capacity-1")).toHaveCount(0);
  await openAllDiskUsage(testPage);
  await expect(testPage.getByTestId("storage-analysis-title")).toBeVisible();
  await expect(testPage.getByTestId("storage-quarantine-card")).toBeVisible();
  const dockerSources = testPage.getByTestId("storage-analysis-source-docker");
  await expect(dockerSources.first()).toContainText("Unavailable");
  expect(await dockerSources.count()).toBeGreaterThan(0);
  await expect(testPage.getByTestId("storage-analysis-source-workspaces")).toBeVisible();
  await testPage.getByTestId("storage-analyze").click();
  await expect.poll(() => analyzeRequests).toBe(1);
  await expect(testPage.getByTestId("storage-analyze")).toHaveAttribute(
    "data-job-state",
    "succeeded",
  );
  const toast = testPage.getByTestId("toast-message");
  if ((await toast.count()) > 0) {
    await toast.getByRole("button").last().click();
  }
  await testPage.getByTestId("storage-overview-card").scrollIntoViewIfNeeded();
  await expect(testPage.getByTestId("storage-analysis-source-docker").first()).toBeVisible();
  await expect
    .poll(() => testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
    .toBe(true);
  await prCapture.screenshot("storage-sources", {
    caption: "Desktop All disk usage keeps independent sources and collapsed aliases readable",
    fullPage: true,
  });
  expect(runRequests).toBe(0);
});

test("fits compact actions side by side across widths and phone", async ({
  testPage,
  prCapture,
}) => {
  await testPage.emulateMedia({ colorScheme: "dark" });
  await mockStorageActionJobs(testPage);
  await mockStorageDiskCapacity(testPage);
  await testPage.setViewportSize({ width: 1024, height: 900 });
  await testPage.goto("/settings/system/storage");
  await expect(testPage.getByTestId("storage-analyze")).toBeVisible();
  await expectStorageActionsFit(testPage);
  await prCapture.screenshot("actions-constrained", {
    caption: "Storage actions stay side by side in a constrained desktop section",
  });
  for (const width of [320, 393, 639, 640, 767, 768, 1024, 1400]) {
    await testPage.setViewportSize({ width, height: 900 });
    await expectStorageActionsFit(testPage);
    await expectStorageActionHitTarget(testPage, "storage-analyze");
    await expectStorageActionHitTarget(testPage, "storage-review-open");
  }
  await testPage.setViewportSize({ width: 1440, height: 900 });
  await expectStorageActionsFit(testPage);
  await prCapture.screenshot("actions-wide", {
    caption: "Wide Storage keeps Analyze and Review cleanup together",
  });
});

test("keeps localized Analyze status, keyboard access and member gating", async ({
  testPage,
  prCapture,
}) => {
  const jobs = await mockStorageActionJobs(testPage);
  await mockStorageDiskCapacity(testPage);
  await testPage.setViewportSize({ width: 1024, height: 900 });
  await testPage.goto("/settings/preferences/appearance");
  await testPage.getByLabel("Display language").click();
  await testPage
    .getByRole("listbox")
    .getByRole("option", { name: /Português/ })
    .click();
  await expect(testPage.locator("html")).toHaveAttribute("lang", "pt-pt");
  try {
    await testPage.goto("/settings/system/storage");
    await markStorageActionStatusNodes(testPage);
    jobs.setState("queued");
    await testPage.getByTestId("storage-analyze").click();
    await expect(testPage.getByTestId("storage-analyze")).toHaveAttribute(
      "data-job-state",
      "queued",
    );
    await expect(testPage.getByTestId("storage-analyze-control").getByRole("status")).toHaveText(
      "A analisar...",
    );
    await expect(testPage.getByTestId("storage-analyze")).toHaveAccessibleName("Analisar");
    await expect(testPage.getByTestId("storage-review-open")).toHaveAccessibleName("Rever limpeza");
    await expectStorageActionsFit(testPage);
    await expectStorageActionStatusNodesRetained(testPage);
    jobs.setState("succeeded");
    await testPage.getByTestId("storage-analyze").click();
    await expect(testPage.getByTestId("storage-analyze")).toHaveText("Análise concluída");
    await prCapture.screenshot("actions-translated", {
      caption: "Portuguese completion labels fit the side-by-side actions",
    });
    // The invoker is disabled while an action is pending, and StorageActionButton
    // remounts it when that reason clears, which drops focus. Wait for the enabled
    // control, then retry focus and the key press together until the dialog opens.
    const reviewInvoker = testPage.getByTestId("storage-review-open");
    const reviewDialog = testPage.getByTestId("storage-review-dialog");
    await expect(reviewInvoker).toBeEnabled();
    await expect(async () => {
      if (await reviewDialog.isVisible()) return;
      await reviewInvoker.focus();
      await testPage.keyboard.press("Enter");
      await expect(reviewDialog).toBeVisible({ timeout: 1_000 });
    }).toPass();
    await testPage.keyboard.press("Escape");
    await expect(testPage.getByTestId("storage-review-dialog")).toBeHidden();
    await setStoreRole(testPage, "member");
    await expect(testPage.getByTestId("storage-analyze")).toBeDisabled();
    await expect(testPage.getByTestId("storage-review-open")).toBeDisabled();
    await expectStorageActionsFit(testPage);
  } finally {
    await setStoreRole(testPage, "admin");
    await testPage.context().clearCookies({ name: "kandev_locale" });
  }
});

test("pseudo: keeps Storage overview controls contained in dark theme", async ({
  testPage,
  prCapture,
}) => {
  await setOfficeAvailability(testPage, false);
  await testPage.setViewportSize({ width: 1440, height: 900 });
  await testPage.emulateMedia({ colorScheme: "dark" });
  const jobs = await mockStorageActionJobs(testPage);
  jobs.setSnapshot(
    storageBarsSnapshot({
      goCache: 84 * 1024 ** 3,
      goCacheCleanupEligible: 84 * 1024 ** 3,
    }),
  );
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
  await prCapture.screenshot("storage-pseudo-dark", {
    caption: "Pseudo-localized Storage overview stays contained in the dark theme",
    fullPage: true,
  });
});
