import { checkPlanHandoff } from "./plan-implementation-helpers";
import { checkGeometry } from "./plan-download-helpers";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
// Filename starts with "mobile-" so this runs under the mobile-chrome project.
import { type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { planScript } from "../../helpers/seed-session-messages";
import { waitForSessionState } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const PLAN_STEP = "Build the mobile toolbar implement action";

async function seedMobileTaskWithPlan(testPage: Page, apiClient: ApiClient, seedData: SeedData) {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Plan toolbar implement mobile",
    seedData.agentProfileId,
    {
      description: planScript(`## Plan\n\n1. ${PLAN_STEP}`),
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await expect.poll(() => apiClient.getTaskPlan(task.id), { timeout: 30_000 }).not.toBeNull();
  await session.waitForChatIdle({ timeout: 45_000 });
  await session.composerReady();
  expect(task.session_id, "task must have a session to await").toBeTruthy();
  await waitForSessionState(apiClient, {
    taskId: task.id,
    sessionId: task.session_id as string,
    expectedState: "WAITING_FOR_INPUT",
    message: "the plan session did not settle before enabling the toolbar",
    timeout: 30_000,
  });
  await openMobilePlanPanel(testPage, session);
  // The implement button is disabled until the panel actually holds the plan.
  // Two transports can deliver it -- the `task.plan.created` notification
  // (which marks the store loaded, so mounting the panel fetches nothing) or a
  // `task.plan.get` on mount when that notification lost the race -- so there
  // is no single frame to wait for here. Wait on the plan *content*, which is
  // the button's real precondition, instead of on the button's own pending
  // state. Everything downstream of this does have one signal, and uses it.
  await expect(session.planPanel).toContainText(PLAN_STEP);
  return { taskId: task.id, sessionId: task.session_id!, session };
}

async function openMobilePlanPanel(testPage: Page, session: SessionPage) {
  await session.togglePlanMode();
  await switchMobileTaskView(testPage, "Plan");
  await expect(session.planPanel).toBeVisible({ timeout: 10_000 });
}

test.describe("mobile: Plan toolbar implement", () => {
  test("marks the plan implemented and remains disabled after refresh", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(180_000);
    // Must be armed before the first navigation: Playwright only reports
    // sockets opened after the listener is attached.
    const ws = watchWs(testPage);
    const { sessionId, session } = await seedMobileTaskWithPlan(testPage, apiClient, seedData);

    const toolbarButton = testPage.getByTestId("plan-toolbar-implement-button");
    await expect(toolbarButton).toBeVisible({ timeout: 10_000 });
    await expect(toolbarButton).toBeEnabled({ timeout: 60_000 });
    await expect(toolbarButton).toBeInViewport();

    const toolbarSpacing = await testPage
      .getByTestId("plan-toolbar-implement-control")
      .evaluate((control) => {
        const toolbar = control.closest(".border-b");
        if (!(toolbar instanceof HTMLElement)) return null;
        const controlRect = control.getBoundingClientRect();
        const toolbarRect = toolbar.getBoundingClientRect();
        return {
          top: controlRect.top - toolbarRect.top,
          bottom: toolbarRect.bottom - controlRect.bottom,
          toolbarHeight: toolbarRect.height,
          controlHeight: controlRect.height,
        };
      });
    const expectedToolbarSpacing = await testPage.evaluate(() => {
      const usesTouchGeometry =
        matchMedia("(max-width: 47.999rem)").matches || matchMedia("(pointer: coarse)").matches;
      return usesTouchGeometry
        ? { toolbarHeight: 48, controlHeight: 46 }
        : { toolbarHeight: 30, controlHeight: 22 };
    });
    expect(toolbarSpacing?.toolbarHeight).toBe(expectedToolbarSpacing.toolbarHeight);
    expect(toolbarSpacing?.controlHeight).toBe(expectedToolbarSpacing.controlHeight);
    expect(toolbarSpacing?.top).toBeGreaterThanOrEqual(0);
    expect(toolbarSpacing?.bottom).toBeGreaterThanOrEqual(0);

    await checkGeometry(testPage, true);
    for (const width of [320, 360, 767, 390]) {
      await testPage.setViewportSize({ width, height: 800 });
      await checkGeometry(testPage, true);
    }
    await prCapture.screenshot("plan-enabled");
    const editor = session.planEditor();
    await editor.press("ControlOrMeta+a");
    await editor.press("Backspace");
    await checkGeometry(testPage, true, "empty");
    await prCapture.screenshot("plan-empty");
    await editor.press("ControlOrMeta+z");
    await editor.press("ArrowRight");
    await expect(editor).toContainText(PLAN_STEP);
    await expect(toolbarButton).toBeEnabled();
    const menu = session.planPanel.getByTestId("plan-toolbar-implement-menu-trigger");
    await menu.tap();
    await expect(testPage.getByTestId("plan-toolbar-implement-fresh-menu-item")).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(menu).toBeFocused();

    // Tapping implement sends `task.plan.implementation_started` over the WS.
    // Its reply is what stamps the plan and re-disables the button, so wait on
    // the reply rather than polling the backend for 30s for the same fact.
    const implementationStarted = ws.waitForResponse("task.plan.implementation_started");
    await toolbarButton.tap();
    const stamped = await implementationStarted;
    expect(stamped.payload.implementation_started_session_id).toBe(sessionId);

    await expect(toolbarButton).toBeVisible();
    await expect(toolbarButton).toBeDisabled();
    await testPage.screenshot({ path: test.info().outputPath("direct.png") });

    // After a reload the store is empty, so remounting the panel does refetch:
    // `task.plan.get` carries the stamp that keeps the button disabled.
    const planReloaded = ws.waitForResponse("task.plan.get");
    await testPage.reload();
    await session.waitForLoad();
    await openMobilePlanPanel(testPage, session);
    await planReloaded;
    await expect(testPage.getByTestId("plan-toolbar-implement-button")).toBeVisible();
    await expect(testPage.getByTestId("plan-toolbar-implement-button")).toBeDisabled();
    await checkGeometry(testPage, true);
  });
});

test("phone composer groups Implement with Plan and keeps fresh implementation reachable", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120000);
  const { session, taskId, sessionId } = await seedMobileTaskWithPlan(
    testPage,
    apiClient,
    seedData,
  );
  await switchMobileTaskView(testPage, "Chat");
  const chat = session.activeChat();
  const row = chat.getByTestId("composer-context-row");
  const primary = chat.getByTestId("implement-plan-button");
  await expect(row.getByText("Plan", { exact: true })).toBeVisible();
  await expect(primary).toBeVisible();
  for (const width of [390, 360, 320]) {
    await testPage.setViewportSize({ width, height: 760 });
    const chip = (await row.getByText("Plan", { exact: true }).boundingBox())!;
    const implement = (await primary.boundingBox())!;
    expect(Math.abs(chip.y + chip.height / 2 - implement.y - implement.height / 2)).toBeLessThan(2);
    expect(implement.height).toBeGreaterThanOrEqual(44);
    expect((await row.boundingBox())!.height).toBe(44);
  }
  await prCapture.screenshot("composer-plan-actions", {
    caption: "Plan and Implement share one line at 320px",
  });
  await chat.getByTestId("implement-plan-menu-trigger").tap();
  await expect(testPage.getByTestId("implement-fresh-menu-item")).toBeVisible();
  await testPage.keyboard.press("Escape");
  await testPage.evaluate(() => {
    document.documentElement.style.fontSize = "32px";
  });
  await expect(primary).toBeHidden();
  await chat.getByTestId("phone-composer-more").tap();
  await expect(testPage.getByRole("button", { name: "Implement", exact: true })).toBeVisible();
  await testPage.keyboard.press("Escape");
  await testPage.evaluate(() => {
    document.documentElement.style.fontSize = "";
  });
  await expect(primary).toBeVisible();
  await row.getByTestId("context-chip-remove").tap();
  await expect(row).toHaveCount(0);
  await chat.getByTestId("phone-composer-more").tap();
  await expect(testPage.getByRole("button", { name: "Implement", exact: true })).toBeVisible();
  const fresh = testPage.getByRole("button", { name: "Implement in fresh agent", exact: true });
  await fresh.tap();
  await expect
    .poll(async () => (await apiClient.listTaskSessions(taskId)).sessions.length, {
      timeout: 30000,
    })
    .toBe(2);
  const started = (await apiClient.listTaskSessions(taskId)).sessions.find(
    (s) => s.id !== sessionId,
  )!;
  await expect
    .poll(async () => (await apiClient.getTaskPlan(taskId))?.implementation_started_session_id, {
      timeout: 30000,
    })
    .toBe(started.id);
});

