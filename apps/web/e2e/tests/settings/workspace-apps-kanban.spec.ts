import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { installAndGrantTaskWrite } from "../plugins/managed-task-command-helpers";
import { capture, save, setKanban, settingsPath, SWITCH } from "./workspace-apps-kanban-helpers";
import { workspaceAppsKanbanJourneys } from "./workspace-apps-kanban-journeys";

workspaceAppsKanbanJourneys(false);

// @covers AC-UI-WORKSPACE-APPS-001.3
test("keeps a plugin draft and customized workspace actions through edits in a second tab", async ({
  testPage,
  apiClient,
}, info) => {
  test.setTimeout(90000);
  const name = "Shared plugin workspace";
  const { id } = await apiClient.createWorkspace(name);
  const other = await testPage.context().newPage();
  try {
    const workflow = await apiClient.createWorkflow(id, "Shared workflow");
    const step = await apiClient.createWorkflowStep(workflow.id, "Inbox", 0);
    await apiClient.saveUserSettings({
      sidebar_layout_state: {
        workspace_id: id,
        expected_revision: 0,
        layout: {
          version: 1,
          revision: 0,
          nodes: [
            { id: "home", kind: "builtin", destination_id: "home", visible: true },
            { id: "new-task", kind: "builtin", destination_id: "new_task", visible: true },
            { id: "inbox", kind: "builtin", destination_id: "inbox", visible: true },
          ],
        },
      },
    });
    await setKanban(testPage, id, false);
    await installAndGrantTaskWrite(testPage, apiClient, id);
    await testPage.goto(`/plugins/e2e-hello?workspaceId=${id}`);
    const draft = testPage.getByRole("textbox", { name: "Plugin draft" });
    await draft.fill("Keep these notes");
    const sidebar = testPage.getByTestId("app-sidebar");
    const chat = sidebar.getByRole("button", { name: "Quick Chat", exact: true });
    await expect(chat).toBeVisible();
    await expect(
      sidebar.getByRole("button", { name: "Quick terminal", exact: true }),
    ).toBeVisible();
    await expect(sidebar.getByTestId("e2e-sidebar-workspace-actions")).toBeVisible();
    await capture(testPage, info, "custom-expanded.png");
    await sidebar.getByRole("button", { name: "Collapse sidebar", exact: true }).click();
    await expect(
      sidebar.getByRole("button", { name: "Expand sidebar", exact: true }),
    ).toBeVisible();
    await expect(chat).toBeVisible();
    await capture(testPage, info, "custom-rail.png");
    await sidebar.getByRole("button", { name: "Expand sidebar", exact: true }).click();

    const settings = new WorkflowSettingsPage(other);
    await settings.goto(id);
    const card = await settings.findWorkflowCard(workflow.name);
    const refreshed = waitForHttp(
      testPage,
      "GET",
      new RegExp(`/api/v1/workspaces/${id}/workflow-steps$`),
    );
    await settings.renameStep(card, step.name, "Incoming");
    await settings.saveChanges();
    expect((await refreshed).status()).toBe(200);
    await expect(draft).toHaveValue("Keep these notes");

    await other.goto(settingsPath(id));
    const toggle = other.getByTestId(SWITCH);
    await expect(toggle).not.toBeChecked();
    await toggle.click();
    await save(other, id, 200);
    await expect(sidebar.getByRole("button", { name: "New Task", exact: true })).toBeVisible();
    await expect(draft).toHaveValue("Keep these notes");
  } finally {
    await other.close();
    await uninstallFixturePlugin(apiClient);
    await apiClient.deleteWorkspace(id, name);
  }
});
