import { expect, test } from "../../fixtures/test-base";
import type { Page } from "@playwright/test";

async function expectContained(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(
    await page.evaluate(() => document.documentElement.clientWidth),
  );
}

test.describe("Mobile settings composition", () => {
  test("task behavior keeps grouped rows inside one phone scroll region", async ({
    testPage,
    prCapture,
  }) => {
    await testPage.goto("/settings/preferences/task-behavior");

    const page = testPage.getByTestId("task-behavior-settings");
    const runtime = testPage.getByTestId("task-behavior-runtime");
    await expect(page).toBeVisible();
    await expect(testPage.getByTestId("task-behavior-group")).toHaveCount(2);
    await prCapture.screenshot("settings-frame-phone", {
      caption: "Task Behavior settings in the standard phone page frame",
    });

    await testPage.getByRole("tab", { name: "Runtime", exact: true }).tap();
    await expect(runtime.locator("details")).toHaveCount(0);
    await expect(testPage.getByTestId("message-queue-settings")).toBeVisible();

    const summaryBox = await testPage
      .getByRole("tab", { name: "Runtime", exact: true })
      .boundingBox();
    const queueBox = await testPage.getByTestId("message-queue-settings").boundingBox();
    const viewport = testPage.viewportSize();
    expect(summaryBox).not.toBeNull();
    expect(queueBox).not.toBeNull();
    expect(viewport).not.toBeNull();
    expect(queueBox!.x).toBeGreaterThanOrEqual(0);
    expect(queueBox!.x + queueBox!.width).toBeLessThanOrEqual(viewport!.width + 1);
    expect(summaryBox!.height).toBeGreaterThanOrEqual(44);
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth)).toBe(
      await testPage.evaluate(() => document.documentElement.clientWidth),
    );

    const nestedScrollOwners = await page.evaluate(
      (root) =>
        Array.from(root.querySelectorAll('[role="tabpanel"][data-state="active"] *')).filter(
          (element) => {
            const overflow = getComputedStyle(element).overflowY;
            return (
              (overflow === "auto" || overflow === "scroll") &&
              element.scrollHeight > element.clientHeight
            );
          },
        ).length,
    );
    expect(nestedScrollOwners).toBe(0);
  });

  test("Terminal and Editors fields stay inside the narrow page frame", async ({
    testPage,
    prCapture,
  }) => {
    await testPage.goto("/settings/preferences/terminal-editors");

    await expect(
      testPage.getByRole("heading", { level: 2, name: "Terminal & Editors", exact: true }),
    ).toBeVisible();
    const frameBox = await testPage.getByTestId("settings-page-frame").boundingBox();
    const viewport = testPage.viewportSize();
    const fontLabel = await testPage.locator('label[for="terminal-font"]').boundingBox();
    const fontControl = await testPage.getByTestId("terminal-font-select").boundingBox();
    expect(frameBox).not.toBeNull();
    expect(viewport).not.toBeNull();
    expect(fontLabel).not.toBeNull();
    expect(fontControl).not.toBeNull();
    expect(frameBox!.x).toBeCloseTo(16, 0);
    expect(frameBox!.x + frameBox!.width).toBeCloseTo(viewport!.width - 16, 0);
    expect(fontControl!.y).toBeGreaterThanOrEqual(fontLabel!.y + fontLabel!.height);
    await expectContained(testPage);

    await prCapture.screenshot("settings-frame-terminal-editors-phone", {
      caption: "Terminal and Editors settings fields in the phone page frame",
    });
  });

  test("switch rows activate across their full coarse-pointer target", async ({ testPage }) => {
    await testPage.goto("/settings/preferences/task-behavior");

    const row = testPage
      .getByTestId("task-behavior-group")
      .first()
      .locator('[data-settings-touch-target="true"]')
      .first();
    const settingRow = row.locator("xpath=ancestor::*[@data-settings-row='true']");
    const toggle = row.getByRole("switch");
    const rowBox = await row.boundingBox();
    const labelBox = await settingRow.locator(":scope > div").first().boundingBox();
    expect(rowBox).not.toBeNull();
    expect(labelBox).not.toBeNull();
    expect(rowBox!.height).toBeGreaterThanOrEqual(44);
    expect(rowBox!.width).toBeGreaterThanOrEqual(44);
    expect(labelBox!.width).toBeGreaterThan(rowBox!.width / 2);
    expect(
      Math.abs(rowBox!.y + rowBox!.height / 2 - (labelBox!.y + labelBox!.height / 2)),
    ).toBeLessThanOrEqual(2);

    const initial = await toggle.getAttribute("data-state");
    await row.tap({ position: { x: 4, y: rowBox!.height / 2 } });
    await expect(toggle).toHaveAttribute(
      "data-state",
      initial === "checked" ? "unchecked" : "checked",
    );
  });

  test("preferences keep notification groups contained on a phone", async ({ testPage }) => {
    await testPage.goto("/settings/preferences/notifications");

    await expect(testPage.locator('[data-settings-group="true"]').first()).toBeVisible();
    await expectContained(testPage);
  });

  test("agent executor groups remain reachable on a phone", async ({ testPage }) => {
    await testPage.goto("/settings/agents");
    await expect(testPage.getByTestId("agents-page-menu-trigger")).toBeVisible();
    await expect(testPage.locator('[data-settings-group="true"]').first()).toBeVisible();
    await expectContained(testPage);

    await testPage.goto("/settings/executors");
    await expect(testPage.locator('[data-settings-group="true"]').last()).toBeVisible();
    await expectContained(testPage);
  });

  test("workspace integration groups remain contained beside mobile tabs", async ({
    testPage,
    seedData,
  }) => {
    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
    await expect(testPage.getByTestId("workspace-settings-shell")).toBeVisible();
    const repositoriesGroup = testPage.locator('[data-settings-group="true"]').first();
    await expect(repositoriesGroup).toBeVisible();
    await expect(
      repositoriesGroup.locator(':scope > [data-settings-group-card="true"]'),
    ).toHaveCount(0);
    await expectContained(testPage);

    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/integrations/github`);
    await expect(testPage.getByTestId("workspace-settings-shell")).toBeVisible();
    await expect(testPage.locator('[data-settings-group="true"]').first()).toBeVisible();
    await expectContained(testPage);
  });

  test("system account groups remain reachable on a phone", async ({ testPage }) => {
    await testPage.goto("/settings/system/users");
    await expect(testPage.getByTestId("users-table-card")).toBeVisible();
    await expectContained(testPage);

    await testPage.goto("/settings/account/tokens");
    await expect(testPage.getByTestId("api-tokens-card")).toBeVisible();
    await expectContained(testPage);
  });
});
