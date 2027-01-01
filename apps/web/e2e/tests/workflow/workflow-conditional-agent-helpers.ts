import type { Locator, Page } from "@playwright/test";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { WorkflowSettingsPage } from "../../pages/workflow-settings-page";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { previewWorkflowMove } from "../task/task-workflow-agent-overrides-helpers";
import {
  createWorkflowAgentProfiles,
  waitForWorkflowProfileSession,
} from "./workflow-agent-switch-helpers";

/** Waits for an idle session and for the task state that settles just after it. */
export async function waitForIdleTask(api: ApiClient, taskId: string, profileId: string) {
  const sessionId = await waitForWorkflowProfileSession(api, taskId, profileId);
  await expect.poll(async () => (await api.getTask(taskId)).state).toBe("REVIEW");
  return sessionId;
}

async function capture(locator: Locator, phone: boolean, name: string) {
  const directory = process.env.KANDEV_RULE_CAPTURE_DIR;
  if (directory)
    await locator.screenshot({ path: `${directory}/${phone ? "phone" : "desktop"}-${name}.png` });
}
async function activate(item: Locator, touch: boolean) {
  if (touch) await item.tap();
  else await item.press("Enter");
}
export async function conditionalAgentJourney(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  touch: boolean,
) {
  const { profileA, profileB } = await createWorkflowAgentProfiles(api, seed.agentProfileId);
  const name = "Conditional review";
  const workflow = await api.createWorkflow(seed.workspaceId, name);
  const start = await api.createWorkflowStep(workflow.id, "Write", 0, { is_start_step: true });
  const review = await api.createWorkflowStep(workflow.id, "Review", 1);
  const auto = { type: "auto_start_agent" };
  const rule = {
    type: "select_agent_profile",
    config: { rules: [{ initial_agent_name: "mock-agent", agent_profile_id: profileB.id }] },
  };
  await api.updateWorkflowStep(start.id, {
    agent_profile_id: profileA.id,
    profile_session_end_policy: "park",
    events: { on_enter: [auto, rule] },
  });
  await api.updateWorkflowStep(review.id, {
    agent_profile_id: profileA.id,
    profile_session_end_policy: "park",
    complete_task_on_enter: false,
    events: { on_enter: [auto] },
  });
  const settings = new WorkflowSettingsPage(page);
  await settings.goto(seed.workspaceId);
  const openReview = async () =>
    settings.selectStep(await settings.findWorkflowCard(name), "Review", touch);
  const panel = await openReview();
  const add = panel.getByTestId("add-agent-rule");
  await activate(add, touch);
  const picker = panel.getByTestId("agent-rule-profile-0");
  const family = panel.getByTestId("agent-rule-family-0");
  if (!/mock/i.test(await family.innerText())) {
    await activate(family, touch);
    await activate(page.getByRole("option", { name: /mock/i }).first(), touch);
  }
  await activate(picker, touch);
  const option = page.getByRole("option", { name: /Profile B \(slow\)/ });
  if (touch) await option.tap();
  else await option.click();
  await expect(picker).toContainText("Profile B");
  await assertNoDocumentHorizontalOverflow(page);
  if (touch)
    for (const control of [
      add,
      picker,
      family,
      panel.getByRole("button", { name: "Remove agent rule" }),
    ]) {
      expect((await control.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    }
  await settings.saveChanges(touch);
  await page.reload();
  const saved = await openReview();
  await expect(saved.getByTestId("agent-rule-profile-0")).toContainText("Profile B");
  await capture(saved, touch, "rules");
  await activate(saved.getByTestId("step-agent-profile-select"), touch);
  await expect(page.getByTestId(review.id + "-session-targets-off")).toBeVisible();
  await expect(page.getByTestId(review.id + "-session-target-initial")).toHaveCount(0);
  await capture(page.getByRole("listbox").last(), touch, "conflict");
  await page.keyboard.press("Escape");
  const create = async () =>
    api.createTaskWithAgent(seed.workspaceId, "Rule journey", profileA.id, {
      workflow_id: workflow.id,
      workflow_step_id: start.id,
      repository_ids: [seed.repositoryId],
      description: "/e2e:simple-message",
    });
  const task = await create();
  const original = await waitForIdleTask(api, task.id, profileA.id);
  const preview = await previewWorkflowMove(api, task.id, workflow.id, review.id);
  expect(preview.recipient?.profile_id).toBe(profileB.id);
  await api.moveTask(task.id, workflow.id, review.id);
  const selected = await waitForIdleTask(api, task.id, profileB.id);
  expect(selected).not.toBe(original);
  await api.moveTask(task.id, workflow.id, start.id);
  await expect
    .poll(
      async () =>
        (await api.listTaskSessions(task.id)).sessions.find((s) => s.is_primary)?.agent_profile_id,
    )
    .toBe(profileA.id);
  await capture(saved, touch, "journey");
  await activate(saved.getByRole("button", { name: "Remove agent rule" }), touch);
  await settings.saveChanges(touch);
  const next = await create();
  await waitForIdleTask(api, next.id, profileA.id);
  expect(
    (await previewWorkflowMove(api, next.id, workflow.id, review.id)).recipient?.profile_id,
  ).toBe(profileA.id);
  await api.moveTask(next.id, workflow.id, review.id);
  await expect.poll(async () => (await api.getTask(next.id)).workflow_step_id).toBe(review.id);
  expect(
    (await api.listTaskSessions(next.id)).sessions.every((s) => s.agent_profile_id === profileA.id),
  ).toBe(true);
}

export async function importRuleWarning(page: Page, workspaceId: string, touch: boolean) {
  const settings = new WorkflowSettingsPage(page);
  await settings.goto(workspaceId);
  await activate(page.getByRole("button", { name: "Import", exact: true }), touch);
  const dialog = page.getByRole("dialog");
  await dialog.locator("textarea").fill(
    JSON.stringify({
      version: 5,
      type: "kandev_workflow",
      workflows: [
        {
          name: "Rule import",
          steps: [
            {
              name: "Audit",
              position: 0,
              color: "bg-blue-500",
              is_start_step: true,
              complete_task_on_enter: false,
              agent_profile: { agent_name: "missing", config_options: {} },
              events: {
                on_enter: [
                  {
                    type: "select_agent_profile",
                    config: {
                      rules: [
                        {
                          initial_agent_name: "Codex",
                          agent_profile: { agent_name: "missing", config_options: {} },
                        },
                      ],
                    },
                  },
                ],
              },
            },
          ],
        },
      ],
    }),
  );
  await activate(dialog.getByRole("button", { name: "Import", exact: true }), touch);
  const warning = page.getByTestId("author-exclusion-warnings").filter({ visible: true });
  await expect(warning).toContainText("Codex");
  await expect(warning).toContainText("Audit");
  await capture(warning, touch, "import-warning");
}

export async function stepSummaryJourney(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  touch: boolean,
) {
  const workflow = await api.createWorkflow(seed.workspaceId, "Visible settings");
  const step = await api.createWorkflowStep(workflow.id, "Open a PR", 0);
  await api.createWorkflowStep(workflow.id, "Done", 1);
  await api.updateWorkflowStep(step.id, {
    allow_manual_move: true,
    wip_limit: 3,
    events: {
      on_enter: [
        { type: "auto_start_agent" },
        { type: "enable_plan_mode" },
        {
          type: "configure_session",
          config: { rules: [{ agent_name: "mock-agent", operation: "set", model: "mock-slow" }] },
        },
      ],
    },
  });
  const settings = new WorkflowSettingsPage(page);
  await settings.goto(seed.workspaceId);
  const panel = await settings.selectStep(settings.workflowCard(workflow.id), "Open a PR", touch);
  const summary = panel.getByTestId("session-override-summary");
  await expect(summary).toBeVisible();
  await expect(panel.getByTestId("agent-rules-off")).toBeVisible();
  await expect(panel.getByTestId("add-agent-rule")).toHaveCount(0);
  const options = panel.getByTestId("workflow-step-settings").getByRole("listitem");
  await expect(options).toHaveCount(2);
  await expect(options.filter({ hasText: "Plan mode" })).toBeVisible();
  await expect(options.filter({ hasText: "Task limit" })).toBeVisible();
  const stepCard = settings.stepNodeByName(settings.workflowCard(workflow.id), "Open a PR");
  await expect(stepCard).toContainText(/1 agent override/i);
  await expect(stepCard).toContainText(/limit 3/i);
  const edit = summary.getByTestId("session-override-edit");
  if (touch) {
    const controls = [edit, ...(await options.getByRole("button").all())];
    for (const control of controls) {
      expect((await control.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    }
  }
  await assertNoDocumentHorizontalOverflow(page);
  await capture(panel, touch, "summary");

  const editor = panel.getByTestId(`${step.id}-session-config-editor`);
  await expect(editor).toBeHidden();
  await activate(edit, touch);
  await expect(editor).toBeVisible();
  await expect(edit).toHaveAttribute("aria-expanded", "true");
  await assertNoDocumentHorizontalOverflow(page);
  await capture(panel, touch, "summary-open");
}
