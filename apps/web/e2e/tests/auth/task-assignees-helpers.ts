import fs from "node:fs";
import path from "node:path";
import {
  devices,
  expect,
  type APIRequestContext,
  type Browser,
  type BrowserContext,
  type Locator,
  type Page,
  type Response,
} from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { createAccount, login, setupAdmin, type Credentials } from "../../helpers/auth";
import { waitForFiniteAnimations } from "../../helpers/animations";
import type { WsWatcher } from "../../helpers/causal-waits";

export const TASK_ASSIGNEE_PASSWORD = "task-assignee-pass-123";
export const OWNER: Credentials = {
  email: "ana.assignees@e2e.dev",
  password: TASK_ASSIGNEE_PASSWORD,
  displayName: "Ana Ferreira",
};
export const PEER: Credentials = {
  email: "bruno.assignees@e2e.dev",
  password: TASK_ASSIGNEE_PASSWORD,
  displayName: "Bruno Costa",
};
export const UNRELATED: Credentials = {
  email: "carla.assignees@e2e.dev",
  password: TASK_ASSIGNEE_PASSWORD,
  displayName: "Carla Nunes",
};

export type AssigneeIds = {
  ownerId: string;
  peerId: string;
  unrelatedId: string;
};

export async function createSignedInContext(
  browser: Browser,
  backend: BackendContext,
  options: {
    mobile?: boolean;
    viewport?: { width: number; height: number };
    hasTouch?: boolean;
  } = {},
): Promise<BrowserContext> {
  const context = await browser.newContext({
    ...(options.mobile ? devices["Pixel 5"] : {}),
    ...(options.viewport ? { viewport: options.viewport } : {}),
    ...(options.hasTouch === undefined ? {} : { hasTouch: options.hasTouch }),
    baseURL: backend.frontendUrl,
  });
  await context.addInitScript(() => {
    window.localStorage.setItem("kandev.onboarding.completed", "true");
  });
  return context;
}

export async function signInOwner(context: BrowserContext, backend: BackendContext): Promise<void> {
  await login(context, backend.baseUrl, OWNER);
}

export async function seedAccounts(
  admin: BrowserContext,
  backend: BackendContext,
): Promise<AssigneeIds> {
  await setupAdmin(admin, backend.baseUrl, OWNER);
  await login(admin, backend.baseUrl, OWNER);
  const ownerId = await currentUserId(admin, backend);
  const peerId = await createAccount(admin, backend.baseUrl, PEER);
  const unrelatedId = await createAccount(admin, backend.baseUrl, UNRELATED);
  return { ownerId, peerId, unrelatedId };
}

async function currentUserId(context: BrowserContext, backend: BackendContext): Promise<string> {
  const res = await context.request.get(`${backend.baseUrl}/api/v1/auth/me`);
  expect(res.ok(), await res.text()).toBeTruthy();
  const body = (await res.json()) as { user?: { id?: string }; id?: string };
  const id = body.user?.id ?? body.id;
  expect(id, "auth/me must return the signed-in user id").toBeTruthy();
  return id as string;
}

export async function createWorkspace(
  request: APIRequestContext,
  baseUrl: string,
  name: string,
): Promise<string> {
  const res = await request.post(`${baseUrl}/api/v1/workspaces`, { data: { name } });
  expect(res.ok(), await res.text()).toBeTruthy();
  const body = (await res.json()) as { id?: string; workspace?: { id?: string } };
  const id = body.id ?? body.workspace?.id;
  expect(id, "created workspace response must carry an id").toBeTruthy();
  return id as string;
}

export async function createTaskInWorkspace(
  request: APIRequestContext,
  baseUrl: string,
  workspaceId: string,
  title: string,
): Promise<string> {
  const flowsRes = await request.get(`${baseUrl}/api/v1/workspaces/${workspaceId}/workflows`);
  expect(flowsRes.ok(), await flowsRes.text()).toBeTruthy();
  const flowsBody = (await flowsRes.json()) as
    | { workflows?: Array<{ id: string }> }
    | Array<{ id: string }>;
  const workflows = Array.isArray(flowsBody) ? flowsBody : (flowsBody.workflows ?? []);
  const workflowId = workflows[0]?.id;
  expect(workflowId, "a workspace must have a workflow").toBeTruthy();
  const res = await request.post(`${baseUrl}/api/v1/tasks`, {
    data: { workspace_id: workspaceId, workflow_id: workflowId, title, start_agent: false },
  });
  expect(res.ok(), await res.text()).toBeTruthy();
  const body = (await res.json()) as { id?: string; task?: { id?: string } };
  const id = body.id ?? body.task?.id;
  expect(id, "created task response must carry an id").toBeTruthy();
  return id as string;
}

