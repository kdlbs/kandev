import { expect, type APIRequestContext, type BrowserContext, type Page } from "@playwright/test";

export type ExternalAgentFixture = {
  workspaceID: string;
  workspaceName: string;
  workflowID: string;
};

export async function createExternalAgentWorkspace(
  context: BrowserContext,
  baseUrl: string,
): Promise<ExternalAgentFixture> {
  const workspaceName = `External agents ${Date.now()}`;
  const created = await context.request.post(`${baseUrl}/api/v1/workspaces`, {
    data: { name: workspaceName },
  });
  expect(created.ok(), await created.text()).toBeTruthy();
  const workspace = (await created.json()) as { id: string };
  const workflows = await context.request.get(
    `${baseUrl}/api/v1/workspaces/${workspace.id}/workflows`,
  );
  expect(workflows.ok(), await workflows.text()).toBeTruthy();
  const payload = (await workflows.json()) as { workflows: Array<{ id: string }> };
  const workflowID = payload.workflows[0]?.id;
  expect(workflowID, "the bootstrapped workspace must expose a workflow").toBeTruthy();
  return { workspaceID: workspace.id, workspaceName, workflowID };
}

export async function mintExternalTokenInUI(
  page: Page,
  fixture: ExternalAgentFixture,
  touch: boolean,
) {
  const activate = async (testId: string) => {
    const target = page.getByTestId(testId);
    if (touch) await target.tap();
    else await target.click();
  };
  await page.goto("/settings/account/tokens");
  await expect(page.getByTestId("api-tokens-card")).toBeVisible();
  await activate("api-tokens-create");
  if (touch) {
    await expect(page.locator('[data-slot="drawer-content"]')).toBeVisible();
  }
  await activate("api-tokens-type");
  await page.getByRole("option", { name: "External agent" }).click();
  await page.getByTestId("api-tokens-name").fill("Dot");
  await activate("api-tokens-workspace");
  await page.getByRole("option", { name: fixture.workspaceName }).click();
  await activate("api-tokens-access");
  await page.getByRole("option", { name: "Submit tasks", exact: true }).click();
  await expect(page.getByTestId("api-tokens-automation-notice")).toBeVisible();
  await activate("api-tokens-mint-submit");
  const tokenField = page.getByTestId("api-tokens-raw-value");
  await expect(tokenField).toBeVisible();
  if (touch) {
    await expect(page.getByRole("button", { name: "Copy token" })).toBeVisible();
  }
  return tokenField.inputValue();
}

export async function createExternalTask(
  request: APIRequestContext,
  baseUrl: string,
  token: string,
  fixture: ExternalAgentFixture,
  externalID: string,
) {
  return request.post(`${baseUrl}/api/v1/external/workspaces/${fixture.workspaceID}/tasks`, {
    headers: { Authorization: `Bearer ${token}` },
    data: {
      external_id: externalID,
      title: "External agent task",
      workflow_id: fixture.workflowID,
      priority: "medium",
    },
  });
}
