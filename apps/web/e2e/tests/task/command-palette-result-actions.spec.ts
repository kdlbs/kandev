import { test, expect } from "../../fixtures/test-base";
import { seedMoveOverrideFixture } from "../workflow/workflow-step-move-overrides-helpers";
import { SessionPage } from "../../pages/session-page";

// @covers AC-TASKS-PALETTE-ACTIONS-001.1 through 001.8
test("searches actions on a different result and preserves the open task", async ({
  testPage: page,
  apiClient,
  seedData,
}) => {
  const options = { workflow_id: seedData.workflowId, workflow_step_id: seedData.startStepId };
  const a = await apiClient.seedTask(seedData.workspaceId, "Parser source", options);
  const b = await apiClient.seedTask(seedData.workspaceId, "Parser target", options);
  const before = await apiClient.getTask(a.task_id);
  await page.goto(`/t/${a.task_id}`);
  await new SessionPage(page).waitForLoad();
  await page.keyboard.press("Control+k");
  const input = page.getByRole("combobox");
  await input.fill("Parser");
  await page.keyboard.press("Tab");
  const row = page
    .getByTestId("command-panel-task-results")
    .getByRole("option")
    .filter({ hasText: "Parser target" });
  await expect(row).toBeVisible();
  await row.click({ button: "right" });
  await page.keyboard.type("prio");
  await expect(page.locator('[data-slot="command-input"]:focus')).toHaveValue("prio");
  const menu = page.getByTestId("palette-task-actions");
  await expect(menu).toContainText("Parser target");
  const search = menu.getByRole("combobox");
  await expect(search).toBeFocused();
  await expect(menu.getByText("Priority", { exact: true })).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(menu.getByText("High", { exact: true })).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("nested.png"), animations: "disabled" });
  await page.keyboard.type("zzzz");
  await expect(menu.getByRole("option")).toHaveCount(0);
  await page.screenshot({ path: test.info().outputPath("empty.png"), animations: "disabled" });
  await page.keyboard.press("Enter");
  await expect(search).toHaveValue("zzzz");
  await search.clear();
  await menu.getByRole("button", { name: "Back" }).click();
  await expect(search).toHaveValue("prio");
  await page.keyboard.press("Enter");
  await expect(menu.getByText("High", { exact: true })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(search).toHaveValue("prio");
  await page.keyboard.press("Escape");
  await expect(input).toHaveValue("Parser");
  await page.screenshot({ path: test.info().outputPath("restored.png"), animations: "disabled" });
  await expect(input).toBeFocused();
  await expect(row).toHaveAttribute("aria-selected", "true");
  await page.getByTestId("palette-task-actions-trigger").click();
  await expect(search).toBeFocused();
  await expect(menu.getByRole("option", { name: "Duplicate" })).toHaveAttribute(
    "aria-disabled",
    "true",
  );
  await expect(menu).toHaveCSS("opacity", "1");
  const list = menu.getByRole("listbox");
  await page.screenshot({ path: test.info().outputPath("menu.png"), animations: "disabled" });
  expect((await search.boundingBox())!.y).toBeLessThan((await list.boundingBox())!.y);
  await menu.getByText("Priority", { exact: true }).click();
  await menu.getByText("High", { exact: true }).click();
  await expect(menu).toBeHidden();
  await expect.poll(async () => (await apiClient.getTask(b.task_id)).priority).toBe("high");
  await expect(page).toHaveURL(new RegExp(`/t/${a.task_id}$`));
  expect((await apiClient.getTask(a.task_id)).priority).toBe(before.priority);
  await page.reload();
  await new SessionPage(page).waitForLoad();
  await page.keyboard.press("Control+k");
  await input.fill("Parser target");
  const preview = page
    .getByTestId("command-panel-task-preview")
    .getByRole("option")
    .filter({ hasText: "Parser target" });
  await preview.click({ button: "right" });
  await menu.getByText("Delete", { exact: true }).click();
  const confirm = page.getByRole("alertdialog");
  await expect(confirm).toContainText("Parser target");
  await page.screenshot({ path: test.info().outputPath("delete.png"), animations: "disabled" });
  await confirm.getByRole("button", { name: "Cancel", exact: true }).click();
  expect((await apiClient.getTask(b.task_id)).title).toBe("Parser target");
  await expect(page).toHaveURL(new RegExp(`/t/${a.task_id}$`));
  await page.keyboard.press("Control+k");
  await input.fill("Parser target");
  await preview.click({ button: "right" });
  await menu.getByText("Delete", { exact: true }).click();
  await expect(confirm).toContainText("Parser target");
  const deletion = page.waitForResponse(
    (response) =>
      response.request().method() === "DELETE" &&
      new URL(response.url()).pathname === "/api/v1/tasks/" + b.task_id,
  );
  await confirm.getByRole("button", { name: "Delete", exact: true }).click();
  expect((await deletion).ok()).toBe(true);
  await expect(page).toHaveURL(new RegExp(`/t/${a.task_id}$`));
  expect((await apiClient.getTask(a.task_id)).title).toBe("Parser source");
});

