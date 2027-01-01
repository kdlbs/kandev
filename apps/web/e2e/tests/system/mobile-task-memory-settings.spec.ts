import { expect, test } from "../../fixtures/test-base";
import { expectElementsNotToIntersect } from "../../helpers/layout-assertions";
import { MobileKanbanPage } from "../../pages/mobile-kanban-page";
import type { TaskMemorySettingsValue } from "../../../lib/types/system-task-memory";
import {
  formatTaskMemorySize,
  requestTaskMemorySettings,
  restoreTaskMemorySettings,
  TASK_MEMORY_GIB,
  TASK_MEMORY_SETTINGS_PATH,
  taskMemoryResponse,
} from "../../helpers/task-memory-settings";
import { openTaskBehaviorRuntime } from "../../helpers/settings-composition";

const LOCAL_LABEL = "Limit memory for tasks on this computer";

let baseline: TaskMemorySettingsValue | undefined;

test.beforeEach(async ({ apiClient }) => {
  baseline = (await requestTaskMemorySettings(apiClient, "GET")).settings;
  await requestTaskMemorySettings(apiClient, "PATCH", { mode: "off", remote: false });
});

test.afterEach(async ({ apiClient }) => {
  if (!baseline) return;
  await restoreTaskMemorySettings(apiClient, baseline);
  baseline = undefined;
});

async function openTaskMemoryOnPhone(testPage: Parameters<typeof openTaskBehaviorRuntime>[0]) {
  await testPage.setViewportSize({ width: 390, height: 844 });
  const mobile = new MobileKanbanPage(testPage);
  await mobile.goto();
  await mobile.mobileMenuButton.click();
  await testPage
    .getByTestId("app-nav-sheet")
    .getByRole("link", { name: "Settings", exact: true })
    .click();
  await testPage
    .getByTestId("settings-index")
    .getByRole("link", { name: /^Task Behavior/ })
    .click();
  await openTaskBehaviorRuntime(testPage);
}

test("saves custom size and remote on a phone, keeps the info drawer and touch targets usable", async ({
  testPage,
  apiClient,
  prCapture,
}) => {
  const initial = await requestTaskMemorySettings(apiClient, "GET");
  await openTaskMemoryOnPhone(testPage);
  const card = testPage.getByTestId("task-memory-settings");
  const localToggle = card.getByTestId("task-memory-local-enabled");
  const localTouch = card.getByTestId("task-memory-local-enabled-touch-target");
  const remoteToggle = card.getByTestId("task-memory-remote-enabled");
  const remoteTouch = card.getByTestId("task-memory-remote-enabled-touch-target");

  for (const target of [localTouch, remoteTouch]) {
    const box = await target.boundingBox();
    expect(box).not.toBeNull();
    expect(box!.width).toBeGreaterThanOrEqual(44);
    expect(box!.height).toBeGreaterThanOrEqual(44);
  }
  await expect(card.getByRole("slider")).toHaveCount(0);

  await localToggle.tap();
  const slider = card.getByRole("slider");
  await expect(slider).toBeVisible();
  const sliderTouchArea = await card.getByTestId("task-memory-slider").boundingBox();
  expect(sliderTouchArea).not.toBeNull();
  expect(sliderTouchArea!.height).toBeGreaterThanOrEqual(44);
  await expect(card.getByTestId("task-memory-for-tasks")).toHaveText(
    `${formatTaskMemorySize(initial.automatic_bytes)} for tasks`,
  );

  await card.getByRole("button", { name: `About ${LOCAL_LABEL}` }).tap();
  const help = testPage.getByRole("dialog");
  await expect(help).toContainText("On this computer");
  await expect(help).toContainText("All tasks share this memory");
  await expect(help).toContainText("Remote tasks");
  await expect(help).toContainText("Changes apply to new sessions");
  await prCapture.screenshot("mobile-info");
  await testPage.setViewportSize({ width: 568, height: 320 });
  const lastLine = help.getByText("Changes apply to new sessions");
  await lastLine.scrollIntoViewIfNeeded();
  await expect(lastLine).toBeInViewport();
  await expect(help.getByRole("button", { name: "Close" })).toBeInViewport({ ratio: 1 });
  await prCapture.screenshot("mobile-info-landscape");
  await testPage.setViewportSize({ width: 390, height: 844 });
  await help.getByRole("button", { name: "Close" }).tap();
  await expect(help).toHaveCount(0);

  await slider.press("Home");
  await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Custom");
  const customValue = Number(await slider.getAttribute("aria-valuenow"));
  expect(customValue).toBeGreaterThanOrEqual(1);
  await expect(card.getByTestId("task-memory-kept-free")).toHaveText(
    `${formatTaskMemorySize(initial.usable_bytes - customValue * TASK_MEMORY_GIB)} kept free`,
  );

  await remoteToggle.tap();
  const warning = card.getByTestId("task-memory-remote-warning");
  await expect(warning).toBeVisible();
  const saveBar = testPage.getByTestId("settings-floating-save");
  await expect(saveBar).toBeVisible();
  await warning.scrollIntoViewIfNeeded();
  await prCapture.screenshot("mobile-draft");
  await expectElementsNotToIntersect(localTouch, saveBar);
  await expectElementsNotToIntersect(remoteTouch, saveBar);

  const saveResponse = testPage.waitForResponse(
    (response) =>
      response.request().method() === "PATCH" &&
      new URL(response.url()).pathname === TASK_MEMORY_SETTINGS_PATH,
  );
  await saveBar.getByRole("button", { name: "Save changes" }).tap();
  expect((await saveResponse).status()).toBe(200);
  await expect(saveBar).not.toBeVisible({ timeout: 5000 });

  await testPage.reload();
  await openTaskBehaviorRuntime(testPage);
  await expect(localToggle).toHaveAttribute("aria-checked", "true");
  await expect(remoteToggle).toHaveAttribute("aria-checked", "true");
  await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Custom");
  await expect(card.getByRole("slider")).toHaveAttribute("aria-valuenow", String(customValue));
  await expect(card.getByTestId("task-memory-remote-warning")).toHaveCount(0);

  await card.getByRole("button", { name: "Use automatic" }).tap();
  await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Automatic");
  const automaticResponse = testPage.waitForResponse(
    (response) =>
      response.request().method() === "PATCH" &&
      new URL(response.url()).pathname === TASK_MEMORY_SETTINGS_PATH,
  );
  await testPage
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: "Save changes" })
    .tap();
  expect((await automaticResponse).status()).toBe(200);
  await testPage.reload();
  await openTaskBehaviorRuntime(testPage);
  await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Automatic");
  await expect(remoteToggle).toHaveAttribute("aria-checked", "true");
  expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
    await testPage.evaluate(() => document.documentElement.clientWidth),
  );
  await expect(testPage.getByTestId("settings-scroll-container")).toHaveCSS("overflow-y", "auto");
});

