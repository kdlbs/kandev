import { useWorkbenchMode } from "../../helpers/workbench-mode";
import { test, expect } from "../../fixtures/office-fixture";
import {
  APPS_OFFICE_PATH,
  HOME,
  MENU,
  OFFICE_ICON,
  OFFICE_OFF_DESCRIPTION,
  OFFICE_OFF_EVERYWHERE,
  OFFICE_SWITCH,
  SAVE,
  captureScreen,
  homePath,
  officePath,
  officeTurnOffNotice,
  readWorkspace,
  saveWorkspace,
  setOffice,
  settingsPath,
  trackOfficeWorkspaceRequests,
} from "./workspace-apps-office-helpers";

const SCREENSHOT_ENABLED = Boolean(process.env.OFFICE_SCREENSHOT_DIR);

useWorkbenchMode(test);

test.afterEach(async ({ testPage, officeSeed }) => {
  await setOffice(testPage, officeSeed.workspaceId, true);
});

// @covers AC-UI-WORKSPACE-APPS-003.1
test("turns Office off on a phone, sends /office to Home and reads no Office data", async ({
  testPage,
  officeApi,
  officeSeed,
}) => {
  test.setTimeout(120_000);
  const id = officeSeed.workspaceId;
  await setOffice(testPage, id, true);
  await officeApi.createRoutine(id, {
    name: "Mobile Office switch routine",
    task_template: JSON.stringify({ title: "Mobile switch check", description: "e2e" }),
  });
  const routines = (await officeApi.listRoutines(id)) as {
    routines?: Array<{ status?: string }>;
  };
  const activeCount = (routines.routines ?? []).filter(
    (routine) => routine.status === "active",
  ).length;
  expect(activeCount).toBeGreaterThan(0);

  await testPage.goto(settingsPath(id));
  const section = testPage.getByTestId("workspace-apps-settings");
  const toggle = section.getByTestId(OFFICE_SWITCH);
  await expect(toggle).toBeChecked();
  await expect(section.getByTestId(OFFICE_ICON)).toBeVisible();
  const touchTarget = section.locator('[data-settings-touch-target="true"]');
  const touchBox = await touchTarget.boundingBox();
  expect(touchBox?.height ?? 0).toBeGreaterThanOrEqual(44);

  await toggle.tap();
  const dialog = testPage.getByTestId("workspace-office-turn-off-dialog");
  await expect(dialog).toBeVisible();
  await expect(dialog.getByTestId("workspace-office-turn-off-description")).toHaveText(
    officeTurnOffNotice(activeCount),
  );
  const cancel = dialog.getByTestId("workspace-office-turn-off-cancel");
  const confirm = dialog.getByTestId("workspace-office-turn-off-confirm");
  await expect(confirm).toBeEnabled();
  for (const button of [cancel, confirm]) {
    await expect
      .poll(async () => (await button.boundingBox())?.height ?? 0)
      .toBeGreaterThanOrEqual(44);
  }
  await cancel.tap();
  await expect(dialog).toBeHidden();
  await expect(toggle).toBeChecked();

  await toggle.tap();
  await expect(confirm).toBeEnabled();
  await confirm.tap();
  await expect(dialog).toBeHidden();
  await expect(toggle).not.toBeChecked();
  expect((await readWorkspace(testPage, id)).app_preferences?.enabled?.office).not.toBe(false);
  await expect(testPage.getByTestId(SAVE)).toHaveAttribute("data-status", "dirty");
  await saveWorkspace(testPage, id);
  expect((await readWorkspace(testPage, id)).app_preferences?.enabled?.office).toBe(false);

  const tracked = trackOfficeWorkspaceRequests(testPage, id);
  try {
    await testPage.goto(officePath(id));
    await expect(testPage).toHaveURL(
      (url) => url.pathname === "/" && url.searchParams.get("workspaceId") === id,
    );
    await expect(testPage.getByTestId(HOME)).toBeVisible();
    await expect(testPage.getByTestId(MENU)).toBeVisible();
    await testPage.getByTestId(MENU).tap();
    const sheet = testPage.getByRole("dialog", { name: "Menu" });
    await expect(sheet.getByRole("link", { name: "Home", exact: true })).toBeVisible();
    await expect(sheet.getByRole("link", { name: /^(Tasks|Threads)$/ })).toHaveCount(0);
    await expect(sheet.getByRole("link", { name: "Routines", exact: true })).toHaveCount(0);
    await expect(sheet.getByRole("link", { name: "Routing", exact: true })).toHaveCount(0);
    await testPage.keyboard.press("Escape");
    expect(tracked.requests).toEqual([]);
  } finally {
    tracked.stop();
  }

  await testPage.reload();
  await testPage.goto(settingsPath(id));
  await expect(
    testPage.getByTestId("workspace-apps-settings").getByText(OFFICE_OFF_DESCRIPTION),
  ).toBeVisible();

  await setOffice(testPage, id, false);
  await testPage.goto(APPS_OFFICE_PATH);
  await expect(testPage.getByText(OFFICE_OFF_EVERYWHERE, { exact: true })).toBeVisible();
});

