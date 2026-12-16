import { expect, type Locator, type Page } from "@playwright/test";
import type { AgentProject } from "../../../lib/types/http-agent-projects";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import type { AgentProjectFixture } from "./agent-projects-fixture";

export async function createLifecycleProject(
  apiClient: ApiClient,
  seedData: SeedData,
  fixture: AgentProjectFixture,
  name: string,
): Promise<AgentProject> {
  const response = await apiClient.rawRequest(
    "POST",
    `/api/v1/workspaces/${seedData.workspaceId}/agent-projects`,
    {
      name,
      repository_ids: [fixture.repositoryId],
      primary_repository_id: fixture.repositoryId,
      coordinator_profile_id: fixture.profileId,
      economy_profile_id: fixture.profileId,
      frontier_profile_id: fixture.profileId,
      request_key: `e2e-project-lifecycle-${Date.now()}-${Math.random().toString(36).slice(2)}`,
      delegation_mode: "advisory",
    },
  );
  if (!response.ok) {
    throw new Error(
      `Lifecycle project setup failed (${response.status}): ${await response.text()}`,
    );
  }
  return (await response.json()) as AgentProject;
}

export async function readLifecycleProject(
  apiClient: ApiClient,
  workspaceId: string,
  projectId: string,
): Promise<AgentProject> {
  const response = await apiClient.rawRequest(
    "GET",
    `/api/v1/workspaces/${workspaceId}/agent-projects/${projectId}`,
  );
  if (!response.ok) throw new Error(`Lifecycle project read failed (${response.status})`);
  return (await response.json()) as AgentProject;
}

export async function openLifecycleManager(
  page: Page,
  projectId: string,
  projectName: string,
  mobile: boolean,
): Promise<Locator> {
  const projects = mobile
    ? await openMobileProjects(page)
    : page.locator('[data-testid="app-sidebar-scroll"]:visible');
  const row = projects.getByTestId(`agent-project-row-${projectId}`);
  await expect(row).toBeVisible();
  const actions = row.getByRole("button", { name: `Actions for ${projectName}` });
  if (mobile) await actions.tap();
  else await actions.click();
  const manage = page.getByRole("menuitem", { name: "Workers and history", exact: true });
  if (mobile) await manage.tap();
  else await manage.click();
  const surface = page.getByTestId(
    mobile ? "agent-project-lifecycle-mobile" : "agent-project-lifecycle-desktop",
  );
  await expect(surface).toBeVisible();
  return surface;
}

async function openMobileProjects(page: Page): Promise<Locator> {
  const menu = page.getByTestId("app-nav-sheet");
  if (!(await menu.isVisible())) await page.getByTestId("app-nav-trigger").tap();
  await expect(menu).toBeVisible();
  const section = menu.getByRole("button", { name: "Projects", exact: true });
  if ((await section.getAttribute("aria-expanded")) !== "true") await section.tap();
  return menu;
}

export async function createLifecycleWorker(
  surface: Locator,
  title: string,
  touch: boolean,
  beforeRetry?: (draft: {
    form: Locator;
    titleInput: Locator;
    promptInput: Locator;
    createButton: Locator;
  }) => Promise<void>,
) {
  const newWorker = surface.getByRole("button", { name: "New worker", exact: true });
  if (touch) await newWorker.tap();
  else await newWorker.click();
  const form = surface.locator("form").filter({
    has: surface.page().getByRole("button", { name: "Create worker", exact: true }),
  });
  await expect(form).toBeVisible();
  const titleInput = form.getByRole("textbox", { name: "Worker title" });
  const promptInput = form.getByRole("textbox", { name: "Task prompt" });
  await titleInput.fill(title);
  await promptInput.fill("/e2e:agent-project-worker-report");
  const create = form.getByRole("button", { name: "Create worker", exact: true });
  await beforeRetry?.({ form, titleInput, promptInput, createButton: create });
  await expect(create).toBeEnabled();
  const submitted = surface
    .page()
    .waitForResponse(
      (response) => response.request().method() === "POST" && response.url().endsWith("/workers"),
    );
  if (touch) await create.tap();
  else await create.click();
  const response = await submitted;
  expect(response.ok(), await response.text()).toBeTruthy();
}
