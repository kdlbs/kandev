import { expect, type Page, type TestInfo } from "@playwright/test";
import { SessionPage } from "../../pages/session-page";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";

type CompletionGuidanceOptions = {
  page: Page;
  api: ApiClient;
  workspace: string;
  testInfo: TestInfo;
  touch: boolean;
  capture: PrAssetCapture;
};

export async function checkCompletionGuidance({
  page,
  api,
  workspace,
  testInfo,
  touch,
  capture,
}: CompletionGuidanceOptions) {
  const workflow = await api.createWorkflow(workspace, `Guidance ${Date.now()}`);
  const analysis = await api.createWorkflowStep(workflow.id, "Analysis", 0, {
    is_start_step: true,
    auto_advance_requires_signal: true,
    events: { on_turn_complete: [] },
  });
  await api.createWorkflowStep(workflow.id, "Implement", 1);
  const task = await api.createTask(workspace, "Manual Analysis", {
    workflow_id: workflow.id,
    workflow_step_id: analysis.id,
  });
  await api.seedTaskSession(task.id, { state: "WAITING_FOR_INPUT" });
  await page.goto("/t/" + task.id);
  await new SessionPage(page).waitForLoad();
  await expect(page.getByTestId("proceed-next-step")).toBeVisible();
  await page.screenshot({ path: testInfo.outputPath("manual-chat.png") });
  const settings = new WorkflowSettingsPage(page);
  await settings.goto(workspace);
  const card = await settings.findWorkflowCard(workflow.name, { waitForName: true });
  const panel = await settings.selectStep(card, "Analysis", touch);
  const trigger = panel.getByTestId("workflow-step-completion-condition");
  await expect(trigger).toContainText("Agent signal (inactive)");
  await expect(trigger).toBeDisabled();
  await trigger.scrollIntoViewIfNeeded();
  await page.screenshot({ path: testInfo.outputPath("inactive.png") });
  await capture.screenshot("workflow-signal-inactive", {
    caption:
      "Manual Analysis keeps its next-step action available while the signal condition stays inactive.",
  });
  const destination = panel.getByRole("combobox", { name: "Turn-complete destination" });
  await destination.click();
  await page.getByRole("option", { name: "next step", exact: true }).click();
  await expect
    .poll(
      async () =>
        (await api.listWorkflowSteps(workflow.id)).steps.find((step) => step.name === "Analysis")
          ?.events?.on_turn_complete?.[0]?.type,
    )
    .toBe("move_to_next");
  await expect(trigger).toBeEnabled();
  await expect(trigger).toContainText("the agent signals completion");
  await page.screenshot({ path: testInfo.outputPath("restored.png") });
  await capture.screenshot("workflow-signal-restored", {
    caption: "Choosing the next step restores the signal condition.",
  });
}