test("captures the mobile Office switch states in both themes", async ({
  testPage,
  officeSeed,
}) => {
  test.skip(!SCREENSHOT_ENABLED, "Set OFFICE_SCREENSHOT_DIR to capture Office screenshots");
  test.setTimeout(240_000);
  const id = officeSeed.workspaceId;
  const size = { width: 390, height: 844 };
  await testPage.setViewportSize(size);
  await testPage.goto(homePath(id));
  for (const theme of ["light", "dark"] as const) {
    await testPage.evaluate((value) => localStorage.setItem("theme", value), theme);
    await setOffice(testPage, id, true);
    await testPage.goto(settingsPath(id));
    await expect(testPage.locator("html")).toHaveClass(new RegExp(`\\b${theme}\\b`));
    const section = testPage.getByTestId("workspace-apps-settings");
    await expect(section.getByTestId(OFFICE_SWITCH)).toBeChecked();
    await section.evaluate((element) => element.scrollIntoView({ block: "center" }));
    await captureScreen(testPage, "overview-on", size.width, theme);

    await testPage.goto(APPS_OFFICE_PATH);
    await expect(testPage.getByRole("heading", { name: "Office", exact: true })).toBeVisible();
    await captureScreen(testPage, "apps-office", size.width, theme);

    await testPage.goto(settingsPath(id));
    await testPage.getByTestId(OFFICE_SWITCH).tap();
    const dialog = testPage.getByTestId("workspace-office-turn-off-dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("workspace-office-turn-off-confirm")).toBeEnabled();
    await captureScreen(testPage, "notice", size.width, theme);
    await dialog.getByTestId("workspace-office-turn-off-confirm").tap();
    await saveWorkspace(testPage, id);
    await testPage.reload();
    const offSection = testPage.getByTestId("workspace-apps-settings");
    await expect(offSection.getByTestId(OFFICE_SWITCH)).not.toBeChecked();
    await offSection.evaluate((element) => element.scrollIntoView({ block: "center" }));
    await captureScreen(testPage, "off", size.width, theme);

    await testPage.goto(officePath(id));
    await expect(testPage).toHaveURL(
      (url) => url.pathname === "/" && url.searchParams.get("workspaceId") === id,
    );
    await expect(testPage.getByTestId(HOME)).toBeVisible();
    await captureScreen(testPage, "home-off", size.width, theme);

    await testPage.getByTestId(MENU).tap();
    const sheet = testPage.getByRole("dialog", { name: "Menu" });
    await expect(sheet.getByRole("link", { name: "Home", exact: true })).toBeVisible();
    await expect(sheet.getByRole("link", { name: "Routines", exact: true })).toHaveCount(0);
    await captureScreen(testPage, "phone-menu-off", size.width, theme);
    await testPage.keyboard.press("Escape");

    await testPage.goto(APPS_OFFICE_PATH);
    await expect(testPage.getByText(OFFICE_OFF_EVERYWHERE, { exact: true })).toBeVisible();
    await captureScreen(testPage, "apps-office-off-everywhere", size.width, theme);
  }
});
