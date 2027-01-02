import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { expectControlHeight } from "../../helpers/control-sizing";
import {
  SETTINGS_STATIC_ROUTES,
  expectDesktopControlHeights,
  expectDesktopRouteGeometry,
  expectScopedFieldControlHeights,
  gotoStaticSettingsRoute,
  isExpectedDisabledFeatureError,
  sourceStaticSettingsRoutes,
} from "../../helpers/settings-consistency";

test.describe("Settings consistency matrix", () => {
  test("every static settings route keeps the desktop frame, control height, and containment", async ({
    testPage,
  }) => {
    test.setTimeout(300_000);
    expect(
      [...SETTINGS_STATIC_ROUTES].sort(),
      "the table covers every static path in settings-routes.tsx",
    ).toEqual(sourceStaticSettingsRoutes().sort());
    await testPage.setViewportSize({ width: 1680, height: 1000 });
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
        await expectDesktopRouteGeometry(testPage, route);
        await expectDesktopControlHeights(testPage, route);
      } catch (error) {
        failures.push(`${route}: ${error instanceof Error ? error.message.split("\n")[0] : error}`);
      }
    }
    expect(failures, failures.join("\n")).toEqual([]);
    expect(errors).toEqual([]);
  });

  test("opens one dialog of each size with shared desktop widths and control heights", async ({
    testPage,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });

    await testPage.goto("/settings/utility-agents");
    await testPage.getByRole("button", { name: "Add", exact: true }).click();
    const formDialog = testPage.getByTestId("settings-dialog-content");
    await expect(formDialog).toBeVisible();
    await waitForFiniteAnimations(formDialog);
    const formBounds = await formDialog.boundingBox();
    expect(formBounds).not.toBeNull();
    expect(formBounds!.width).toBeCloseTo(512, 0);
    await expectScopedFieldControlHeights(formDialog, "desktop", "form dialog");
    await expectControlHeight(formDialog.getByRole("button", { name: "Cancel" }), 28);
    await expectControlHeight(formDialog.getByRole("button", { name: "Create Agent" }), 28);
    await testPage.keyboard.press("Escape");
    await expect(formDialog).toBeHidden();

    await testPage.goto(`/settings/workspaces/${seedData.workspaceId}/repositories`);
    const repositoryCard = testPage.locator('[data-slot="card"]', { hasText: "E2E Repo" }).first();
    await expect(repositoryCard).toBeVisible({ timeout: 15_000 });
    await repositoryCard.getByRole("button", { name: "Delete", exact: true }).click();
    const confirmDialog = testPage.getByTestId("delete-repository-dialog");
    await expect(confirmDialog).toBeVisible();
    await waitForFiniteAnimations(confirmDialog);
    const confirmBounds = await confirmDialog.boundingBox();
    expect(confirmBounds).not.toBeNull();
    expect(confirmBounds!.width).toBeCloseTo(448, 0);
    await expectControlHeight(confirmDialog.getByRole("button", { name: "Cancel" }), 28);
    await confirmDialog.getByRole("button", { name: "Cancel" }).click();
    await expect(confirmDialog).toBeHidden();

    await testPage.goto("/settings/prompts");
    await testPage.getByTestId("prompt-import-button").click();
    const wideDialog = testPage.getByTestId("settings-dialog-content");
    await expect(wideDialog).toBeVisible();
    await waitForFiniteAnimations(wideDialog);
    const wideBounds = await wideDialog.boundingBox();
    expect(wideBounds).not.toBeNull();
    expect(wideBounds!.width).toBeCloseTo(896, 0);
    await expectScopedFieldControlHeights(wideDialog, "desktop", "wide dialog");
    await expectControlHeight(wideDialog.getByRole("button", { name: "Cancel" }), 28);
    await expectControlHeight(wideDialog.getByRole("button", { name: "Import" }), 28);
    await testPage.keyboard.press("Escape");
    await expect(wideDialog).toBeHidden();
  });
});