export async function addWorkspaceMember(
  request: APIRequestContext,
  baseUrl: string,
  workspaceId: string,
  userId: string,
  role = "collaborator",
): Promise<void> {
  const res = await request.put(`${baseUrl}/api/v1/workspaces/${workspaceId}/members/${userId}`, {
    data: { role },
  });
  expect(res.ok(), await res.text()).toBeTruthy();
}

export async function removeWorkspaceMember(
  request: APIRequestContext,
  baseUrl: string,
  workspaceId: string,
  userId: string,
): Promise<void> {
  const res = await request.delete(`${baseUrl}/api/v1/workspaces/${workspaceId}/members/${userId}`);
  expect(res.ok(), await res.text()).toBeTruthy();
}

export async function setTaskAssignee(
  request: APIRequestContext,
  baseUrl: string,
  taskId: string,
  userId: string,
): Promise<void> {
  const res = await request.patch(`${baseUrl}/api/v1/tasks/${taskId}`, {
    data: { assignee_user_id: userId },
  });
  expect(res.ok(), await res.text()).toBeTruthy();
}

export async function taskAssigneeId(
  request: APIRequestContext,
  baseUrl: string,
  taskId: string,
): Promise<string> {
  const res = await request.get(`${baseUrl}/api/v1/tasks/${taskId}`);
  expect(res.ok(), await res.text()).toBeTruthy();
  const body = (await res.json()) as {
    assignee_user_id?: string;
    task?: { assignee_user_id?: string };
  };
  return body.assignee_user_id ?? body.task?.assignee_user_id ?? "";
}

export function rosterPath(workspaceId: string): RegExp {
  return new RegExp(`^/api/v1/workspaces/${workspaceId}/task-assignees$`);
}

export function waitForAssigneeUpdate(ws: WsWatcher, taskId: string, userId: string) {
  return ws.waitForEvent("task.updated", {
    where: (payload) => payload.task_id === taskId && payload.assignee_user_id === userId,
  });
}

export async function waitForRoster(
  page: Page,
  workspaceId: string,
): Promise<{ ids: string[]; response: Response }> {
  const path = rosterPath(workspaceId);
  const response = await page.waitForResponse(
    (candidate) =>
      candidate.request().method() === "GET" &&
      path.test(new URL(candidate.url()).pathname) &&
      candidate.ok(),
  );
  const body = (await response.json()) as {
    users?: Array<{ id: string; display_name?: string }>;
    total?: number;
  };
  return { ids: (body.users ?? []).map((user) => user.id), response };
}

export async function openTaskPage(page: Page, taskId: string, title: string): Promise<void> {
  await page.goto(`/t/${taskId}`);
  await expect(page.getByTestId("task-topbar-title")).toHaveText(title);
}

export async function openOfficeTaskPage(page: Page, taskId: string, title: string): Promise<void> {
  await page.goto(`/office/tasks/${taskId}`);
  await expect(page.getByRole("heading", { name: title })).toBeVisible();
}

export async function reloadAndWaitForRoster(
  page: Page,
  workspaceId: string,
): Promise<{ ids: string[]; response: Response }> {
  const path = rosterPath(workspaceId);
  const response = page.waitForResponse(
    (candidate) =>
      candidate.request().method() === "GET" &&
      path.test(new URL(candidate.url()).pathname) &&
      candidate.ok(),
  );
  await page.reload();
  const matched = await response;
  const body = (await matched.json()) as { users?: Array<{ id: string }> };
  return { ids: (body.users ?? []).map((user) => user.id), response: matched };
}

export function assigneeTrigger(
  page: Page,
  testId: "task-assignee-control" | "human-assignee-picker-trigger",
) {
  return page.getByTestId(testId);
}

export async function capture(page: Page, name: string, target?: Locator): Promise<void> {
  const dir = process.env.TASK_ASSIGNEE_CAPTURE_DIR;
  if (!dir) return;
  fs.mkdirSync(dir, { recursive: true });
  await waitForFiniteAnimations(page.locator("body"));
  const file = path.join(dir, `${name}.png`);
  if (target) {
    await target.screenshot({ path: file });
    return;
  }
  await page.screenshot({ path: file });
}