test("pauses and resumes from routed active state on a phone with full-width actions", async ({
  testPage,
  prCapture,
}) => {
  let paused = false;
  const patchBodies: Record<string, unknown>[] = [];
  await testPage.route(`**${TASK_MEMORY_SETTINGS_PATH}`, async (route) => {
    const method = route.request().method();
    if (method === "PATCH") {
      const body = route.request().postDataJSON() as Record<string, unknown>;
      patchBodies.push(body);
      paused = body.paused === true;
    }
    if (method !== "GET" && method !== "PATCH") {
      await route.continue();
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(
        taskMemoryResponse({
          settings: { mode: "automatic" },
          state: paused ? "paused" : "active",
          kill_count: 3,
        }),
      ),
    });
  });
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto("/settings/preferences/task-behavior");
  await openTaskBehaviorRuntime(testPage);
  const card = testPage.getByTestId("task-memory-settings");
  await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Active");
  await expect(card.getByTestId("task-memory-kill-count")).toHaveText("3 processes stopped");
  await expect(card.getByTestId("task-memory-for-tasks")).toHaveText("16.5 GB for tasks");
  await expect(card.getByTestId("task-memory-kept-free")).toHaveText("5.5 GB kept free");
  await card.getByRole("button", { name: "Pause limit" }).scrollIntoViewIfNeeded();
  await prCapture.screenshot("mobile-active");

  const slider = card.getByRole("slider");
  await slider.press("ArrowLeft");
  await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Custom");
  await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Active at 16.5 GB");
  const customValue = await slider.getAttribute("aria-valuenow");

  const status = card.getByTestId("task-memory-status");
  const statusBox = await status.boundingBox();
  const pauseButton = card.getByRole("button", { name: "Pause limit" });
  const pauseBox = await pauseButton.boundingBox();
  expect(statusBox).not.toBeNull();
  expect(pauseBox).not.toBeNull();
  expect(pauseBox!.height).toBeGreaterThanOrEqual(44);
  expect(Math.abs(pauseBox!.width - statusBox!.width)).toBeLessThanOrEqual(1);
  await pauseButton.tap();
  await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Paused");
  expect(patchBodies.at(-1)).toEqual({ paused: true });
  await expect(card.getByTestId("task-memory-state-description")).toHaveText(
    "No limit until you resume or Kandev restarts.",
  );
  await expect(slider).toHaveAttribute("aria-valuenow", customValue ?? "");

  const resumeButton = card.getByRole("button", { name: "Resume" });
  const resumeBox = await resumeButton.boundingBox();
  expect(resumeBox).not.toBeNull();
  expect(resumeBox!.height).toBeGreaterThanOrEqual(44);
  expect(Math.abs(resumeBox!.width - statusBox!.width)).toBeLessThanOrEqual(1);
  await resumeButton.tap();
  await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Active at 16.5 GB");
  expect(patchBodies.at(-1)).toEqual({ paused: false });
  await expect(slider).toHaveAttribute("aria-valuenow", customValue ?? "");
});

