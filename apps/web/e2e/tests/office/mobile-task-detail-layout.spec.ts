import { expect, test } from "../../fixtures/office-fixture";
import { waitForHttp } from "../../helpers/causal-waits";
import { waitForFiniteAnimations } from "../../helpers/animations";

test.describe("Office task detail on mobile", () => {
  test("opens the full-width task page, changes a property, and returns to the task", async ({
    testPage,
    apiClient,
    officeSeed,
    seedData,
  }) => {
    const taskTitle = `Mobile ${"W".repeat(53)}`;
    const taskDescription = `This description uses the full task content width. ${"B".repeat(900)}`;
    const task = await apiClient.createTaskWithAgent(
      officeSeed.workspaceId,
      taskTitle,
      seedData.agentProfileId,
      {
        workflow_id: officeSeed.workflowId,
        description: taskDescription,
        start_agent: false,
      },
    );
    await apiClient.createTask(officeSeed.workspaceId, "Mobile Full Width Subtask", {
      workflow_id: officeSeed.workflowId,
      parent_id: task.id,
    });

    await testPage.goto("/office/tasks");
    const row = testPage.getByTestId(`office-task-row-${task.id}`);
    await expect(row).toBeVisible({ timeout: 10_000 });
    await row.locator("[data-office-task-open]").tap();

    await expect(testPage).toHaveURL(new RegExp(`/office/tasks/${task.id}$`));
    const title = testPage.getByTestId("office-task-title");
    await expect(title).toHaveText(taskTitle);
    await expect(title).toHaveCount(1);
    const body = testPage.getByTestId("office-task-body-content");
    const statusSummary = body.getByTestId("office-task-status-summary");
    await expect(statusSummary).toBeVisible();
    const titleBox = await title.boundingBox();
    const statusSummaryBox = await statusSummary.boundingBox();
    expect(titleBox).not.toBeNull();
    expect(statusSummaryBox).not.toBeNull();
    expect(statusSummaryBox!.y).toBeGreaterThanOrEqual(titleBox!.y + titleBox!.height);
    const propertiesTrigger = statusSummary.getByTestId("office-task-properties-trigger");
    await expect(propertiesTrigger).toBeVisible();
    expect((await propertiesTrigger.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    const description = testPage.getByTestId("office-task-description");
    await expect(description).toHaveText(taskDescription);
    const [titleMetrics, descriptionMetrics] = await Promise.all([
      title.evaluate((element) => ({
        clientWidth: element.clientWidth,
        height: element.getBoundingClientRect().height,
        scrollWidth: element.scrollWidth,
      })),
      description.evaluate((element) => ({
        clientWidth: element.clientWidth,
        height: element.getBoundingClientRect().height,
        scrollWidth: element.scrollWidth,
      })),
    ]);
    expect(titleMetrics.scrollWidth).toBeLessThanOrEqual(titleMetrics.clientWidth);
    expect(titleMetrics.height).toBeGreaterThan(40);
    expect(descriptionMetrics.scrollWidth).toBeLessThanOrEqual(descriptionMetrics.clientWidth);
    expect(descriptionMetrics.height).toBeGreaterThan(100);
    const bodyWidth = await body.evaluate((element) => ({
      clientWidth: element.clientWidth,
      scrollWidth: element.scrollWidth,
    }));
    expect(bodyWidth.scrollWidth).toBeLessThanOrEqual(bodyWidth.clientWidth);

    const advancedActions = testPage.getByTestId("office-task-advanced-actions");
    await expect(advancedActions).toBeVisible();
    expect((await advancedActions.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    await advancedActions.tap();
    await expect(testPage.getByRole("menuitem", { name: "Advanced" })).toBeVisible();
    await expect(testPage.getByRole("menuitem", { name: /open in advanced view/i })).toBeVisible();
    await testPage.keyboard.press("Escape");

    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    const contentBox = await body.boundingBox();
    expect(contentBox).not.toBeNull();
    expect(contentBox!.width).toBeGreaterThan(viewportWidth * 0.8);
    expect(contentBox!.x).toBeGreaterThanOrEqual(0);
    expect(contentBox!.x + contentBox!.width).toBeLessThanOrEqual(viewportWidth);
    await expect(
      testPage.locator('[data-testid="child-issues-list"], [data-testid="subtask-stepper"]'),
    ).toHaveCount(1);
    const documentWidth = await testPage.evaluate(() => ({
      client: document.documentElement.clientWidth,
      scroll: document.documentElement.scrollWidth,
    }));
    expect(documentWidth.scroll).toBeLessThanOrEqual(documentWidth.client);

    await propertiesTrigger.tap();
    const propertiesSheet = testPage.getByTestId("office-task-properties-sheet");
    await expect(propertiesSheet).toBeVisible();

    const priorityTrigger = propertiesSheet.getByTestId("priority-picker-trigger");
    await expect(priorityTrigger).toBeVisible();
    expect((await priorityTrigger.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    await priorityTrigger.tap();
    const highOption = propertiesSheet.getByTestId("priority-picker-option-high");
    await expect(highOption).toBeVisible();
    await waitForFiniteAnimations(propertiesSheet);
    expect((await highOption.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    const priorityUpdate = waitForHttp(
      testPage,
      "PATCH",
      new RegExp(`/api/v1/office/tasks/${task.id}$`),
    );
    await highOption.tap();
    expect((await priorityUpdate).ok()).toBeTruthy();
    await expect(priorityTrigger).toContainText(/High/i);

    const closeProperties = propertiesSheet.getByRole("button", { name: "Close", exact: true });
    expect((await closeProperties.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    await closeProperties.tap();
    await expect(propertiesSheet).toBeHidden();
    await expect(propertiesTrigger).toBeFocused();
    await expect(title).toBeVisible();

    await testPage.setViewportSize({ width: 768, height: 1180 });
    await expect(propertiesTrigger).toBeVisible();
    await expect(body.getByRole("button", { name: "Attach files" })).toBeInViewport({ ratio: 1 });
    await testPage.reload();
    await expect(testPage.getByTestId("office-task-title")).toHaveText(taskTitle);
    await propertiesTrigger.tap();
    await expect(priorityTrigger).toContainText(/High/i);
  });

  test("shows the pending approval summary while phone Properties is closed (AC-OFFICE-TASK-WORKSPACE-001.2)", async ({
    testPage,
    apiClient,
    officeApi,
    officeSeed,
  }) => {
    const approver = (await officeApi.createAgent(officeSeed.workspaceId, {
      name: "Mobile Review Approver",
      role: "worker",
    })) as Record<string, unknown>;
    expect(approver.id).toBeTruthy();
    const task = await apiClient.createTask(officeSeed.workspaceId, "Mobile Review Summary", {
      workflow_id: officeSeed.workflowId,
    });
    const attached = await apiClient.rawRequest(
      "POST",
      `/api/v1/office/tasks/${task.id}/approvers`,
      {
        agent_profile_id: approver.id as string,
      },
    );
    expect(attached.ok).toBe(true);
    const reviewStatus = await apiClient.rawRequest("PATCH", `/api/v1/office/tasks/${task.id}`, {
      status: "in_review",
    });
    expect(reviewStatus.ok).toBe(true);

    await testPage.goto(`/office/tasks/${task.id}`);
    const body = testPage.getByTestId("office-task-body-content");
    const title = body.getByTestId("office-task-title");
    const statusSummary = body.getByTestId("office-task-status-summary");
    await expect(statusSummary).toBeVisible({ timeout: 10_000 });
    await expect(statusSummary).toContainText(/In Review/i);
    const titleBox = await title.boundingBox();
    const statusSummaryBox = await statusSummary.boundingBox();
    expect(titleBox).not.toBeNull();
    expect(statusSummaryBox).not.toBeNull();
    expect(statusSummaryBox!.y).toBeGreaterThanOrEqual(titleBox!.y + titleBox!.height);
    const summary = statusSummary.getByTestId("pending-approval-badge");
    await expect(summary).toBeVisible({ timeout: 10_000 });
    await expect(summary).toContainText(/awaiting approval/i);
    const sheet = testPage.getByTestId("office-task-properties-sheet");
    await expect(sheet).toBeHidden();
    const propertiesTrigger = statusSummary.getByTestId("office-task-properties-trigger");
    const [propertiesBox, badgeBox] = await Promise.all([
      propertiesTrigger.boundingBox(),
      summary.boundingBox(),
    ]);
    expect(propertiesBox).not.toBeNull();
    expect(badgeBox).not.toBeNull();
    expect(propertiesBox!.height).toBeGreaterThanOrEqual(44);
    expect(propertiesBox!.y + propertiesBox!.height).toBeLessThanOrEqual(badgeBox!.y);
    await propertiesTrigger.tap();
    const sheetBox = await sheet.boundingBox();
    expect(sheetBox).not.toBeNull();
    const pickerBox = await sheet.getByTestId("status-picker-trigger").boundingBox();
    expect(pickerBox).not.toBeNull();
    expect(pickerBox!.x + pickerBox!.width).toBeLessThanOrEqual(sheetBox!.x + sheetBox!.width);
  });
});