// @covers AC-TASKS-PALETTE-ACTIONS-002.1
test("opens Actions with the repeated chord and exits from a nested level", async ({
  testPage: page,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.seedTask(seedData.workspaceId, "Shortcut result", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await page.goto("/");
  await page.keyboard.press("Control+k");
  const input = page.getByRole("combobox");
  await input.fill("Shortcut result");
  await page.keyboard.press("Tab");
  const trigger = page.getByTestId("palette-task-actions-trigger");
  await expect(trigger).toContainText("K");
  const scopedInput = page.locator("[data-palette-actions-scope] [role=combobox]:focus");
  await expect(scopedInput).toHaveValue("Shortcut result");
  await input.evaluate((element) => {
    const event = new KeyboardEvent("keydown", {
      key: "k",
      ctrlKey: true,
      bubbles: true,
      cancelable: true,
    });
    event.preventDefault();
    element.dispatchEvent(event);
  });
  await expect(input).toBeFocused();
  for (const flags of [{ repeat: true }, { isComposing: true }, { keyCode: 229 }]) {
    await input.dispatchEvent("keydown", { key: "k", ctrlKey: true, ...flags });
    await expect(input).toBeFocused();
    await expect(page.getByTestId("palette-task-actions")).toBeHidden();
  }
  await page.keyboard.press("Control+k");
  const menu = page.getByTestId("palette-task-actions");
  const filter = menu.getByRole("combobox");
  await expect(filter).toBeFocused();
  await expect(scopedInput).toHaveValue("");
  await expect(menu).toHaveCSS("opacity", "1");
  const y = (await filter.boundingBox())!.y;
  await page.keyboard.type("prio");
  await expect(menu.getByText("Priority", { exact: true })).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(menu.getByText("High", { exact: true })).toBeVisible();
  await page.keyboard.press("ArrowDown");
  await expect(menu.getByRole("option", { name: "High" })).toHaveAttribute("aria-selected", "true");
  expect((await filter.boundingBox())!.y).toBeCloseTo(y, 0);
  await page.screenshot({ path: test.info().outputPath("keyboard.png"), animations: "disabled" });
  await page.keyboard.press("Control+k");
  await expect(input).toHaveValue("Shortcut result");
  await expect(input).toBeFocused();
  await page.keyboard.press("Control+k");
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(new RegExp("/t/" + task.task_id + "$"));
});

// @covers AC-TASKS-PALETTE-ACTIONS-001.8
test("keeps the filter in view on a short screen and closes Actions on phone layout", async ({
  testPage: page,
  apiClient,
  seedData,
}) => {
  await apiClient.seedTask(
    seedData.workspaceId,
    "Compact target with a long title that needs to truncate safely",
    { workflow_id: seedData.workflowId, workflow_step_id: seedData.startStepId },
  );
  await page.goto("/");
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox").fill("Compact target");
  await page.keyboard.press("Tab");
  const trigger = page.getByTestId("palette-task-actions-trigger");
  await trigger.click();
  const menu = page.getByTestId("palette-task-actions");
  await expect(menu.getByText("Delete", { exact: true })).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("long.png"), animations: "disabled" });
  await page.setViewportSize({ width: 768, height: 520 });
  await menu.getByText("Delete", { exact: true }).scrollIntoViewIfNeeded();
  await expect(menu.getByText("Delete", { exact: true })).toBeInViewport();
  await expect(menu.getByRole("combobox")).toBeInViewport();
  await page.screenshot({ path: test.info().outputPath("compact.png"), animations: "disabled" });
  const filter = menu.getByRole("combobox");
  await filter.fill("e");
  const list = menu.getByRole("listbox");
  const branch = menu.getByText("Move to", { exact: true });
  await branch.scrollIntoViewIfNeeded();
  await branch.hover();
  const offset = await list.evaluate((element) => element.scrollTop);
  expect(offset).toBeGreaterThan(0);
  await branch.click();
  await expect(menu.getByText("Workflow step", { exact: true })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(filter).toHaveValue("e");
  await expect.poll(() => list.evaluate((element) => element.scrollTop)).toBe(offset);
  await page.setViewportSize({ width: 767, height: 520 });
  await expect(menu).toHaveCount(0);
  await expect(trigger).toHaveCount(0);
  await expect(page.getByRole("combobox")).toHaveValue("Compact target");
  await page.screenshot({ path: test.info().outputPath("resized.png"), animations: "disabled" });
  await page.setViewportSize({ width: 1280, height: 800 });
  await expect(trigger).toBeVisible();
  await expect(menu).toHaveCount(0);
});

// @covers AC-TASKS-PALETTE-ACTIONS-001.5, AC-TASKS-PALETTE-ACTIONS-001.6
test("dismisses outside and hands off rename and archive to the same result", async ({
  testPage: page,
  apiClient,
  seedData,
}) => {
  const options = { workflow_id: seedData.workflowId, workflow_step_id: seedData.startStepId };
  const source = await apiClient.seedTask(seedData.workspaceId, "Handoff source", options);
  const target = await apiClient.seedTask(seedData.workspaceId, "Handoff target", options);
  const sourceUrl = "/t/" + source.task_id;
  await page.goto(sourceUrl);
  await new SessionPage(page).waitForLoad();
  const menu = page.getByTestId("palette-task-actions");
  const open = async (title: string) => {
    await page.keyboard.press("Control+k");
    await page.getByRole("combobox").fill(title);
    const row = page
      .getByTestId("command-panel-task-preview")
      .getByRole("option")
      .filter({ hasText: title });
    await row.click({ button: "right" });
    await expect(menu.getByRole("combobox")).toBeFocused();
  };
  await open("Handoff target");
  await expect(menu.getByText("Rename", { exact: true })).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("preview.png"), animations: "disabled" });
  await page.mouse.click(10, 10);
  await expect(menu).toBeHidden();
  await expect(page.getByRole("combobox")).toHaveValue("Handoff target");
  await expect(page.getByRole("combobox")).toBeFocused();
  await page.keyboard.press("Control+k");
  await menu.getByText("Rename", { exact: true }).click();
  const name = page.getByRole("dialog", { name: "Rename task" }).getByRole("textbox");
  await expect(name).toBeFocused();
  await expect(name).toHaveValue("Handoff target");
  await page.screenshot({ path: test.info().outputPath("rename.png"), animations: "disabled" });
  await name.fill("Renamed result");
  await name.press("Enter");
  await expect
    .poll(async () => (await apiClient.getTask(target.task_id)).title)
    .toBe("Renamed result");
  const opener = page.locator("[data-sidebar-toggle]:visible").first();
  await opener.focus();
  await expect(opener).toBeFocused();
  await open("Renamed result");
  await menu.getByText("Archive", { exact: true }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Cancel", exact: true }).click();
  await expect(opener).toBeFocused();
  await open("Renamed result");
  const archiveEndpoint = "**/api/v1/tasks/" + target.task_id + "/archive*";
  await page.route(
    archiveEndpoint,
    (route) => route.fulfill({ status: 400, json: { error: "Rejected archive" } }),
    { times: 1 },
  );
  const failure = page.waitForResponse(archiveEndpoint);
  await menu.getByText("Archive", { exact: true }).click();
  await page
    .getByRole("alertdialog")
    .getByRole("button", { name: "Archive task", exact: true })
    .click();
  expect((await failure).status()).toBe(400);
  expect((await apiClient.getTask(target.task_id)).archived_at).toBeFalsy();
  await expect(page).toHaveURL(new RegExp(sourceUrl + "$"));
  await page.screenshot({
    path: test.info().outputPath("removal-error.png"),
    animations: "disabled",
  });
  await open("Renamed result");
  await menu.getByText("Archive", { exact: true }).click();
  const confirm = page.getByRole("alertdialog");
  await expect(confirm).toContainText("Renamed result");
  await page.screenshot({ path: test.info().outputPath("archive.png"), animations: "disabled" });
  await confirm.getByRole("button", { name: "Archive task", exact: true }).click();
  await expect
    .poll(async () => Boolean((await apiClient.getTask(target.task_id)).archived_at))
    .toBe(true);
  await expect(page).toHaveURL(new RegExp(sourceUrl + "$"));
  expect((await apiClient.getTask(source.task_id)).archived_at).toBeFalsy();
});

