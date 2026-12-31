import { expect, test } from "../../fixtures/test-base";
import type {
  TaskMemorySettingsResponse,
  TaskMemorySettingsValue,
} from "../../../lib/types/system-task-memory";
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

test.describe.serial("Task memory task behavior settings", () => {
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

  test("finds Task memory, keeps drafts through a failed save, and saves custom and remote across reloads", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    const initial = await requestTaskMemorySettings(apiClient, "GET");
    const usableGiB = Math.max(1, Math.floor(initial.usable_bytes / TASK_MEMORY_GIB));

    await testPage.goto("/settings/preferences/appearance");
    const settingsNav = testPage.getByTestId("app-sidebar-settings-mode");
    await settingsNav.getByRole("searchbox", { name: "Search settings" }).fill("task memory");
    await settingsNav
      .getByRole("link")
      .filter({ hasText: /^Task memory/ })
      .click();
    await expect(testPage).toHaveURL(/\/settings\/preferences\/task-behavior#setting-task-memory$/);
    await openTaskBehaviorRuntime(testPage);
    await expect(testPage.locator('[data-settings-target="setting-task-memory"]')).toHaveAttribute(
      "data-settings-target-highlight",
      "true",
    );

    const card = testPage.getByTestId("task-memory-settings");
    const localToggle = card.getByTestId("task-memory-local-enabled");
    const remoteToggle = card.getByTestId("task-memory-remote-enabled");
    await expect(localToggle).toHaveAttribute("aria-checked", "false");
    await expect(remoteToggle).toHaveAttribute("aria-checked", "false");
    await expect(card.getByRole("slider")).toHaveCount(0);
    await expect(card.getByTestId("task-memory-status")).toHaveCount(0);

    const info = card.getByRole("button", { name: `About ${LOCAL_LABEL}` });
    await info.hover();
    const tooltip = testPage.getByRole("tooltip");
    await expect(tooltip).toContainText("On this computer");
    await expect(tooltip).toContainText("All tasks share this memory");
    await expect(tooltip).toContainText("Docker, Kubernetes, Sprites and plugins");
    await expect(tooltip).toContainText("Changes apply to new sessions");
    await prCapture.screenshot("desktop-info");
    await testPage.mouse.move(0, 0);
    await expect(testPage.getByRole("tooltip")).toHaveCount(0);
    await info.focus();
    await expect(testPage.getByRole("tooltip")).toContainText("Remote tasks");
    await testPage.keyboard.press("Escape");

    await localToggle.click();
    const slider = card.getByRole("slider");
    await expect(slider).toBeVisible();
    await expect(slider).toHaveAttribute("aria-valuemax", String(usableGiB));
    await expect(slider).toHaveAttribute("aria-valuetext", /GB$/);
    await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Automatic");
    await expect(card.getByTestId("task-memory-state-badge")).toHaveCount(0);
    await expect(card.getByTestId("task-memory-for-tasks")).toHaveText(
      `${formatTaskMemorySize(initial.automatic_bytes)} for tasks`,
    );
    await expect(card.getByTestId("task-memory-kept-free")).toHaveText(
      `${formatTaskMemorySize(initial.usable_bytes - initial.automatic_bytes)} kept free`,
    );

    await slider.focus();
    await testPage.keyboard.press("ArrowLeft");
    await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Custom");
    const customValue = Number(await slider.getAttribute("aria-valuenow"));
    expect(customValue).toBeGreaterThanOrEqual(1);
    await expect(card.getByTestId("task-memory-for-tasks")).toHaveText(
      `${formatTaskMemorySize(customValue * TASK_MEMORY_GIB)} for tasks`,
    );
    await expect(card.getByTestId("task-memory-kept-free")).toHaveText(
      `${formatTaskMemorySize(initial.usable_bytes - customValue * TASK_MEMORY_GIB)} kept free`,
    );

    await remoteToggle.click();
    const warning = card.getByTestId("task-memory-remote-warning");
    await expect(warning).toContainText(
      "Running sessions keep their current limit. This change applies to new sessions.",
    );
    await card
      .getByTestId("task-memory-remote-row")
      .evaluate((row) => row.scrollIntoView({ block: "center" }));
    await prCapture.screenshot("desktop-draft");

    const patchBodies: Record<string, unknown>[] = [];
    let failNextPatch = true;
    await testPage.route(`**${TASK_MEMORY_SETTINGS_PATH}`, async (route) => {
      if (route.request().method() !== "PATCH") {
        await route.continue();
        return;
      }
      patchBodies.push(route.request().postDataJSON() as Record<string, unknown>);
      if (failNextPatch) {
        failNextPatch = false;
        await route.fulfill({
          status: 500,
          contentType: "application/json",
          body: JSON.stringify({ error: "save failed" }),
        });
        return;
      }
      await route.continue();
    });

    const saveButton = testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" });
    const failedSave = testPage.waitForResponse(
      (response) =>
        response.request().method() === "PATCH" &&
        new URL(response.url()).pathname === TASK_MEMORY_SETTINGS_PATH,
    );
    await saveButton.click();
    expect((await failedSave).status()).toBe(500);
    await expect(card.getByTestId("task-memory-save-error")).toBeVisible();
    await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Custom");
    await expect(slider).toHaveAttribute("aria-valuenow", String(customValue));
    await expect(remoteToggle).toHaveAttribute("aria-checked", "true");
    await expect(warning).toBeVisible();

    const retriedSave = testPage.waitForResponse(
      (response) =>
        response.request().method() === "PATCH" &&
        new URL(response.url()).pathname === TASK_MEMORY_SETTINGS_PATH,
    );
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Retry save" })
      .click();
    expect((await retriedSave).status()).toBe(200);
    expect(patchBodies.at(-1)).toEqual({
      mode: "custom",
      custom_gib: customValue,
      remote: true,
    });
    await expect(warning).toHaveCount(0);
    await expect(card.getByTestId("task-memory-save-error")).toHaveCount(0);

    await testPage.reload();
    await openTaskBehaviorRuntime(testPage);
    await expect(localToggle).toHaveAttribute("aria-checked", "true");
    await expect(remoteToggle).toHaveAttribute("aria-checked", "true");
    await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Custom");
    await expect(card.getByRole("slider")).toHaveAttribute("aria-valuenow", String(customValue));
    await expect(warning).toHaveCount(0);

    await card.getByRole("button", { name: "Use automatic" }).click();
    await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Automatic");
    const automaticSave = testPage.waitForResponse(
      (response) =>
        response.request().method() === "PATCH" &&
        new URL(response.url()).pathname === TASK_MEMORY_SETTINGS_PATH,
    );
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .click();
    expect((await automaticSave).status()).toBe(200);
    await testPage.reload();
    await openTaskBehaviorRuntime(testPage);
    await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Automatic");
    await expect(remoteToggle).toHaveAttribute("aria-checked", "true");
    await expect(localToggle).toHaveAttribute("aria-checked", "true");
    const persisted = await requestTaskMemorySettings(apiClient, "GET");
    expect(persisted.settings).toMatchObject({ mode: "automatic", remote: true });
  });

  test("pauses and resumes from routed active state while keeping the draft", async ({
    testPage,
    prCapture,
  }) => {
    const patchBodies: Record<string, unknown>[] = [];
    let paused = false;
    await testPage.route(`**${TASK_MEMORY_SETTINGS_PATH}`, async (route) => {
      const method = route.request().method();
      if (method === "GET") {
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
        return;
      }
      if (method === "PATCH") {
        const body = route.request().postDataJSON() as Record<string, unknown>;
        patchBodies.push(body);
        paused = body.paused === true;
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
        return;
      }
      await route.continue();
    });

    await testPage.goto("/settings/preferences/task-behavior");
    await openTaskBehaviorRuntime(testPage);
    const card = testPage.getByTestId("task-memory-settings");
    await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Automatic");
    await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Active");
    await expect(card.getByTestId("task-memory-kill-count")).toHaveText("3 processes stopped");
    await expect(card.getByTestId("task-memory-for-tasks")).toHaveText("16.5 GB for tasks");
    await expect(card.getByTestId("task-memory-kept-free")).toHaveText("5.5 GB kept free");
    await card
      .getByTestId("task-memory-remote-row")
      .evaluate((row) => row.scrollIntoView({ block: "center" }));
    await prCapture.screenshot("desktop-active");
    await testPage.emulateMedia({ colorScheme: "dark" });
    await prCapture.screenshot("desktop-active-dark");
    await testPage.emulateMedia({ colorScheme: "light" });

    const slider = card.getByRole("slider");
    await slider.focus();
    await testPage.keyboard.press("ArrowLeft");
    await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Custom");
    await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Active at 16.5 GB");
    const customValue = await slider.getAttribute("aria-valuenow");

    const pauseResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "PATCH" &&
        new URL(response.url()).pathname === TASK_MEMORY_SETTINGS_PATH,
    );
    await card.getByRole("button", { name: "Pause limit" }).click();
    expect((await pauseResponse).status()).toBe(200);
    expect(patchBodies.at(-1)).toEqual({ paused: true });
    await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Paused");
    await card
      .getByTestId("task-memory-remote-row")
      .evaluate((row) => row.scrollIntoView({ block: "center" }));
    await prCapture.screenshot("desktop-paused");
    await expect(card.getByTestId("task-memory-state-description")).toHaveText(
      "No limit until you resume or Kandev restarts.",
    );
    await expect(slider).toHaveAttribute("aria-valuenow", customValue ?? "");
    await expect(card.getByTestId("task-memory-mode-badge")).toHaveText("Custom");

    const resumeResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "PATCH" &&
        new URL(response.url()).pathname === TASK_MEMORY_SETTINGS_PATH,
    );
    await card.getByRole("button", { name: "Resume" }).click();
    expect((await resumeResponse).status()).toBe(200);
    expect(patchBodies.at(-1)).toEqual({ paused: false });
    await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Active at 16.5 GB");
    await expect(slider).toHaveAttribute("aria-valuenow", customValue ?? "");
  });

  test("renders routed restart and inherited states without management actions", async ({
    testPage,
  }) => {
    let state: TaskMemorySettingsResponse["state"] = "restart_required";
    await testPage.route(`**${TASK_MEMORY_SETTINGS_PATH}`, async (route) => {
      if (route.request().method() !== "GET") {
        await route.continue();
        return;
      }
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(taskMemoryResponse({ settings: { mode: "automatic" }, state })),
      });
    });
    await testPage.goto("/settings/preferences/task-behavior");
    await openTaskBehaviorRuntime(testPage);
    const card = testPage.getByTestId("task-memory-settings");
    await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Restart needed");
    await expect(card.getByTestId("task-memory-state-description")).toHaveText(
      "The limit starts after Kandev restarts. Running tasks continue.",
    );
    await expect(card.getByRole("button", { name: "Pause limit" })).toHaveCount(0);

    state = "inherited";
    await testPage.reload();
    await openTaskBehaviorRuntime(testPage);
    await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Inherited");
    await expect(card.getByTestId("task-memory-state-description")).toHaveText(
      "Set by the Kandev that runs this one.",
    );
  });

  test("shows the lingering command and copies it", async ({ testPage, prCapture }) => {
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
    await testPage.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    await testPage.goto("/settings/preferences/task-behavior");
    await openTaskBehaviorRuntime(testPage);
    const card = testPage.getByTestId("task-memory-settings");
    await expect(card.getByTestId("task-memory-state-badge")).toHaveText("Unavailable");
    await expect(card.getByTestId("task-memory-state-description")).toHaveText(
      "Linux must keep your user services running. Run this once:",
    );
    await expect(card.getByTestId("task-memory-enable-command")).toHaveText(command);
    await card.getByRole("button", { name: "Copy command" }).click();
    await expect(card.getByText("Command copied.")).toBeVisible();
    expect(await testPage.evaluate(() => navigator.clipboard.readText())).toBe(command);
    await card
      .getByTestId("task-memory-remote-row")
      .evaluate((row) => row.scrollIntoView({ block: "center" }));
    await prCapture.screenshot("desktop-linger");
  });

  test("disables local on routed unsupported platforms while remote saves and reloads", async ({
    testPage,
    prCapture,
  }) => {
    let remote = false;
    const patchBodies: Record<string, unknown>[] = [];
    await testPage.route(`**${TASK_MEMORY_SETTINGS_PATH}`, async (route) => {
      const method = route.request().method();
      if (method === "PATCH") {
        const body = route.request().postDataJSON() as Record<string, unknown>;
        patchBodies.push(body);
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
    await testPage.goto("/settings/preferences/task-behavior");
    await openTaskBehaviorRuntime(testPage);
    const card = testPage.getByTestId("task-memory-settings");
    const localToggle = card.getByTestId("task-memory-local-enabled");
    const remoteToggle = card.getByTestId("task-memory-remote-enabled");
    await expect(localToggle).toBeDisabled();
    await expect(localToggle).toHaveAttribute("aria-checked", "false");
    await expect(card.getByTestId("task-memory-linux-only")).toHaveText("Linux only");
    await prCapture.screenshot("desktop-linux-only");
    await expect(card.getByTestId("task-memory-local-row")).toContainText(
      "Not available when Kandev runs on macOS or Windows.",
    );
    await expect(card.getByRole("slider")).toHaveCount(0);
    await expect(card.getByTestId("task-memory-status")).toHaveCount(0);
    await expect(remoteToggle).toBeEnabled();
    await expect(remoteToggle).toHaveAttribute("aria-checked", "false");

    await remoteToggle.click();
    const warning = card.getByTestId("task-memory-remote-warning");
    await expect(warning).toBeVisible();
    const saveResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "PATCH" &&
        new URL(response.url()).pathname === TASK_MEMORY_SETTINGS_PATH,
    );
    await testPage
      .getByTestId("settings-floating-save")
      .getByRole("button", { name: "Save changes" })
      .click();
    expect((await saveResponse).status()).toBe(200);
    expect(patchBodies).toEqual([{ remote: true }]);
    await expect(warning).toHaveCount(0);
    await expect(remoteToggle).toHaveAttribute("aria-checked", "true");

    await testPage.reload();
    await openTaskBehaviorRuntime(testPage);
    await expect(remoteToggle).toHaveAttribute("aria-checked", "true");
    await expect(localToggle).toBeDisabled();
    await expect(localToggle).toHaveAttribute("aria-checked", "false");
    await expect(card.getByTestId("task-memory-remote-warning")).toHaveCount(0);
    await expect(card.getByTestId("task-memory-linux-only")).toHaveText("Linux only");
  });
});
