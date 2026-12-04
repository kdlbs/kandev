import { execFile } from "node:child_process";
import path from "node:path";
import { promisify } from "node:util";
import { test, expect } from "../../fixtures/office-fixture";

const runFile = promisify(execFile);

test("the signed CLI renames and reparents a card atomically", async ({
  apiClient,
  officeApi,
  testPage,
  officeSeed,
  backend,
}) => {
  const agent = await officeApi.createAgent(officeSeed.workspaceId, {
    name: "Task editor",
    role: "worker",
  });
  const agentId = String(agent.id);
  await officeApi.updateAgent(agentId, {
    permissions: JSON.stringify({
      can_update_tasks: true,
    }),
  });
  const makeCard = (title: string) =>
    apiClient.createTask(officeSeed.workspaceId, title, { workflow_id: officeSeed.workflowId });
  const card = await makeCard("Original");
  const parent = await makeCard("Release milestone for CLI edit");
  await officeApi.assignTask(card.id, agentId);
  await officeApi.assignTask(parent.id, agentId);
  await apiClient.updateTaskState(card.id, "IN_PROGRESS");
  await apiClient.updateTaskState(parent.id, "IN_PROGRESS");
  const run = await apiClient.seedRun({
    agentProfileId: agentId,
    status: "claimed",
    reason: "routine_dispatch",
  });
  const { token } = await apiClient.mintRuntimeToken({
    workspaceId: officeSeed.workspaceId,
    agentProfileId: agentId,
    runId: run.run_id,
    deriveScope: true,
  });
  const [, tokenPayload] = token.split(".");
  const claims = JSON.parse(Buffer.from(tokenPayload, "base64url").toString("utf8")) as {
    capabilities: string;
  };
  const scope = JSON.parse(claims.capabilities) as {
    allowed_task_ids: string[];
    task_scope_source: string;
  };
  expect(scope.task_scope_source).toBe("runner_set");
  expect(scope.allowed_task_ids).toEqual(expect.arrayContaining([card.id, parent.id]));
  const bin = path.resolve(
    __dirname,
    "../../../../../apps/backend/bin",
    process.platform === "win32" ? "agentctl.exe" : "agentctl",
  );
  const cmd = (...args: string[]) =>
    runFile(bin, ["kandev", "task", "update", ...args], {
      env: {
        ...process.env,
        KANDEV_API_URL: backend.baseUrl,
        KANDEV_API_KEY: token,
        KANDEV_TASK_ID: card.id,
        KANDEV_RUN_ID: run.run_id,
      },
      windowsHide: true,
    });
  const read = async () => (await officeApi.getTask(card.id)).task as Record<string, unknown>;
  await testPage.goto("/office/tasks");
  await expect(testPage.getByText("Original", { exact: true })).toBeVisible();
  const parentRow = testPage.getByRole("button", { name: /Release milestone for CLI edit/ });
  await expect(parentRow).toBeVisible();
  await cmd("--title", "First playable", "--parent", parent.id);
  const expected = { title: "First playable", parentId: parent.id };
  expect(await read()).toMatchObject(expected);
  await expect(cmd("--title", "Invalid move", "--parent", card.id)).rejects.toThrow();
  expect(await read()).toMatchObject(expected);
  const child = testPage.getByText(expected.title, { exact: true });
  await expect(child).toBeVisible();
  await parentRow.getByRole("button", { name: "Collapse" }).click();
  await expect(child).toBeHidden();
  await cmd("--parent", "");
  expect((await read()).parentId ?? "").toBe("");
  expect((await read()).title).toBe(expected.title);
  await expect(child).toBeVisible();
  await expect(parentRow.getByRole("button", { name: /Collapse|Expand/ })).toHaveCount(0);
  await testPage.goto(`/office/tasks/${card.id}`);
  await expect(testPage.getByText(expected.title, { exact: true }).first()).toBeVisible();
});

test("a saved task update permission controls a scoped run and survives reload", async ({
  testPage,
  apiClient,
  officeApi,
  backend,
  officeSeed,
}) => {
  const currentParent = await apiClient.createTask(officeSeed.workspaceId, "Current parent", {
    workflow_id: officeSeed.workflowId,
  });
  const outsideParent = await apiClient.createTask(officeSeed.workspaceId, "Out of scope parent", {
    workflow_id: officeSeed.workflowId,
  });
  const task = await apiClient.createTask(officeSeed.workspaceId, "Before update", {
    workflow_id: officeSeed.workflowId,
    parent_id: currentParent.id,
  });
  const { token } = await apiClient.mintRuntimeToken({
    workspaceId: officeSeed.workspaceId,
    agentProfileId: officeSeed.agentId,
    runId: "permission-round-trip",
    taskId: task.id,
  });
  const edit = () =>
    fetch(`${backend.baseUrl}/api/v1/office/runtime/tasks/${task.id}`, {
      method: "PATCH",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: JSON.stringify({ title: "Updated from the run" }),
    });
  const path = `/office/agents/${officeSeed.agentId}/permissions`;
  await testPage.goto(path);
  const control = testPage.getByRole("combobox", { name: "Update tasks" });
  await expect(control).toHaveText("Status only");
  const save = async (value: string) => {
    await control.click();
    await testPage.getByRole("option", { name: value, exact: true }).click();
    const button = testPage.getByRole("button", { name: "Save Permissions" });
    await button.click();
    await expect(button).toBeHidden();
  };
  try {
    expect((await edit()).status).toBe(403);
    await save("Status and properties");
    const move = await fetch(`${backend.baseUrl}/api/v1/office/runtime/tasks/${task.id}`, {
      method: "PATCH",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: JSON.stringify({ parent: outsideParent.id }),
    });
    expect(move.status).toBe(403);
    const result = await edit();
    expect(result.status, await result.text()).toBe(200);
    const detach = await fetch(`${backend.baseUrl}/api/v1/office/runtime/tasks/${task.id}`, {
      method: "PATCH",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: JSON.stringify({ parent: "" }),
    });
    expect(detach.status).toBe(200);
    expect(
      ((await officeApi.getTask(task.id)).task as Record<string, unknown>).parentId ?? "",
    ).toBe("");
    await testPage.goto(`/office/tasks/${task.id}`);
    await expect(testPage.getByText("Updated from the run", { exact: true }).first()).toBeVisible();
    await testPage.goto(path);
    await expect(control).toHaveText("Status and properties");
    await save("Off");
    const dashboard = await fetch(`${backend.baseUrl}/api/v1/office/tasks/${task.id}`, {
      method: "PATCH",
      headers: { Authorization: `Bearer ${token}`, "Content-Type": "application/json" },
      body: JSON.stringify({ status: "in_review" }),
    });
    expect(dashboard.status).toBe(403);
    expect((await edit()).status).toBe(403);
    expect((await apiClient.runtimeUpdateTaskStatus(token, task.id, "in_review")).status).toBe(403);
  } finally {
    await testPage.goto(path);
    if ((await control.textContent()) !== "Status only") await save("Status only");
  }
  expect((await edit()).status).toBe(403);
  expect((await apiClient.runtimeUpdateTaskStatus(token, task.id, "in_review")).status).toBe(200);
});