// @covers AC-TASKS-PALETTE-ACTIONS-001.7
test("keeps typed action search during lookup and retry, then drops a denied result", async ({
  testPage: page,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.createTask(seedData.workspaceId, "Cold archived target", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.archiveTask(task.id);
  await page.goto("/");
  await page.keyboard.press("Control+k");
  const input = page.getByRole("combobox");
  await input.fill("Cold archived target");
  const result = page
    .getByTestId("command-panel-task-preview")
    .getByRole("option")
    .filter({ hasText: "Cold archived target" });
  await expect(result).toBeVisible();
  const release = Promise.withResolvers<void>();
  let attempts = 0;
  await page.route("**/api/v1/tasks/" + task.id, async (route) => {
    attempts++;
    await release.promise;
    await route.fulfill({
      status: attempts === 1 ? 503 : 403,
      json: { error: "Lookup unavailable" },
    });
  });
  const menu = page.getByTestId("palette-task-actions");
  await result.click({ button: "right" });
  try {
    await page.keyboard.type("delete");
    await expect(menu.getByRole("combobox")).toHaveValue("delete");
    await expect(menu.getByRole("status")).toContainText("Loading");
    await expect(menu.getByRole("option")).toHaveCount(0);
    await page.screenshot({ path: test.info().outputPath("loading.png"), animations: "disabled" });
  } finally {
    release.resolve();
  }
  const retry = menu.getByText("Retry", { exact: true });
  await expect(retry).toBeVisible();
  await page.screenshot({ path: test.info().outputPath("retry.png"), animations: "disabled" });
  await retry.click();
  await expect(menu).toBeHidden();
  await expect(input).toBeFocused();
  await expect(input).toHaveValue("Cold archived target");
  expect(attempts).toBe(2);
  await page.screenshot({
    path: test.info().outputPath("invalidated.png"),
    animations: "disabled",
  });
  expect((await apiClient.getTask(task.id)).title).toBe("Cold archived target");
});

// @covers AC-TASKS-PALETTE-ACTIONS-001.6
test("keeps the result and instructions when a move fails and retries", async ({
  testPage: page,
  apiClient,
  seedData,
}) => {
  const options = { workflow_id: seedData.workflowId, workflow_step_id: seedData.startStepId };
  const source = await apiClient.seedTask(seedData.workspaceId, "Move source", options);
  const target = await seedMoveOverrideFixture(page, apiClient, seedData, "Move result");
  await page.goto("/t/" + source.task_id);
  await new SessionPage(page).waitForLoad();
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox").fill("Move result");
  await page.keyboard.press("Tab");
  await page.getByTestId("palette-task-actions-trigger").click();
  const menu = page.getByTestId("palette-task-actions");
  await menu.getByText("Move to", { exact: true }).click();
  await menu.getByText("Workflow step", { exact: true }).click();
  await menu.getByText("Verify", { exact: true }).click();
  const input = page.getByTestId("workflow-move-instructions");
  await expect(input).toBeFocused();
  await input.fill("Preserve the draft");
  const url = "**/api/v1/tasks/" + target.taskId + "/move";
  await page.route(
    url,
    (route) => route.fulfill({ status: 400, json: { error: "Move rejected" } }),
    { times: 1 },
  );
  const failure = page.waitForResponse(url);
  await input.press("Control+Enter");
  expect((await failure).status()).toBe(400);
  await expect(input).toHaveText("Preserve the draft");
  const submit = page.getByTestId("workflow-move-submit");
  await expect(submit).toBeEnabled();
  await page.screenshot({ path: test.info().outputPath("move-error.png"), animations: "disabled" });
  await submit.click();
  await expect
    .poll(async () => (await apiClient.getTask(target.taskId)).workflow_step_id)
    .toBe(target.targetStepId);
  await expect(page).toHaveURL(new RegExp("/t/" + source.task_id + "$"));
  expect((await apiClient.getTask(source.task_id)).workflow_step_id).toBe(seedData.startStepId);
  await page.screenshot({ path: test.info().outputPath("updated.png"), animations: "disabled" });
});

// @covers AC-TASKS-PALETTE-ACTIONS-002.1
test("routes Meta+K from the Commands preview and runs a result action", async ({
  testPage: page,
  apiClient,
  seedData,
}) => {
  const task = await apiClient.seedTask(seedData.workspaceId, "Meta result", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await page.addInitScript(() =>
    Object.defineProperty(navigator, "platform", { value: "MacIntel" }),
  );
  await page.goto("/");
  await page.keyboard.press("Meta+k");
  await page.getByRole("combobox").fill("Meta result");
  const row = page
    .getByTestId("command-panel-task-preview")
    .getByRole("option")
    .filter({ hasText: "Meta result" });
  await expect(row).toBeVisible();
  for (let i = 0; i < 10 && (await row.getAttribute("aria-selected")) !== "true"; i++) {
    await page.keyboard.press("ArrowDown");
  }
  await expect(row).toHaveAttribute("aria-selected", "true");
  await expect(page.getByTestId("palette-task-actions-trigger")).toContainText("⌘");
  await page.keyboard.press("Meta+k");
  const menu = page.getByTestId("palette-task-actions");
  await expect(menu.getByRole("combobox")).toBeFocused();
  await page.keyboard.type("prio");
  await expect(menu.getByText("Priority", { exact: true })).toBeVisible();
  await page.keyboard.press("Enter");
  await page.keyboard.type("high");
  await expect(menu.getByText("High", { exact: true })).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(menu).toBeHidden();
  await expect.poll(async () => (await apiClient.getTask(task.task_id)).priority).toBe("high");
});

// @covers AC-TASKS-PALETTE-ACTIONS-001.3
test("nests a result in a workflow whose board has not been opened", async ({
  testPage: page,
  apiClient,
  seedData,
}) => {
  const workspace = seedData.workspaceId;
  const source = await apiClient.seedTask(workspace, "Launch checklist", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  const workflow = await apiClient.createWorkflow(workspace, "Checkout", "simple");
  const { steps } = await apiClient.listWorkflowSteps(workflow.id);
  const options = { workflow_id: workflow.id, workflow_step_id: steps[0].id };
  const parent = await apiClient.seedTask(workspace, "Receipt summary", options);
  const child = await apiClient.seedTask(workspace, "Receipt formatting", options);
  await page.goto("/t/" + source.task_id);
  await new SessionPage(page).waitForLoad();
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox").fill("Receipt formatting");
  await page.keyboard.press("Tab");
  await page.getByTestId("palette-task-actions-trigger").click();
  const menu = page.getByTestId("palette-task-actions");
  await menu.getByText("Nest under", { exact: true }).click();
  const choice = menu.getByRole("option", { name: "Receipt summary" });
  await expect(choice).toBeVisible();
  await expect(menu.getByRole("option", { name: "Launch checklist" })).toHaveCount(0);
  await choice.click();
  await expect
    .poll(async () => (await apiClient.getTask(child.task_id)).parent_id)
    .toBe(parent.task_id);
  await expect(page).toHaveURL(new RegExp("/t/" + source.task_id + "$"));
});
