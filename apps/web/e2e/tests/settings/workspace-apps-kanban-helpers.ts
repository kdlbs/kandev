import type { Page, TestInfo } from "@playwright/test";
import { expect } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";

export const SWITCH = "workspace-kanban-switch";
export const HOME = "workspace-home";
export const SAVE = "settings-floating-save";
export const START_CHAT = "Start a chat";
export const MENU = "app-nav-trigger";

export const settingsPath = (id: string) => `/settings/workspaces/${id}`;
export const homePath = (id: string) => `/?workspaceId=${encodeURIComponent(id)}`;
export const workspaceApi = (id: string) => `/api/v1/workspaces/${id}`;

export async function readWorkspace(page: Page, id: string) {
  const response = await page.request.get(workspaceApi(id));
  expect(response.ok()).toBe(true);
  return (await response.json()) as {
    updated_at: string;
    app_preferences?: { enabled?: { kanban?: boolean } };
  };
}

export async function setKanban(page: Page, id: string, enabled: boolean) {
  const before = await readWorkspace(page, id);
  const response = await page.request.patch(workspaceApi(id), {
    data: {
      expected_updated_at: before.updated_at,
      app_preferences: { enabled: { kanban: enabled } },
    },
  });
  expect(response.ok()).toBe(true);
}

export async function save(page: Page, id: string, expectedStatus: number) {
  const response = waitForHttp(page, "PATCH", new RegExp(`/api/v1/workspaces/${id}$`));
  await page
    .getByTestId(SAVE)
    .getByRole("button", { name: /^(Save changes|Retry save)$/ })
    .click();
  expect((await response).status()).toBe(expectedStatus);
}

export async function expectNoOverflow(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
}

export async function capture(page: Page, info: TestInfo, file: string) {
  await page.screenshot({ path: info.outputPath(file), animations: "disabled", scale: "css" });
}
