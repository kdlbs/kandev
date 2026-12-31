import fs from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";

export const OFFICE_SWITCH = "workspace-office-switch";
export const OFFICE_ICON = "workspace-office-icon";
export const SAVE = "settings-floating-save";
export const HOME = "workspace-home";
export const MENU = "app-nav-trigger";
export const APPS_OFFICE_PATH = "/settings/apps/office";
export const OFFICE_OFF_EVERYWHERE = "Office is off in all your workspaces";
export const OFFICE_OFF_DESCRIPTION =
  "Routines and other automatic Office work stop. Work already running finishes. Nothing is deleted.";

export const settingsPath = (id: string) => `/settings/workspaces/${id}`;
export const homePath = (id: string) => `/?workspaceId=${encodeURIComponent(id)}`;
export const officePath = (id: string) => `/office?workspaceId=${encodeURIComponent(id)}`;
export const workspaceApi = (id: string) => `/api/v1/workspaces/${id}`;

export type WorkspacePreferences = {
  updated_at: string;
  app_preferences?: { enabled?: { office?: boolean } };
};

export async function readWorkspace(page: Page, id: string): Promise<WorkspacePreferences> {
  const response = await page.request.get(workspaceApi(id));
  expect(response.ok()).toBe(true);
  return (await response.json()) as WorkspacePreferences;
}

export async function setOffice(page: Page, id: string, enabled: boolean) {
  const before = await readWorkspace(page, id);
  const response = await page.request.patch(workspaceApi(id), {
    data: {
      expected_updated_at: before.updated_at,
      app_preferences: { enabled: { office: enabled } },
    },
  });
  expect(response.ok()).toBe(true);
}

export async function saveWorkspace(page: Page, id: string, expectedStatus = 200) {
  const response = waitForHttp(page, "PATCH", new RegExp(`/api/v1/workspaces/${id}$`));
  await page
    .getByTestId(SAVE)
    .getByRole("button", { name: /^(Save changes|Retry save)$/ })
    .click();
  expect((await response).status()).toBe(expectedStatus);
}

export function officeTurnOffNotice(activeCount: number): string {
  const rest = "Work already running will finish. Runs missed while Office is off are skipped.";
  if (activeCount === 0) return rest;
  const noun = activeCount === 1 ? "routine" : "routines";
  return `${activeCount} active ${noun} will pause. ${rest}`;
}

export async function captureScreen(page: Page, screen: string, width: number, theme: string) {
  const dir = process.env.OFFICE_SCREENSHOT_DIR;
  if (!dir) return;
  fs.mkdirSync(dir, { recursive: true });
  await page.screenshot({
    path: path.join(dir, `${screen}-${width}-${theme}.png`),
    animations: "disabled",
    scale: "css",
  });
}

export function trackOfficeWorkspaceRequests(page: Page, workspaceId: string) {
  const requests: string[] = [];
  const prefix = `/api/v1/office/workspaces/${workspaceId}/`;
  const listener = (request: { url(): string }) => {
    const pathname = new URL(request.url()).pathname;
    if (pathname.startsWith(prefix)) requests.push(pathname);
  };
  page.on("request", listener);
  return {
    requests,
    stop: () => page.off("request", listener),
  };
}