test("shows and copies the lingering command on a phone", async ({ testPage, prCapture }) => {
  const command = "sudo loginctl enable-linger worker";
  await testPage.route(`**${TASK_MEMORY_SETTINGS_PATH}`, async (route) => {
    if (route.request().method() !== "GET") {
      await route.continue();
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(
        taskMemoryResponse({
          settings: { mode: "automatic" },
          state: "unavailable",
          reason: "linger_disabled",
          enable_command: command,
          kill_count: null,
        }),
      ),
    });
  });
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto("/settings/preferences/task-behavior");
  await openTaskBehaviorRuntime(testPage);
  const card = testPage.getByTestId("task-memory-settings");
  await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Unavailable");
  await expect(card.getByTestId("task-memory-state-description")).toContainText(
    "Linux must keep your user services running",
  );
  await expect(card.getByTestId("task-memory-enable-command")).toHaveText(command);
  const copyButton = card.getByRole("button", { name: "Copy command" });
  const copyBox = await copyButton.boundingBox();
  expect(copyBox).not.toBeNull();
  expect(copyBox!.height).toBeGreaterThanOrEqual(44);
  await copyButton.tap();
  await expect(card.getByText("Command copied.")).toBeVisible();
  await prCapture.screenshot("mobile-linger");
  expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
    await testPage.evaluate(() => document.documentElement.clientWidth),
  );
});

test("keeps local disabled with Linux only on a phone while remote saves", async ({ testPage }) => {
  let remote = false;
  await testPage.route(`**${TASK_MEMORY_SETTINGS_PATH}`, async (route) => {
    const method = route.request().method();
    if (method === "PATCH") {
      const body = route.request().postDataJSON() as Record<string, unknown>;
      if (typeof body.remote === "boolean") remote = body.remote;
    }
    if (method !== "GET" && method !== "PATCH") {
      await route.continue();
      return;
    }
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify(
        taskMemoryResponse({
          settings: { mode: "off", remote },
          state: "unavailable",
          reason: "unsupported_platform",
          kill_count: null,
        }),
      ),
    });
  });
  await testPage.setViewportSize({ width: 390, height: 844 });
  await testPage.goto("/settings/preferences/task-behavior");
  await openTaskBehaviorRuntime(testPage);
  const card = testPage.getByTestId("task-memory-settings");
  const localToggle = card.getByTestId("task-memory-local-enabled");
  const remoteToggle = card.getByTestId("task-memory-remote-enabled");
  await expect(localToggle).toBeDisabled();
  await expect(card.getByTestId("task-memory-linux-only")).toHaveText("Linux only");
  await expect(card.getByRole("slider")).toHaveCount(0);
  await expect(card.getByTestId("task-memory-status")).toHaveCount(0);

  await remoteToggle.tap();
  await expect(card.getByTestId("task-memory-remote-warning")).toBeVisible();
  const saveResponse = testPage.waitForResponse(
    (response) =>
      response.request().method() === "PATCH" &&
      new URL(response.url()).pathname === TASK_MEMORY_SETTINGS_PATH,
  );
  await testPage
    .getByTestId("settings-floating-save")
    .getByRole("button", { name: "Save changes" })
    .tap();
  expect((await saveResponse).status()).toBe(200);
  await expect(card.getByTestId("task-memory-remote-warning")).toHaveCount(0);
  await expect(remoteToggle).toHaveAttribute("aria-checked", "true");
  await testPage.reload();
  await openTaskBehaviorRuntime(testPage);
  await expect(remoteToggle).toHaveAttribute("aria-checked", "true");
  await expect(localToggle).toBeDisabled();
  expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
    await testPage.evaluate(() => document.documentElement.clientWidth),
  );
});