test("phone composer starts implementation in the current session from the Plan row", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120000);
  const { taskId, sessionId, session } = await seedMobileTaskWithPlan(
    testPage,
    apiClient,
    seedData,
  );
  await switchMobileTaskView(testPage, "Chat");
  const chat = session.activeChat();
  const implement = chat.getByTestId("implement-plan-button");
  await expect(implement).toBeVisible();
  const upload = Promise.withResolvers<void>();
  await testPage.route("**/api/v1/attachments", async (route) => {
    await upload.promise;
    await route.continue();
  });
  const uploaded = testPage.waitForResponse(
    (resp) => resp.url().endsWith("/api/v1/attachments") && resp.request().method() === "POST",
  );
  await chat
    .locator('input[type="file"]')
    .first()
    .setInputFiles({
      name: "implementation-notes.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("Review notes"),
    });
  try {
    await expect(implement).toBeDisabled();
    await expect(chat.getByTestId("implement-plan-menu-trigger")).toBeDisabled();
  } finally {
    upload.resolve();
  }
  expect((await uploaded).ok()).toBe(true);
  await expect(implement).toBeEnabled();
  const box = (await implement.boundingBox())!;
  await implement.tap({ position: { x: box.width - 2, y: box.height / 2 } });
  await expect
    .poll(async () => (await apiClient.getTaskPlan(taskId))?.implementation_started_session_id, {
      timeout: 30000,
    })
    .toBe(sessionId);
  await testPage.reload();
  await session.waitForLoad();
  expect((await apiClient.listTaskSessions(taskId)).sessions).toHaveLength(1);
  expect((await apiClient.getTaskPlan(taskId))?.implementation_started_session_id).toBe(sessionId);
});

// @covers AC-TASKS-PLAN-IMPLEMENTATION-001.1 AC-TASKS-PLAN-IMPLEMENTATION-001.3
for (const surface of ["panel", "chat"] as const) {
  test(
    "moves from Plan to Implementation via " + surface,
    async ({ testPage, apiClient, seedData }) => {
      test.setTimeout(120000);
      await checkPlanHandoff(testPage, apiClient, seedData, surface, true);
    },
  );
}
