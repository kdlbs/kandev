import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { expectControlHeight } from "../../helpers/control-sizing";
import {
  SETTINGS_STATIC_ROUTES,
  expectMobileControlsTouchSized,
  expectMobileRouteGeometry,
  expectScopedFieldControlHeights,
  gotoStaticSettingsRoute,
  isExpectedDisabledFeatureError,
  sourceStaticSettingsRoutes,
} from "../../helpers/settings-consistency";

async function expectPhoneSheet(dialog: import("@playwright/test").Locator) {
  await waitForFiniteAnimations(dialog);
  const [bounds, viewport] = await Promise.all([
    dialog.boundingBox(),
    dialog.page().evaluate(() => ({ width: window.innerWidth, height: window.innerHeight })),
  ]);
  expect(bounds).not.toBeNull();
  expect(bounds!.width).toBeCloseTo(viewport.width, 0);
  expect(bounds!.y + bounds!.height).toBeLessThanOrEqual(viewport.height + 1);
  expect(bounds!.y + bounds!.height).toBeGreaterThanOrEqual(viewport.height - 1);
}

test.describe("Mobile settings consistency matrix", () => {
  test("every static settings route keeps the phone frame, touch targets, and containment", async ({
    testPage,
  }) => {
    test.setTimeout(300_000);
    expect(
      [...SETTINGS_STATIC_ROUTES].sort(),
      "the table covers every static path in settings-routes.tsx",
    ).toEqual(sourceStaticSettingsRoutes().sort());
    await testPage.setViewportSize({ width: 390, height: 844 });
    const errors: string[] = [];
    let currentRoute = "";
    testPage.on("pageerror", (error) =>
      errors.push(`${currentRoute}: pageerror: ${error.message}`),
    );
    testPage.on("console", (message) => {
      if (message.type() !== "error") return;
      const location = message.location();
      if (isExpectedDisabledFeatureError(message.text(), location.url)) return;
      errors.push(`${currentRoute}: console: ${message.text()} (${location.url})`);
    });

    const failures: string[] = [];
    for (const route of SETTINGS_STATIC_ROUTES) {
      currentRoute = route;
      try {
        await gotoStaticSettingsRoute(testPage, route);
        await expectMobileRouteGeometry(testPage, route);
        await expectMobileControlsTouchSized(testPage, route);
      } catch (error) {
        failures.push(`${route}: ${error instanceof Error ? error.message.split("\n")[0] : error}`);
      }
    }
    expect(failures, failures.join("\n")).toEqual([]);
    expect(errors).toEqual([]);
  });

  test("opens one dialog of each size as a contained phone sheet with touch actions", async ({
    testPage,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 390, height: 844 });

    await testPage.goto("/settings/utility-agents");
    await testPage.getByRole("button", { name: "Add", exact: true }).tap();
    const formSheet = testPage.getByTestId("settings-dialog-content");
    await expect(formSheet).toBeVisible();
    await expectPhoneSheet(formSheet);
    await expectScopedFieldControlHeights(formSheet, "mobile", "form sheet");
    await expectControlHeight(formSheet.getByRole("button", { name: "Cancel" }).last(), 44, 1);
    await testPage.keyboard.press("Escape");
    await expect(formSheet).toBeHidden();

    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
    const repositoryCard = testPage.locator('[data-slot="card"]', { hasText: "E2E Repo" }).first();
    await expect(repositoryCard).toBeVisible({ timeout: 15_000 });
    await repositoryCard.getByRole("button", { name: "Delete", exact: true }).tap();
    const confirmSheet = testPage.getByTestId("delete-repository-dialog");
    await expect(confirmSheet).toBeVisible();
    await expectPhoneSheet(confirmSheet);
    await expectControlHeight(confirmSheet.getByRole("button", { name: "Cancel" }).last(), 44, 1);
    await confirmSheet.getByRole("button", { name: "Cancel" }).last().tap();
    await expect(confirmSheet).toBeHidden();

    await testPage.goto("/settings/prompts");
    await testPage.getByTestId("prompt-import-button").tap();
    const wideSheet = testPage.getByTestId("settings-dialog-content");
    await expect(wideSheet).toBeVisible();
    await expectPhoneSheet(wideSheet);
    await expectScopedFieldControlHeights(wideSheet, "mobile", "wide sheet");
    await expectControlHeight(wideSheet.getByRole("button", { name: "Cancel" }), 44, 1);
    await expectControlHeight(wideSheet.getByRole("button", { name: "Import" }), 44, 1);
    await testPage.keyboard.press("Escape");
    await expect(wideSheet).toBeHidden();
  });
});
