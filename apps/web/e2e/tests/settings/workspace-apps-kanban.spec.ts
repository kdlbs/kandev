import { sendQuickChatMessage } from "../chat/quick-chat-helpers";
import { waitForAgentSessionInput } from "../chat/agent-message-comments-helpers";
import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { uninstallFixturePlugin } from "../../helpers/plugin-fixture";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { installAndGrantTaskWrite } from "../plugins/managed-task-command-helpers";
import {
  homePath,
  capture,
  save,
  setKanban,
  settingsPath,
  SWITCH,
} from "./workspace-apps-kanban-helpers";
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

for (const theme of ["light", "dark"]) {
  test(`pinned Quick Chat shows activity without Kanban in ${theme}`, async ({
    testPage,
    apiClient,
    seedData,
  }, info) => {
    const id = seedData.workspaceId;
    const { settings } = await apiClient.getUserSettings();
    await apiClient.saveUserSettings({
      sidebar_layout_state: {
        workspace_id: id,
        expected_revision: settings.sidebar_layouts_by_workspace?.[id]?.revision ?? 0,
        layout: {
          version: 1,
          revision: 0,
          nodes: [
            { id: "new-task", kind: "builtin", visible: true, destination_id: "new_task" },
            { id: "home", kind: "builtin", visible: true, destination_id: "home" },
            {
              id: "pinned",
              kind: "shortcuts",
              visible: true,
              name: "Pinned",
              shortcuts: [{ id: "chat", target: { kind: "host_action", id: "quick_chat" } }],
            },
          ],
        },
      },
    });
    const chat = await apiClient.startQuickChat(id, seedData.agentProfileId, "Pinned chat");
    await waitForAgentSessionInput(apiClient, chat.task_id, chat.session_id);
    await setKanban(testPage, id, false);
    await testPage.addInitScript((value) => localStorage.setItem("theme", value), theme);
    await testPage.goto(homePath(id));
    await expect(testPage.locator("html")).toHaveClass(new RegExp(`\\b${theme}\\b`));
    const sidebar = testPage.getByTestId("app-sidebar");
    const pin = sidebar.getByTestId("sidebar-shortcut-chat");
    await pin.click();
    const dialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    await sendQuickChatMessage(dialog, testPage, "/slow 8s");
    await expect(dialog.getByTestId("quick-chat-tab").getByRole("status")).toBeVisible();
    await testPage.keyboard.press("Escape");
    const dot = sidebar.getByTestId("quick-chat-activity-indicator");
    await expect(dot).toHaveAttribute("data-state", "running");
    await capture(testPage, info, `pinned-${theme}.png`);
    await sidebar.getByRole("button", { name: "Collapse sidebar", exact: true }).click();
    await expect(sidebar.getByTestId("sidebar-shortcut-rail-pinned")).toBeVisible();
    await expect(dot).toHaveAttribute("data-state", "finished", { timeout: 20000 });
    await capture(testPage, info, `rail-${theme}.png`);
  });
}
