import type { Page } from "@playwright/test";
import { test, expect } from "../../fixtures/office-fixture";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp } from "../../helpers/causal-waits";
import { openMobileOfficeBoard, selectMobileOfficeStatus } from "../../helpers/office-mobile-board";

/**
 * Phone parity for REQ-OFFICE-HUMAN-DONE-001/-002: the status picker and board move
 * apply the same completion rules and show a pending approver's refusal.
 */

async function firstAndFinalSteps(apiClient: ApiClient, workflowId: string) {
  const { steps } = await apiClient.listWorkflowSteps(workflowId);
  const sorted = [...steps].sort((a, b) => a.position - b.position);
  return { first: sorted[0], final: sorted[sorted.length - 1] };
}

test.describe("Office status picker Done on mobile", () => {
  test("Done before the final step moves the task there and completes it", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const { first, final } = await firstAndFinalSteps(apiClient, officeSeed.workflowId);
    const task = await apiClient.createTask(officeSeed.workspaceId, "Mobile Done Move", {
      workflow_id: officeSeed.workflowId,
      workflow_step_id: first.id,
    });

    await testPage.goto(`/office/tasks/${task.id}`);
    await testPage.getByTestId("office-task-properties-trigger").tap();
    await testPage.getByTestId("status-picker-trigger").tap();
    const changed = waitForHttp(testPage, "PATCH", new RegExp(`/api/v1/office/tasks/${task.id}$`));
    await testPage.getByTestId("status-picker-option-done").tap();
    const response = await changed;
    expect(response.status()).toBe(200);
    expect(response.request().postDataJSON()).toEqual({ status: "done" });

    await expect(testPage.getByTestId("status-picker-trigger")).toContainText(/Done/i);
    await expect
      .poll(async () => {
        const persisted = await apiClient.getTask(task.id);
        return { state: persisted.state, stepId: persisted.workflow_step_id };
      })
      .toEqual({ state: "COMPLETED", stepId: final.id });
  });

  test("a pending approver refusal is shown and nothing changes", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    const approver = (await officeApi.createAgent(officeSeed.workspaceId, {
      name: "Mobile Done Approver",
      role: "worker",
    })) as { id: string };
    const { first } = await firstAndFinalSteps(apiClient, officeSeed.workflowId);
    const task = await apiClient.createTask(officeSeed.workspaceId, "Mobile Done Gated", {
      workflow_id: officeSeed.workflowId,
      workflow_step_id: first.id,
    });
    const attach = await apiClient.rawRequest("POST", `/api/v1/office/tasks/${task.id}/approvers`, {
      agent_profile_id: approver.id,
    });
    expect(attach.ok).toBe(true);
    const before = await apiClient.getTask(task.id);

    await testPage.goto(`/office/tasks/${task.id}`);
    await testPage.getByTestId("office-task-properties-trigger").tap();
    const trigger = testPage.getByTestId("status-picker-trigger");
    const initialLabel = (await trigger.textContent()) ?? "";
    await trigger.tap();
    const changed = waitForHttp(testPage, "PATCH", new RegExp(`/api/v1/office/tasks/${task.id}$`));
    await testPage.getByTestId("status-picker-option-done").tap();
    const response = await changed;
    expect(response.status()).toBe(409);
    expect(response.request().postDataJSON()).toEqual({ status: "done" });

    await expect(
      testPage.getByText(/awaiting approval from Mobile Done Approver/i).first(),
    ).toBeVisible();
    await expect(trigger).toHaveText(initialLabel);
    const after = await apiClient.getTask(task.id);
    expect({ state: after.state, stepId: after.workflow_step_id }).toEqual({
      state: before.state,
      stepId: before.workflow_step_id,
    });
  });
});

async function moveBlockedCardToDone(page: Page, taskId: string) {
  await page.getByTestId(`mobile-task-board-move-${taskId}`).tap();
  await page.getByTestId("mobile-task-board-move-option-done").tap();
}

