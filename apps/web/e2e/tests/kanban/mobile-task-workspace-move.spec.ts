import type { Locator, Page } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { waitForFiniteAnimations } from "../../helpers/animations";
import {
  divergeStepSettings,
  restoreStepSettings,
  seedWorkspaceMove,
  startRepositoryTask,
} from "../../helpers/workspace-move";
import { WorkspaceMovePage } from "../../pages/workspace-move-page";

async function openSourceBoard(page: Page, workflowId: string) {
  await page.goto(`/?workflowId=${encodeURIComponent(workflowId)}`);
  await page.getByTestId("mobile-kanban-layout").waitFor({ state: "visible" });
}

async function openMoveDrawer(page: Page, taskId: string) {
  await page.getByTestId(`task-card-${taskId}`).getByRole("button", { name: "More options" }).tap();
  await page.getByTestId("task-context-move-to").tap();
  await page.getByTestId("task-context-change-workspace").tap();
  const form = new WorkspaceMovePage(page, true);
  await expect(form.phoneDrawer).toBeVisible();
  await waitForFiniteAnimations(form.phoneDrawer);
  return form;
}

async function box(locator: Locator) {
  const value = await locator.boundingBox();
  if (!value) throw new Error("element has no layout box");
  return value;
}

/** Inset drawer within the dynamic viewport, fixed footer, touch-sized actions. */
async function expectPhoneGeometry(page: Page, form: WorkspaceMovePage) {
  const viewport = page.viewportSize()!;
  const drawer = await box(form.phoneDrawer);
  expect(drawer.y).toBeGreaterThanOrEqual(0);
  expect(drawer.y + drawer.height).toBeLessThanOrEqual(viewport.height + 1);
  expect(drawer.x).toBeGreaterThanOrEqual(0);
  expect(drawer.x + drawer.width).toBeLessThanOrEqual(viewport.width + 1);
  for (const testId of ["workspace-move-cancel", "workspace-move-submit", "workspace-move-close"]) {
    const target = await box(page.getByTestId(testId));
    expect(target.height, testId).toBeGreaterThanOrEqual(44);
    expect(target.y + target.height, testId).toBeLessThanOrEqual(viewport.height + 1);
  }
  // Long selected names truncate inside their triggers instead of overflowing the drawer.
  for (const testId of [
    "workspace-move-workspace",
    "workspace-move-workflow",
    "workspace-move-step",
  ]) {
    const trigger = page.getByTestId(testId);
    if (!(await trigger.isVisible())) continue;
    const triggerBox = await box(trigger);
    expect(triggerBox.x + triggerBox.width, testId).toBeLessThanOrEqual(
      drawer.x + drawer.width + 1,
    );
    // The selected label is clipped inside its trigger, never painted past it.
    const label = await trigger.evaluate((element) => {
      const text = element.querySelector("span");
      const clip = text?.closest("div");
      return {
        right: (clip ?? element).getBoundingClientRect().right,
        trigger: element.getBoundingClientRect().right,
      };
    });
    expect(label.right, testId).toBeLessThanOrEqual(label.trigger + 1);
    const body = await box(page.getByTestId("workspace-move-scroll"));
    expect(triggerBox.x + triggerBox.width, testId).toBeLessThanOrEqual(body.x + body.width + 1);
  }
  const scroll = page.getByTestId("workspace-move-scroll");
  expect(await scroll.evaluate((element) => getComputedStyle(element).overflowY)).toBe("auto");
  await assertNoDocumentHorizontalOverflow(page, "phone workspace move drawer");
}

