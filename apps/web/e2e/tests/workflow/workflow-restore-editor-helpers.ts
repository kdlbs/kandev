import type { Locator, Page } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";

type RestoreEditorInput = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  touch: boolean;
  prefix: string;
  prCapture?: PrAssetCapture;
};

/** Saves both restore operations, round-trips export/import, and blocks a conflicting target. */
export async function exerciseRestoreEditorRoundTrip({
  page,
  apiClient,
  seedData,
  touch,
  prefix,
  prCapture,
}: RestoreEditorInput) {
  const { agents } = await apiClient.listAvailableAgents();
  const agent = agents.find((candidate) => candidate.name === "mock-agent");
  if (!agent) throw new Error("mock-agent is unavailable for the restore editor journey");
  const suffix = Date.now().toString(36);
  const workflowName = `Restore Editor ${suffix}`;
  const workflow = await apiClient.createWorkflow(seedData.workspaceId, workflowName);
  const userStep = await apiClient.createWorkflowStep(workflow.id, "Apply User", 0, {
    is_start_step: true,
  });
  const originalStep = await apiClient.createWorkflowStep(workflow.id, "Apply Original", 1);
  const targetedStep = await apiClient.createWorkflowStep(workflow.id, "Targeted", 2, {
    session_target: { kind: "initial" },
  });
  let importedWorkflowId: string | undefined;
  const activate = async (target: Locator) => {
    if (touch) await target.tap();
    else await target.click();
  };
  const selectOperation = async (editor: Locator, operation: string, label: string) => {
    const trigger = editor.getByTestId("session-config-operation-0");
    await expect(editor.getByRole("combobox", { name: "Agent family" })).toBeVisible();
    await expect(editor.getByRole("combobox", { name: "Operation" })).toBeVisible();
    await expect(trigger).toHaveAccessibleName("Operation");
    await activate(trigger);
    const option = page.getByRole("option", { name: operation, exact: true });
    await expect(option).toBeVisible();
    await activate(option);
    await expect(trigger).toContainText(operation);
    await expect(editor.getByTestId("session-config-restore-help-0")).toContainText(label);
  };

  try {
    const settings = new WorkflowSettingsPage(page);
    await settings.goto(seedData.workspaceId);
    let card = await settings.findWorkflowCard(workflowName);
    await expect(card).toBeVisible();

    await settings.openStepSettingsGroup(card, "Apply User", "Agent & conversation", touch);
    await activate(card.getByLabel("Override session options"));
    const userEditor = card.getByTestId(`${userStep.id}-session-config-editor`);
    await expect(userEditor).toBeVisible();
    await selectOperation(
      userEditor,
      "Restore user settings",
      "Use your latest chat choices. Other settings return to their starting values.",
    );
    await settings.saveChanges(touch);

    let saved = await apiClient.listWorkflowSteps(workflow.id);
    expect(saved.steps.find((step) => step.id === userStep.id)?.events?.on_enter).toEqual([
      {
        type: "configure_session",
        config: {
          rules: [{ agent_name: agent.name, operation: "restore_user_settings" }],
        },
      },
    ]);

    await settings.openStepSettingsGroup(card, "Apply Original", "Agent & conversation", touch);
    await activate(card.getByLabel("Override session options"));
    const originalEditor = card.getByTestId(`${originalStep.id}-session-config-editor`);
    await expect(originalEditor).toBeVisible();
    await selectOperation(
      originalEditor,
      "Restore original",
      "Reapply the active conversation's starting model and selectable options.",
    );
    await settings.saveChanges(touch);

    saved = await apiClient.listWorkflowSteps(workflow.id);
    expect(saved.steps.find((step) => step.id === originalStep.id)?.events?.on_enter).toEqual([
      {
        type: "configure_session",
        config: {
          rules: [{ agent_name: agent.name, operation: "restore_original" }],
        },
      },
    ]);

    const exported = await apiClient.exportWorkflow(workflow.id);
    expect(exported).toContain("restore_user_settings");
    expect(exported).toContain("restore_original");
    const importedName = `${workflowName} Imported`;
    const imported = await apiClient.importWorkflows(
      seedData.workspaceId,
      exported.replace(`name: ${workflowName}`, `name: ${importedName}`),
    );
    expect(imported.created).toContain(importedName);
    const { workflows } = await apiClient.listWorkflows(seedData.workspaceId);
    importedWorkflowId = workflows.find((candidate) => candidate.name === importedName)?.id;
    expect(importedWorkflowId).toBeDefined();
    const importedSteps = await apiClient.listWorkflowSteps(importedWorkflowId!);
    expect(
      importedSteps.steps.find((step) => step.name === "Apply User")?.events?.on_enter,
    ).toEqual([
      {
        type: "configure_session",
        config: {
          rules: [{ agent_name: agent.name, operation: "restore_user_settings" }],
        },
      },
    ]);
    expect(
      importedSteps.steps.find((step) => step.name === "Apply Original")?.events?.on_enter,
    ).toEqual([
      {
        type: "configure_session",
        config: {
          rules: [{ agent_name: agent.name, operation: "restore_original" }],
        },
      },
    ]);

    await settings.goto(seedData.workspaceId);
    card = await settings.findWorkflowCard(workflowName);
    await expect(card).toBeVisible();
    await settings.openStepSettingsGroup(card, "Apply User", "Agent & conversation", touch);
    await expect(card.getByTestId("session-config-operation-0")).toContainText(
      "Restore user settings",
    );
    await expect(card.getByTestId("session-config-restore-help-0")).toContainText(
      "Use your latest chat choices.",
    );
    await settings.openStepSettingsGroup(card, "Apply Original", "Agent & conversation", touch);
    await expect(card.getByTestId("session-config-operation-0")).toContainText("Restore original");
    await expect(card.getByTestId("session-config-restore-help-0")).toContainText(
      "Reapply the active conversation's starting model and selectable options.",
    );

    await settings.openStepSettingsGroup(card, "Targeted", "Agent & conversation", touch);
    const targetToggle = card.getByLabel("Override session options");
    await expect(targetToggle).toBeDisabled();
    await expect(card.getByTestId(`${targetedStep.id}-session-config-editor`)).toHaveCount(0);
    await prCapture?.screenshot(`${prefix}-disabled-target`, {
      caption:
        "Workflow editor blocking conditional session settings on an explicit session target.",
    });
  } finally {
    await apiClient.deleteWorkflow(workflow.id).catch(() => undefined);
    if (importedWorkflowId) {
      await apiClient.deleteWorkflow(importedWorkflowId).catch(() => undefined);
    }
  }
}