test.describe("Office board Done on mobile", () => {
  // @covers AC-OFFICE-HUMAN-DONE-001.5
  test("moving a card to Done completes it before its final step", async ({
    testPage,
    apiClient,
    officeSeed,
  }) => {
    const { first, final } = await firstAndFinalSteps(apiClient, officeSeed.workflowId);
    const task = await apiClient.createTask(officeSeed.workspaceId, "Phone board Done", {
      workflow_id: officeSeed.workflowId,
      workflow_step_id: first.id,
    });
    const seeded = await apiClient.rawRequest("PATCH", `/api/v1/office/tasks/${task.id}`, {
      status: "blocked",
    });
    expect(seeded.status).toBe(200);
    expect((await apiClient.getTask(task.id)).workflow_step_id).toBe(first.id);
    await testPage.goto("/office/tasks");
    await openMobileOfficeBoard(testPage);
    await selectMobileOfficeStatus(testPage, "blocked");
    const changed = waitForHttp(testPage, "PATCH", new RegExp(`/api/v1/office/tasks/${task.id}$`));

    await moveBlockedCardToDone(testPage, task.id);

    const response = await changed;
    expect(response.status()).toBe(200);
    expect(response.request().postDataJSON()).toEqual({ status: "done" });
    await selectMobileOfficeStatus(testPage, "done");
    await expect(testPage.getByTestId(`mobile-task-board-card-${task.id}`)).toBeVisible();
    await expect
      .poll(async () => {
        const persisted = await apiClient.getTask(task.id);
        return { state: persisted.state, stepId: persisted.workflow_step_id };
      })
      .toEqual({ state: "COMPLETED", stepId: final.id });
  });

  // @covers AC-OFFICE-HUMAN-DONE-001.3 AC-OFFICE-HUMAN-DONE-001.5
  test("pending approval refuses Done and restores the card", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    const approver = (await officeApi.createAgent(officeSeed.workspaceId, {
      name: "Phone board approver",
      role: "worker",
    })) as { id: string };
    const { first } = await firstAndFinalSteps(apiClient, officeSeed.workflowId);
    const task = await apiClient.createTask(officeSeed.workspaceId, "Phone board refused", {
      workflow_id: officeSeed.workflowId,
      workflow_step_id: first.id,
    });
    const seeded = await apiClient.rawRequest("PATCH", `/api/v1/office/tasks/${task.id}`, {
      status: "blocked",
    });
    expect(seeded.status).toBe(200);
    const attach = await apiClient.rawRequest("POST", `/api/v1/office/tasks/${task.id}/approvers`, {
      agent_profile_id: approver.id,
    });
    expect(attach.ok).toBe(true);
    const before = await apiClient.getTask(task.id);
    expect(before.workflow_step_id).toBe(first.id);
    await testPage.goto("/office/tasks");
    await openMobileOfficeBoard(testPage);
    await selectMobileOfficeStatus(testPage, "blocked");
    const changed = waitForHttp(testPage, "PATCH", new RegExp(`/api/v1/office/tasks/${task.id}$`));

    await moveBlockedCardToDone(testPage, task.id);

    const response = await changed;
    expect(response.status()).toBe(409);
    expect(response.request().postDataJSON()).toEqual({ status: "done" });
    await expect(testPage.getByText(/awaiting approval from Phone board approver/i)).toBeVisible();
    await expect(
      testPage
        .getByTestId("mobile-task-board-column-blocked")
        .getByTestId(`mobile-task-board-card-${task.id}`),
    ).toBeVisible();
    const after = await apiClient.getTask(task.id);
    expect({ state: after.state, stepId: after.workflow_step_id }).toEqual({
      state: before.state,
      stepId: before.workflow_step_id,
    });
  });
});

test("a queued Done on a phone waits for room without promising completion", async ({
  testPage,
  apiClient,
  officeSeed,
}) => {
  const { first, final } = await firstAndFinalSteps(apiClient, officeSeed.workflowId);
  try {
    await apiClient.updateWorkflowStep(final.id, { wip_limit: 1, complete_task_on_enter: false });
    const holder = await apiClient.createTask(officeSeed.workspaceId, "Phone capacity holder", {
      workflow_id: officeSeed.workflowId,
      workflow_step_id: final.id,
    });
    expect((await apiClient.getTask(holder.id)).wip_admitted).toBe(true);
    const task = await apiClient.createTask(officeSeed.workspaceId, "Phone queued Done", {
      workflow_id: officeSeed.workflowId,
      workflow_step_id: first.id,
    });
    const before = await apiClient.getTask(task.id);
    expect(before.state).toBe("CREATED");
    expect(before.workflow_step_id).toBe(first.id);
    await testPage.goto(`/office/tasks/${task.id}`);
    await testPage.getByTestId("office-task-properties-trigger").tap();
    const trigger = testPage.getByTestId("status-picker-trigger");
    const initialLabel = (await trigger.textContent()) ?? "";
    await trigger.tap();
    const changed = waitForHttp(testPage, "PATCH", new RegExp(`/api/v1/office/tasks/${task.id}$`));
    await testPage.getByTestId("status-picker-option-done").tap();
    const response = await changed;
    expect(response.status()).toBe(200);
    expect(response.request().postDataJSON()).toEqual({ status: "done" });
    expect(await response.json()).toMatchObject({
      status: "CREATED",
      queued: true,
      workflow_step: { id: final.id, name: final.name },
    });
    await expect(
      testPage.getByText(`Queued for "${final.name}". Waiting for room.`, { exact: true }).first(),
    ).toBeVisible();
    await expect(trigger).toHaveText(initialLabel);
    await expect
      .poll(async () => {
        const persisted = await apiClient.getTask(task.id);
        return {
          state: persisted.state,
          stepId: persisted.workflow_step_id,
          queuedFor: persisted.queued_for_step_id,
          admitted: persisted.wip_admitted,
        };
      })
      .toEqual({ state: before.state, stepId: final.id, queuedFor: final.id, admitted: false });
  } finally {
    await apiClient.updateWorkflowStep(final.id, {
      wip_limit: final.wip_limit ?? 0,
      complete_task_on_enter: final.complete_task_on_enter ?? false,
    });
  }
});
