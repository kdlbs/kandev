import type { Page, Request } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { writeFile } from "node:fs/promises";
import { join } from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";
import { WorkspaceMovePage } from "../../pages/workspace-move-page";
import {
  divergeStepSettings,
  restoreStepSettings,
  runningTurnScript,
  seedWorkspaceMove,
  startRepositoryTask,
  transferBody,
} from "../../helpers/workspace-move";
import { OfficeApiClient } from "../../helpers/office-api-client";

const TRANSFER_ROUTE = "**/api/v1/tasks/*/transfer";

function transferKeys(requests: Request[]) {
  return requests.map(
    (request) => (request.postDataJSON() as { idempotency_key: string }).idempotency_key,
  );
}

function recordTransfers(page: Page) {
  const requests: Request[] = [];
  page.on("request", (request) => {
    if (request.method() === "POST" && request.url().endsWith("/transfer")) requests.push(request);
  });
  return requests;
}

test.describe("Task workspace move", () => {
  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.1, 001.3, 004.1, 004.2, 004.4
  test("moves a running task to another workspace and keeps its sessions", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }, testInfo) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Desktop move");
    const gate = join(backend.tmpDir, `workspace-move-${randomUUID()}.release`);
    try {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Desktop workspace move keeps a long readable task title",
        seedData.agentProfileId,
        {
          workflow_id: fixture.sourceWorkflow.id,
          workflow_step_id: fixture.sourceStep.id,
          description: runningTurnScript("desktop", gate),
        },
      );
      await apiClient.wsRequest("task.plan.create", {
        task_id: task.id,
        title: "Move plan",
        content: "Plan survives the workspace move",
      });
      const sessionsBefore = (await apiClient.listTaskSessions(task.id)).sessions.map((s) => s.id);
      // Agent output only: the user prompt contains the same marker text.
      // The move form must read the task after the running turn writes its first marker.
      await expect
        .poll(
          async () =>
            (await apiClient.listSessionMessages(sessionsBefore[0])).messages.some(
              (message) =>
                message.author_type === "agent" && message.content.includes("desktop before move"),
            ),
          { timeout: 30_000 },
        )
        .toBe(true);
      await testPage.goto(`/t/${task.id}`);
      const kanban = new KanbanPage(testPage);
      await kanban.goto(fixture.sourceWorkflow.id);
      await expect(kanban.taskCard(task.id)).toBeVisible();
      const listingUrl = testPage.url();

      await kanban.openTaskContextMenu(task.id);
      await kanban.contextMoveTo().focus();
      await testPage.keyboard.press("ArrowRight");
      await expect(kanban.contextChangeWorkspace()).toBeVisible();
      await testPage.screenshot({ path: testInfo.outputPath("ui-01-desktop-move-menu.png") });
      await testPage.keyboard.press("Escape");
      await testPage.keyboard.press("Escape");

      await kanban.openWorkspaceMoveForm(task.id);
      const form = new WorkspaceMovePage(testPage);
      await expect(form.desktopDialog).toBeVisible();
      await expect(form.form.getByTestId("workspace-move-current")).toContainText("Work");
      await form.choose(
        fixture.destination.id,
        fixture.destinationWorkflow.id,
        fixture.destinationStep.id,
      );
      await testPage.screenshot({ path: testInfo.outputPath("ui-02-desktop-ready.png") });
      await expect
        .poll(async () =>
          (await apiClient.listTaskSessions(task.id)).sessions.map((session) => session.state),
        )
        .toContain("RUNNING");
      await form.submit();
      await expect(form.outcome).toHaveAttribute("data-status", "committed");
      await writeFile(gate, "release");
      await expect(kanban.taskCard(task.id)).toHaveCount(0);
      expect(testPage.url()).toBe(listingUrl);
      await testPage.screenshot({ path: testInfo.outputPath("ui-04-desktop-success.png") });

      await form.press(testPage.getByTestId("workspace-move-open-task"));
      await expect(testPage).toHaveURL(new RegExp(`/t/${task.id}`));
      // The running turn finishes after the move, in the same session transcript.
      await expect
        .poll(
          async () =>
            (await apiClient.listSessionMessages(sessionsBefore[0])).messages.some(
              (message) =>
                message.author_type === "agent" && message.content.includes("desktop after move"),
            ),
          { timeout: 30_000 },
        )
        .toBe(true);
      const moved = await apiClient.getTask(task.id);
      expect(moved.workspace_id).toBe(fixture.destination.id);
      expect(moved.workflow_step_id).toBe(fixture.destinationStep.id);
      expect((await apiClient.listTaskSessions(task.id)).sessions.map((s) => s.id).sort()).toEqual(
        [...sessionsBefore].sort(),
      );
      expect((await apiClient.getTaskPlan(task.id)).content).toContain(
        "Plan survives the workspace move",
      );

      // The persisted transcript keeps the turn's output from before and after the move.
      const transcript = (await apiClient.listSessionMessages(sessionsBefore[0])).messages
        .filter((message) => message.author_type === "agent")
        .map((message) => message.content)
        .join("\n");
      expect(transcript).toContain("desktop before move");
      expect(transcript).toContain("desktop after move");
      await testPage.goto(
        `/?workspaceId=${fixture.destination.id}&workflowId=${fixture.destinationWorkflow.id}`,
      );
      await expect(kanban.taskCardInColumn(moved.title, fixture.destinationStep.id)).toBeVisible();
    } finally {
      await writeFile(gate, "release");
    }
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.2, 004.2, 004.3, 005.2
  test("refuses a step whose settings changed after the form opened and keeps the task", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Incompatible move");
    const task = await apiClient.createTask(seedData.workspaceId, "Incompatible move task", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
    });
    const requests = recordTransfers(testPage);
    const kanban = new KanbanPage(testPage);
    await kanban.goto(fixture.sourceWorkflow.id);
    await kanban.openWorkspaceMoveForm(task.id);
    const form = new WorkspaceMovePage(testPage);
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
    await expect(form.outcome).toHaveAttribute("role", "alert");
    await testPage.screenshot({ path: testInfo.outputPath("ui-04-desktop-rejected.png") });
    expect((await apiClient.getTask(task.id)).workspace_id).toBe(seedData.workspaceId);
    await expect(kanban.taskCard(task.id)).toBeVisible();

    await restoreStepSettings(apiClient, fixture.destinationStep.id);
    await form.submit();
    await expect(form.outcome).toHaveAttribute("data-status", "committed");
    const keys = transferKeys(requests);
    expect(keys).toHaveLength(2);
    expect(keys[1]).not.toBe(keys[0]);
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-003.1, 005.3
  test("resolves a lost committed response only through the same request", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Uncertain move");
    const task = await apiClient.createTask(seedData.workspaceId, "Uncertain move task", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
    });
    const requests = recordTransfers(testPage);
    let attempt = 0;
    await testPage.route(TRANSFER_ROUTE, async (route) => {
      attempt += 1;
      if (attempt === 1) {
        await route.fetch(); // the backend commits; the browser never sees the response
        await route.abort("connectionreset");
        return;
      }
      if (attempt === 2) {
        await route.fulfill({ status: 403, json: { error: "insufficient permissions" } });
        return;
      }
      await route.continue();
    });
    const kanban = new KanbanPage(testPage);
    await kanban.goto(fixture.sourceWorkflow.id);
    await kanban.openWorkspaceMoveForm(task.id);
    const form = new WorkspaceMovePage(testPage);
    await form.choose(
      fixture.destination.id,
      fixture.destinationWorkflow.id,
      fixture.destinationStep.id,
    );
    await form.submit();
    await expect(form.outcome).toHaveAttribute("data-status", "uncertain");
    await expect(form.submitButton).toBeDisabled();
    await testPage.screenshot({ path: testInfo.outputPath("ui-04-desktop-uncertain.png") });

    await form.press(testPage.getByTestId("workspace-move-check-result"));
    await expect(form.outcome).toHaveAttribute("data-status", "check-unavailable");
    await expect(form.submitButton).toBeDisabled();
    await testPage.screenshot({ path: testInfo.outputPath("ui-04-desktop-cannot-check.png") });

    await form.press(testPage.getByTestId("workspace-move-check-result"));
    await expect(form.outcome).toHaveAttribute("data-status", "committed");
    expect(new Set(transferKeys(requests)).size).toBe(1);
    expect(requests).toHaveLength(3);
    expect((await apiClient.getTask(task.id)).workspace_id).toBe(fixture.destination.id);
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-005.3
  test("settles a lost domain rejection before allowing a reviewed move", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Lost rejection");
    const task = await apiClient.createTask(seedData.workspaceId, "Lost rejection task", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
    });
    const requests = recordTransfers(testPage);
    let dropped = false;
    await testPage.route(TRANSFER_ROUTE, async (route) => {
      if (dropped) return route.continue();
      dropped = true;
      const response = await route.fetch(); // real 409 step_incompatible
      expect(response.status()).toBe(409);
      await route.abort("connectionreset");
    });
    const kanban = new KanbanPage(testPage);
    await kanban.goto(fixture.sourceWorkflow.id);
    await kanban.openWorkspaceMoveForm(task.id);
    const form = new WorkspaceMovePage(testPage);
    await form.choose(
      fixture.destination.id,
      fixture.destinationWorkflow.id,
      fixture.destinationStep.id,
    );
    await divergeStepSettings(apiClient, fixture.destinationStep.id);
    await form.submit();
    await expect(form.outcome).toHaveAttribute("data-status", "uncertain");

    await form.press(testPage.getByTestId("workspace-move-check-result"));
    await expect(form.outcome).toHaveAttribute("data-status", "operation-rejected");
    await expect(form.submitButton).toBeDisabled();
    expect((await apiClient.getTask(task.id)).workspace_id).toBe(seedData.workspaceId);

    await restoreStepSettings(apiClient, fixture.destinationStep.id);
    await form.press(testPage.getByTestId("workspace-move-refresh-task"));
    await form.chooseStep(fixture.destinationStep.id);
    await form.submit();
    await expect(form.outcome).toHaveAttribute("data-status", "committed");
    const keys = transferKeys(requests);
    expect(keys[0]).toBe(keys[1]);
    expect(keys[2]).not.toBe(keys[0]);
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-004.4, 005.4
  test("keeps an open task and its session while it leaves and returns", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Open task move");
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Open task continuity",
      seedData.agentProfileId,
      {
        workflow_id: fixture.sourceWorkflow.id,
        workflow_step_id: fixture.sourceStep.id,
        description: 'e2e:message("continuity transcript")',
      },
    );
    await testPage.goto(`/t/${task.id}`);
    const transcript = testPage.getByText("continuity transcript", { exact: true }).last();
    await expect(transcript).toBeVisible({ timeout: 30_000 });
    const routeBefore = testPage.url();

    const departureRead = testPage.waitForResponse(
      (response) =>
        response.request().method() === "GET" &&
        new URL(response.url()).pathname === `/api/v1/tasks/${task.id}`,
    );
    await apiClient.transferTask(
      task.id,
      await transferBody(
        apiClient,
        task.id,
        {
          workspaceId: fixture.destination.id,
          workflowId: fixture.destinationWorkflow.id,
          stepId: fixture.destinationStep.id,
        },
        `away-${task.id}`,
      ),
    );
    // Departure reconciliation reads the canonical task; the return must not race that read.
    const departure = await departureRead;
    expect((await departure.json()).workspace_id).toBe(fixture.destination.id);
    await expect
      .poll(() => testPage.evaluate(() => window.location.pathname))
      .toBe(new URL(routeBefore).pathname);
    await expect(transcript).toBeVisible();

    await apiClient.transferTask(
      task.id,
      await transferBody(
        apiClient,
        task.id,
        {
          workspaceId: seedData.workspaceId,
          workflowId: fixture.sourceWorkflow.id,
          stepId: fixture.sourceStep.id,
        },
        `back-${task.id}`,
      ),
    );
    await expect(transcript).toBeVisible();
    const kanban = new KanbanPage(testPage);
    await kanban.goto(fixture.sourceWorkflow.id);
    await expect(kanban.taskCard(task.id)).toBeVisible();
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.2, 001.4, 004.3, 005.2
  test("names a workspace-owned label that blocks the move and clears after repair", async ({
    testPage,
    apiClient,
    backend,
    seedData,
  }, testInfo) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Label blocked move");
    const task = await apiClient.createTask(seedData.workspaceId, "Label blocked task", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
    });
    const officeApi = new OfficeApiClient(backend.baseUrl, backend.ensureReady);
    await officeApi.addLabel(seedData.workspaceId, task.id, "Source label");
    const requests = recordTransfers(testPage);
    const kanban = new KanbanPage(testPage);
    await kanban.goto(fixture.sourceWorkflow.id);
    await kanban.openWorkspaceMoveForm(task.id);
    const form = new WorkspaceMovePage(testPage);
    await form.choose(
      fixture.destination.id,
      fixture.destinationWorkflow.id,
      fixture.destinationStep.id,
    );
    await form.submit();

    await expect(testPage.getByTestId("workspace-move-rejection")).toHaveAttribute(
      "data-code",
      "workspace_relation_unmapped",
    );
    await expect(form.outcome).toContainText("blocks this move");
    await testPage.screenshot({ path: testInfo.outputPath("ui-04-desktop-label-blocked.png") });
    expect((await apiClient.getTask(task.id)).workspace_id).toBe(seedData.workspaceId);
    await expect(kanban.taskCard(task.id)).toBeVisible();

    await officeApi.removeLabel(seedData.workspaceId, task.id, "Source label");
    await form.press(testPage.getByTestId("workspace-move-cancel"));
    await expect(form.desktopDialog).toHaveCount(0);
    await kanban.openWorkspaceMoveForm(task.id);
    const reopened = new WorkspaceMovePage(testPage);
    await reopened.choose(
      fixture.destination.id,
      fixture.destinationWorkflow.id,
      fixture.destinationStep.id,
    );
    await reopened.submit();
    await expect(reopened.outcome).toHaveAttribute("data-status", "committed");
    const keys = transferKeys(requests);
    expect(keys).toHaveLength(2);
    expect(keys[1]).not.toBe(keys[0]);
    expect((await apiClient.getTask(task.id)).workspace_id).toBe(fixture.destination.id);
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-003.1, 005.3
  test("settles a lost source_changed response before allowing a reviewed move", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Lost source change");
    const task = await apiClient.createTask(seedData.workspaceId, "Lost source change task", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
    });
    const requests = recordTransfers(testPage);
    let dropped = false;
    await testPage.route(TRANSFER_ROUTE, async (route) => {
      if (dropped) return route.continue();
      dropped = true;
      const response = await route.fetch(); // real 409 source_changed
      expect(response.status()).toBe(409);
      await route.abort("connectionreset");
    });
    const kanban = new KanbanPage(testPage);
    await kanban.goto(fixture.sourceWorkflow.id);
    await kanban.openWorkspaceMoveForm(task.id);
    const form = new WorkspaceMovePage(testPage);
    await expect(form.form.getByTestId("workspace-move-current")).toContainText("Work");
    // The form captured the task version at open; a title edit makes that version stale.
    await apiClient.updateTaskTitle(task.id, "Lost source change task, edited");
    await form.choose(
      fixture.destination.id,
      fixture.destinationWorkflow.id,
      fixture.destinationStep.id,
    );
    await form.submit();
    await expect(form.outcome).toHaveAttribute("data-status", "uncertain");

    await form.press(testPage.getByTestId("workspace-move-check-result"));
    await expect(form.outcome).toHaveAttribute("data-status", "operation-rejected");
    await expect(form.submitButton).toBeDisabled();
    const unchanged = await apiClient.getTask(task.id);
    expect(unchanged.workspace_id).toBe(seedData.workspaceId);
    expect(unchanged.title).toBe("Lost source change task, edited");

    await form.press(testPage.getByTestId("workspace-move-refresh-task"));
    await expect(testPage.getByTestId("workspace-move-refresh-task")).toHaveCount(0);
    await expect(form.outcome).toHaveCount(0);
    await form.chooseStep(fixture.destinationStep.id);
    await expect(form.form.getByTestId("workspace-move-step")).toContainText(
      fixture.destinationStep.name,
    );
    await form.submit();
    await expect(form.outcome).toHaveAttribute("data-status", "committed");
    const keys = transferKeys(requests);
    expect(keys).toHaveLength(3);
    expect(keys[1]).toBe(keys[0]);
    expect(keys[2]).not.toBe(keys[0]);
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7, 005.2, 005.3
  test("keeps the same check until the destination registers the repository, then moves the attachment", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Repository mapping");
    const task = await apiClient.createTask(seedData.workspaceId, "Repository mapping task", {
      workflow_id: fixture.sourceWorkflow.id,
      workflow_step_id: fixture.sourceStep.id,
      repository_ids: [seedData.repositoryId],
    });
    const requests = recordTransfers(testPage);
    let dropped = false;
    await testPage.route(TRANSFER_ROUTE, async (route) => {
      if (dropped) return route.continue();
      dropped = true;
      const response = await route.fetch(); // real 409 repository_mapping_required
      expect(response.status()).toBe(409);
      await route.abort("connectionreset");
    });
    const kanban = new KanbanPage(testPage);
    await kanban.goto(fixture.sourceWorkflow.id);
    await kanban.openWorkspaceMoveForm(task.id);
    const form = new WorkspaceMovePage(testPage);
    await form.choose(
      fixture.destination.id,
      fixture.destinationWorkflow.id,
      fixture.destinationStep.id,
    );
    await form.submit();
    await expect(form.outcome).toHaveAttribute("data-status", "uncertain");

    await form.press(testPage.getByTestId("workspace-move-check-result"));
    await expect(form.outcome).toHaveAttribute("data-status", "check-unavailable");
    const reason = testPage.getByTestId("workspace-move-check-reason");
    await expect(reason).toHaveAttribute("data-code", "repository_mapping_required");
    await expect(form.outcome).not.toContainText(seedData.repositoryPath);
    await expect(form.submitButton).toBeDisabled();
    await testPage.screenshot({ path: testInfo.outputPath("ui-01-desktop-mapping-check.png") });
    expect((await apiClient.getTask(task.id)).workspace_id).toBe(seedData.workspaceId);

    const registered = await apiClient.createRepository(
      fixture.destination.id,
      seedData.repositoryPath,
    );
    await form.press(testPage.getByTestId("workspace-move-check-result"));
    await expect(form.outcome).toHaveAttribute("data-status", "committed");
    expect(new Set(transferKeys(requests)).size).toBe(1);
    expect(requests).toHaveLength(3);
    const moved = await apiClient.getTask(task.id);
    expect(moved.workspace_id).toBe(fixture.destination.id);
    expect(moved.repositories?.map((repository) => repository.repository_id)).toEqual([
      registered.id,
    ]);
  });

  // @covers AC-TASKS-CROSS-WORKSPACE-TRANSFER-001.7, 001.9, 005.2
  test("refuses a task whose repository is in use and leaves it in place", async ({
    testPage,
    backend,
    apiClient,
    seedData,
  }, testInfo) => {
    const fixture = await seedWorkspaceMove(apiClient, seedData, "Repository in use");
    await apiClient.createRepository(fixture.destination.id, seedData.repositoryPath);
    const gate = join(backend.tmpDir, `workspace-move-${randomUUID()}.release`);
    try {
      const task = await startRepositoryTask(apiClient, seedData, fixture, gate, "desktop");
      const kanban = new KanbanPage(testPage);
      await kanban.goto(fixture.sourceWorkflow.id);
      await kanban.openWorkspaceMoveForm(task.id);
      const form = new WorkspaceMovePage(testPage);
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
      await expect(form.outcome).toHaveAttribute("role", "alert");
      await expect(form.outcome).toContainText("Stop its sessions");
      await testPage.screenshot({ path: testInfo.outputPath("ui-01-desktop-repository-busy.png") });

      await testPage.reload();
      await expect(kanban.taskCard(task.id)).toBeVisible();
      const unchanged = await apiClient.getTask(task.id);
      expect(unchanged.workspace_id).toBe(seedData.workspaceId);
      expect(unchanged.repositories?.map((repository) => repository.repository_id)).toEqual([
        seedData.repositoryId,
      ]);
    } finally {
      await writeFile(gate, "release");
    }
  });
});
