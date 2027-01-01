import { useWorkbenchMode } from "../../helpers/workbench-mode";
import { test, expect } from "../../fixtures/office-fixture";
import {
  APPS_OFFICE_PATH,
  HOME,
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
test("turns Office off from workspace Overview, sends /office to Home and reads no Office data", async ({
  testPage,
  apiClient,
  officeApi,
  officeSeed,
}) => {
  test.setTimeout(120_000);
  const id = officeSeed.workspaceId;
  await setOffice(testPage, id, true);
  await officeApi.createRoutine(id, {
    name: "Office switch count routine",
    task_template: JSON.stringify({ title: "Switch count check", description: "e2e" }),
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
  await expect(section.getByText("Office", { exact: true })).toBeVisible();

  // Cancel leaves the switch on and writes nothing.
  await toggle.click();
  const dialog = testPage.getByTestId("workspace-office-turn-off-dialog");
  await expect(dialog).toBeVisible();
  await expect(dialog.getByTestId("workspace-office-turn-off-description")).toHaveText(
    officeTurnOffNotice(activeCount),
  );
  await expect(dialog.getByTestId("workspace-office-turn-off-confirm")).toBeEnabled();
  await dialog.getByTestId("workspace-office-turn-off-cancel").click();
  await expect(dialog).toBeHidden();
  await expect(toggle).toBeChecked();
  expect((await readWorkspace(testPage, id)).app_preferences?.enabled?.office).not.toBe(false);

  // Confirm only changes the draft; Save persists it.
  await toggle.click();
  await expect(dialog).toBeVisible();
  await expect(dialog.getByTestId("workspace-office-turn-off-confirm")).toBeEnabled();
  await dialog.getByTestId("workspace-office-turn-off-confirm").click();
  await expect(dialog).toBeHidden();
  await expect(toggle).not.toBeChecked();
  expect((await readWorkspace(testPage, id)).app_preferences?.enabled?.office).not.toBe(false);
  await expect(testPage.getByTestId(SAVE)).toHaveAttribute("data-status", "dirty");
  await saveWorkspace(testPage, id);
  expect((await readWorkspace(testPage, id)).app_preferences?.enabled?.office).toBe(false);

  await testPage.reload();
  await expect(testPage.getByTestId(OFFICE_SWITCH)).not.toBeChecked();
  await expect(
    testPage.getByTestId("workspace-apps-settings").getByText(OFFICE_OFF_DESCRIPTION),
  ).toBeVisible();

  const tracked = trackOfficeWorkspaceRequests(testPage, id);
  try {
    for (const target of [
      officePath(id),
      `/office/workspace/settings?workspaceId=${encodeURIComponent(id)}`,
      `/office/tasks?workspaceId=${encodeURIComponent(id)}`,
    ]) {
      await testPage.goto(target);
      await expect(testPage).toHaveURL(
        (url) => url.pathname === "/" && url.searchParams.get("workspaceId") === id,
      );
      await expect(testPage.getByTestId(HOME)).toBeVisible();
    }
    const sidebar = testPage.getByTestId("app-sidebar");
    await expect(sidebar.getByRole("link", { name: "Routines", exact: true })).toHaveCount(0);
    await expect(sidebar.getByRole("link", { name: "Routing", exact: true })).toHaveCount(0);

    const other = await apiClient.createWorkspace("Office switch other");
    try {
      await testPage.goto(homePath(other.id));
      await expect(testPage.getByTestId("sidebar-workspace-trigger")).toBeVisible();
      await testPage.getByTestId("sidebar-workspace-trigger").click();
      await testPage.getByTestId(`sidebar-workspace-item-${id}`).click();
      await expect(testPage).toHaveURL(
        (url) => url.pathname === "/" && url.searchParams.get("workspaceId") === id,
      );
      await expect(testPage.getByTestId(HOME)).toBeVisible();
    } finally {
      await apiClient.deleteWorkspace(other.id, other.name);
    }

    const project = (await officeApi.createProject(id, "Office switch project")) as {
      id: string;
    };
    const taskResponse = await apiClient.rawRequest("POST", "/api/v1/tasks", {
      workspace_id: id,
      title: "Office off task redirect",
      description: "",
      workflow_id: officeSeed.workflowId,
      project_id: project.id,
    });
    expect(taskResponse.ok).toBe(true);
    const task = (await taskResponse.json()) as { id: string; identifier?: string };
    await testPage.goto(`/office/tasks/${task.id}?sessionId=session-off`);
    await expect(testPage).toHaveURL(
      (url) =>
        url.pathname === `/t/${task.id}` && url.searchParams.get("sessionId") === "session-off",
    );

    const list = (await officeApi.listTasks(id)) as {
      tasks?: Array<{ id?: string; identifier?: string }>;
    };
    const listed = list.tasks?.find((item) => item.id === task.id);
    const identifier = task.identifier || listed?.identifier;
    expect(identifier).toBeTruthy();
    expect(tracked.requests).toEqual([]);
    tracked.stop();
    await testPage.goto(
      `/office/tasks/${encodeURIComponent(identifier!)}?workspaceId=${encodeURIComponent(id)}`,
    );
    await expect(testPage).toHaveURL((url) => url.pathname === `/t/${task.id}`);
  } finally {
    tracked.stop();
  }

  // Settings > Apps > Office links to existing workspace pages and Manage apps.
  await setOffice(testPage, id, true);
  const browse = await apiClient.createWorkspace("Office apps browse");
  try {
    await testPage.goto(homePath(browse.id));
    await expect(testPage.getByTestId("sidebar-workspace-trigger")).toBeVisible();
    await testPage.goto(APPS_OFFICE_PATH);
    await expect(testPage.getByRole("heading", { name: "Office", exact: true })).toBeVisible();
    await expect(testPage.getByRole("heading", { name: "Preferences", exact: true })).toHaveCount(
      0,
    );
    const row = testPage
      .getByTestId("app-settings-workspace-row")
      .filter({ hasText: "E2E Workspace" });
    await expect(
      row.getByRole("link", { name: "Office settings in E2E Workspace" }),
    ).toHaveAttribute("href", `/office/workspace/settings?workspaceId=${id}`);
    await expect(
      row.getByRole("link", { name: "Office routing in E2E Workspace" }),
    ).toHaveAttribute("href", `/office/workspace/routing?workspaceId=${id}`);
    await expect(row.getByRole("link", { name: "Manage apps in E2E Workspace" })).toHaveAttribute(
      "href",
      `/settings/workspaces/${id}#workspace-apps`,
    );
    await row.getByRole("link", { name: "Office settings in E2E Workspace" }).click();
    await expect(testPage).toHaveURL(new RegExp(`/office/workspace/settings\\?workspaceId=${id}$`));
    await expect(testPage.getByTestId("sidebar-workspace-trigger")).toContainText("E2E Workspace");
  } finally {
    await apiClient.deleteWorkspace(browse.id, browse.name);
  }

  // All Office off shows the existing recovery link.
  await setOffice(testPage, id, false);
  await testPage.goto(APPS_OFFICE_PATH);
  await expect(testPage.getByText(OFFICE_OFF_EVERYWHERE, { exact: true })).toBeVisible();
  await expect(testPage.getByRole("link", { name: "Manage apps", exact: true })).toHaveAttribute(
    "href",
    /#workspace-apps$/,
  );
});

test("captures the Office switch states in both themes", async ({ testPage, officeSeed }) => {
  test.skip(!SCREENSHOT_ENABLED, "Set OFFICE_SCREENSHOT_DIR to capture Office screenshots");
  test.setTimeout(240_000);
  const id = officeSeed.workspaceId;
  const size = { width: 1440, height: 900 };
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
    await testPage.getByTestId(OFFICE_SWITCH).click();
    const dialog = testPage.getByTestId("workspace-office-turn-off-dialog");
    await expect(dialog).toBeVisible();
    await expect(dialog.getByTestId("workspace-office-turn-off-confirm")).toBeEnabled();
    await captureScreen(testPage, "notice", size.width, theme);
    await dialog.getByTestId("workspace-office-turn-off-confirm").click();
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

    await testPage.goto(APPS_OFFICE_PATH);
    await expect(testPage.getByText(OFFICE_OFF_EVERYWHERE, { exact: true })).toBeVisible();
    await captureScreen(testPage, "apps-office-off-everywhere", size.width, theme);
  }
});