test.describe("Phone task workspace move", () => {
  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-004.5, 004.6, 004.2, 004.4
  test("moves a task from a visible action in an inset drawer", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    const fixture = await seedWorkspaceMove(
      apiClient,
      seedData,
      "Phone move with a deliberately long workspace name for wrapping checks",
    );
    const task = await apiClient.createTask(seedData.workspaceId, "Phone workspace move", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
    });
    await openSourceBoard(testPage, fixture.sourceWorkflow.id);
    await testPage
      .getByTestId(`task-card-${task.id}`)
      .getByRole("button", { name: "More options" })
      .tap();
    await testPage.getByTestId("task-context-move-to").tap();
    await expect(testPage.getByTestId("task-context-change-workspace")).toBeVisible();
    await testPage.screenshot({ path: testInfo.outputPath("ui-03-phone-move-menu.png") });
    await testPage.getByTestId("task-context-change-workspace").tap();
    const form = new WorkspaceMovePage(testPage, true);
    await expect(form.phoneDrawer).toBeVisible();
    await waitForFiniteAnimations(form.phoneDrawer);
    await expectPhoneGeometry(testPage, form);

    await form.choose(
      fixture.destination.id,
      fixture.destinationWorkflow.id,
      fixture.destinationStep.id,
    );
    await form.expectStepDisabled(fixture.incompatibleStep.id);
    // The compatibility read is advisory; the transfer revalidates at commit.
    await divergeStepSettings(apiClient, fixture.destinationStep.id);
    await form.submit();
    await expect(testPage.getByTestId("workspace-move-rejection")).toHaveAttribute(
      "data-code",
      "step_incompatible",
    );
    await expectPhoneGeometry(testPage, form);
    await testPage.screenshot({ path: testInfo.outputPath("ui-03-phone-rejected.png") });

    await restoreStepSettings(apiClient, fixture.destinationStep.id);
    await testPage.screenshot({ path: testInfo.outputPath("ui-03-phone-ready.png") });
    await form.submit();
    await expect(form.outcome).toHaveAttribute("data-status", "committed");
    await expect(testPage.getByTestId(`task-card-${task.id}`)).toHaveCount(0);
    await testPage.screenshot({ path: testInfo.outputPath("ui-04-phone-success.png") });
    await form.press(testPage.getByTestId("workspace-move-open-task"));
    await expect(testPage).toHaveURL(new RegExp(`/t/${task.id}`));
    expect((await apiClient.getTask(task.id)).workspace_id).toBe(fixture.destination.id);
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-004.5
  test("switches between drawer and dialog at the 768px boundary without losing choices", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Boundary move");
    const task = await apiClient.createTask(seedData.workspaceId, "Boundary workspace move", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
    });
    await testPage.setViewportSize({ width: 767, height: 720 });
    await openSourceBoard(testPage, fixture.sourceWorkflow.id);
    const form = await openMoveDrawer(testPage, task.id);
    await form.choose(
      fixture.destination.id,
      fixture.destinationWorkflow.id,
      fixture.destinationStep.id,
    );
    await expectPhoneGeometry(testPage, form);

    await testPage.setViewportSize({ width: 768, height: 720 });
    await expect(form.desktopDialog).toBeVisible();
    await expect(form.phoneDrawer).toHaveCount(0);
    await waitForFiniteAnimations(form.desktopDialog);
    // A coarse pointer keeps touch-sized controls on the wider dialog.
    expect((await box(form.submitButton)).height).toBeGreaterThanOrEqual(44);
    await expect(form.submitButton).toBeEnabled();
    await assertNoDocumentHorizontalOverflow(testPage, "768px workspace move dialog");
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-004.5, 004.6
  test("shows the empty destination catalog and blocks submit", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Phone empty catalog");
    const emptyWorkspace = await apiClient.createWorkspace("Phone empty catalog destination");
    const task = await apiClient.createTask(seedData.workspaceId, "Phone empty catalog task", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
    });
    // Workspaces created through the API bootstrap a kanban workflow, so the
    // empty catalog is answered by the workflow list endpoint instead.
    await testPage.route(
      (url) =>
        url.pathname === "/api/v1/workflows" &&
        url.searchParams.get("workspace_id") === emptyWorkspace.id,
      (route) => route.fulfill({ json: { workflows: [] } }),
    );
    await openSourceBoard(testPage, fixture.sourceWorkflow.id);
    const form = await openMoveDrawer(testPage, task.id);
    await form.chooseWorkspace(emptyWorkspace.id);
    await expect(form.form.getByTestId("workspace-move-no-workflows")).toHaveText(
      "No workflows in this workspace.",
    );
    await expect(form.submitButton).toBeDisabled();
    await expectPhoneGeometry(testPage, form);
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-004.5, 004.6
  test("recovers a failed destination catalog through its retry action", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Phone catalog error");
    const task = await apiClient.createTask(seedData.workspaceId, "Phone catalog error task", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
    });
    let failing = true;
    await testPage.route(
      (url) =>
        url.pathname === "/api/v1/workflows" &&
        url.searchParams.get("workspace_id") === fixture.destination.id,
      async (route) => {
        if (!failing) return route.continue();
        await route.fulfill({ status: 500, json: { error: "workflow catalog unavailable" } });
      },
    );
    await openSourceBoard(testPage, fixture.sourceWorkflow.id);
    const form = await openMoveDrawer(testPage, task.id);
    await form.chooseWorkspace(fixture.destination.id);
    const failure = form.form.getByTestId("workspace-move-workflows-error");
    await expect(failure).toContainText("Could not load workflows.");
    await expectPhoneGeometry(testPage, form);
    await testPage.screenshot({ path: testInfo.outputPath("ui-03-phone-catalog-error.png") });

    failing = false;
    await form.press(failure.getByRole("button", { name: "Retry" }));
    await form.choose(
      fixture.destination.id,
      fixture.destinationWorkflow.id,
      fixture.destinationStep.id,
    );
    await form.submit();
    await expect(form.outcome).toHaveAttribute("data-status", "committed");
    expect((await apiClient.getTask(task.id)).workspace_id).toBe(fixture.destination.id);
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-004.5
  test("keeps the phone drawer at 767px with a fine pointer", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Fine pointer boundary");
    const task = await apiClient.createTask(seedData.workspaceId, "Fine pointer boundary task", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
    });
    const cdp = await testPage.context().newCDPSession(testPage);
    await cdp.send("Emulation.setEmulatedMedia", {
      features: [
        { name: "pointer", value: "fine" },
        { name: "any-pointer", value: "fine" },
      ],
    });
    await testPage.setViewportSize({ width: 767, height: 720 });
    await openSourceBoard(testPage, fixture.sourceWorkflow.id);
    const form = await openMoveDrawer(testPage, task.id);
    await expect(form.desktopDialog).toHaveCount(0);
    await expectPhoneGeometry(testPage, form);

    await testPage.setViewportSize({ width: 768, height: 720 });
    await expect(form.desktopDialog).toBeVisible();
    await expect(form.phoneDrawer).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage, "768px fine-pointer workspace move dialog");
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7, 001.9, 005.2
  test("explains in the drawer that a repository is in use and leaves the task in place", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }, testInfo) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Phone repository in use");
    await apiClient.createRepository(fixture.destination.id, seedData.repositoryPath);
    const gate = join(backend.tmpDir, `workspace-move-${randomUUID()}.release`);
    try {
      const task = await startRepositoryTask(apiClient, seedData, fixture, gate, "phone");
      await openSourceBoard(testPage, fixture.sourceWorkflow.id);
      const form = await openMoveDrawer(testPage, task.id);
      await form.choose(
        fixture.destination.id,
        fixture.destinationWorkflow.id,
        fixture.destinationStep.id,
      );
      await form.submit();
      await expect(testPage.getByTestId("workspace-move-rejection")).toHaveAttribute(
        "data-code",
        "repository_runtime_busy",
      );
      await expect(form.outcome).toContainText("Stop its sessions");
      await expectPhoneGeometry(testPage, form);
      await form.outcome.scrollIntoViewIfNeeded();
      await testPage.screenshot({ path: testInfo.outputPath("ui-01-phone-repository-busy.png") });

      await testPage.reload();
      await expect(testPage.getByTestId(`task-card-${task.id}`)).toBeVisible();
      expect((await apiClient.getTask(task.id)).workspace_id).toBe(seedData.workspaceId);
    } finally {
      await writeFile(gate, "release");
    }
  });
});
