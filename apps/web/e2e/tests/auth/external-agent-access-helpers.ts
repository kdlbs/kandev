import { expect, type APIRequestContext, type BrowserContext, type Page } from "@playwright/test";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import {
  assertSavedLifetime,
  captureTokenSurface,
  formattedLocalExpiry,
  type SavedTokenRecord,
} from "./token-expiration-helpers";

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
  capture?: PrAssetCapture,
) {
  const prefix = touch ? "phone" : "desktop";
  const activate = async (testId: string) => {
    const target = page.getByTestId(testId);
    if (touch) await target.tap();
    else await target.click();
  };
  const activateSelect = async (testId: string) => {
    // Radix Select handles mouse activation consistently; tapping the trigger
    // can leave the touch pointer state open and block the next selection.
    await page.getByTestId(testId).click();
    await expect(page.getByRole("listbox")).toBeVisible();
  };
  const chooseOption = async (name: string) => {
    await page.getByRole("option", { name, exact: true }).click();
    await expect(page.getByRole("listbox")).toBeHidden();
  };
  await page.goto("/settings/account/tokens");
  await expect(page.getByTestId("api-tokens-card")).toBeVisible();
  await activate("api-tokens-create");
  if (touch) {
    await expect(page.locator('[data-slot="drawer-content"]')).toBeVisible();
  }
  await expect(page.getByTestId("api-tokens-expiration")).toContainText("No expiration");
  await expect(page.getByTestId("api-tokens-expiration-summary")).toHaveText(
    "Valid until revoked.",
  );
  await activateSelect("api-tokens-type");
  await chooseOption("External agent");
  await expect(page.getByTestId("api-tokens-expiration")).toContainText("30 days");
  await expect(page.getByTestId("api-tokens-expiration-summary")).toContainText("Estimated expiry");
  await captureTokenSurface(
    page,
    capture,
    `${prefix}-agent-default`,
    "External agent default lifetime",
  );
  await page.getByTestId("api-tokens-name").fill("Dot");
  await activateSelect("api-tokens-expiration");
  await chooseOption("7 days");
  await expect(page.getByTestId("api-tokens-expiration")).toContainText("7 days");
  await expect(page.getByTestId("api-tokens-expiration-summary")).toContainText("Estimated expiry");
  await captureTokenSurface(page, capture, `${prefix}-preset`, "Selected 7-day lifetime");
  const workspaceSelection = page.getByTestId("api-tokens-workspace-selection");
  const workspaceCheckboxes = workspaceSelection.getByRole("checkbox");
  let matchedWorkspace = false;
  for (let index = 0; index < (await workspaceCheckboxes.count()); index += 1) {
    const checkbox = workspaceCheckboxes.nth(index);
    const workspaceName = await checkbox.getAttribute("aria-label");
    const selected = (await checkbox.getAttribute("aria-checked")) === "true";
    const shouldSelect = workspaceName === fixture.workspaceName;
    matchedWorkspace ||= shouldSelect;
    if (selected === shouldSelect) continue;
    if (touch) await checkbox.tap();
    else await checkbox.click();
    await expect(checkbox).toHaveAttribute("aria-checked", String(shouldSelect));
  }
  expect(matchedWorkspace, "the fixture workspace is listed in account access").toBe(true);
  await activateSelect("api-tokens-access");
  await chooseOption("Submit tasks");
  await expect(page.getByTestId("api-tokens-automation-notice")).toBeVisible();
  const mintResponse = page.waitForResponse(
    (response) =>
      response.url().includes("/api/v1/auth/external-agent-tokens") &&
      response.request().method() === "POST" &&
      response.status() === 201,
  );
  await activate("api-tokens-mint-submit");
  const body = (await (await mintResponse).json()) as {
    record: SavedTokenRecord;
  };
  assertSavedLifetime(body.record, 168);
  const expiresAt = body.record.expires_at as string;
  const expectedExpiry = await formattedLocalExpiry(page, expiresAt);
  const resultExpiry = page.getByTestId("api-tokens-result-expiration");
  await expect(resultExpiry).toContainText("Expires");
  await expect(resultExpiry).toContainText(expectedExpiry);
  const tokenField = page.getByTestId("api-tokens-raw-value");
  await expect(tokenField).toBeVisible();
  if (touch) {
    await expect(page.getByRole("button", { name: "Copy token" })).toBeVisible();
  }
  return { token: await tokenField.inputValue(), expiresAt };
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
