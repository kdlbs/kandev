import { execSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient, MockPR } from "../../helpers/api-client";
import { makeGitEnv } from "../../helpers/git-helper";
import { waitForAgentMessage } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

const OWNER = "kdlbs";
const KANDEV_REPO = "kandev";
const LANDING_REPO = "landing";
const KANDEV_PR_NUMBER = 5887;
const LANDING_PR_NUMBER = 199;
const BACKGROUND_PR_NUMBER = 9000;
const KANDEV_URL = `https://github.com/${OWNER}/${KANDEV_REPO}/pull/${KANDEV_PR_NUMBER}`;
const LANDING_URL = `https://github.com/${OWNER}/${LANDING_REPO}/pull/${LANDING_PR_NUMBER}`;
const BACKGROUND_URL = `https://github.com/${OWNER}/${KANDEV_REPO}/pull/${BACKGROUND_PR_NUMBER}`;
const KANDEV_IDENTITY = `${OWNER}/${KANDEV_REPO}#${KANDEV_PR_NUMBER}`;
const LANDING_IDENTITY = `${OWNER}/${LANDING_REPO}#${LANDING_PR_NUMBER}`;
const AGENT_MARKER = "Registered both pull requests for this task.";
const GITHUB_HOST = "https://github.com";

type ObservationFixtures = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  tmpDir: string;
  mobile: boolean;
};

type ObservationRepositories = {
  checkoutRepositoryId: string;
  landingRepositoryId: string;
};

type ObservationTask = {
  taskId: string;
  sessionId: string;
};

type LinkedSet = {
  checkoutRepositoryId: string;
  landingRepositoryId: string;
};

type VerificationSession = ObservationFixtures & {
  task: ObservationTask;
  session: SessionPage;
  linked: LinkedSet;
};

function mcpCall(tool: string, args: Record<string, unknown>): string {
  return `e2e:mcp:kandev:${tool}(${JSON.stringify(args)})`;
}

function initLocalRepository(tmpDir: string, name: string): string {
  const repoDir = path.join(tmpDir, "repos", `task-pr-observations-${name}`);
  fs.mkdirSync(repoDir, { recursive: true });
  const gitEnv = makeGitEnv(tmpDir);
  execSync("git init -b main", { cwd: repoDir, env: gitEnv });
  execSync('git commit --allow-empty -m "init"', { cwd: repoDir, env: gitEnv });
  return repoDir;
}

function mockPullRequests(): MockPR[] {
  const base = { state: "open", base_branch: "main", author_login: "test-user" };
  return [
    {
      ...base,
      number: KANDEV_PR_NUMBER,
      title: "Core change",
      head_branch: "feat/core-change",
      head_sha: "observations-core-head",
      repo_owner: OWNER,
      repo_name: KANDEV_REPO,
      html_url: KANDEV_URL,
    },
    {
      ...base,
      number: LANDING_PR_NUMBER,
      title: "Landing change",
      head_branch: "feat/landing-change",
      head_sha: "observations-landing-head",
      repo_owner: OWNER,
      repo_name: LANDING_REPO,
      html_url: LANDING_URL,
    },
    {
      ...base,
      number: BACKGROUND_PR_NUMBER,
      title: "Background example",
      head_branch: "feat/background-example",
      head_sha: "observations-background-head",
      repo_owner: OWNER,
      repo_name: KANDEV_REPO,
      html_url: BACKGROUND_URL,
    },
  ];
}

async function seedObservationRepositories(
  apiClient: ApiClient,
  seedData: SeedData,
  tmpDir: string,
): Promise<ObservationRepositories> {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");
  await apiClient.mockGitHubSetWorkspaceConnection(seedData.workspaceId, {
    source: "legacy_shared",
    status: "active",
  });

  const kandevDir = initLocalRepository(tmpDir, KANDEV_REPO);
  const landingDir = initLocalRepository(tmpDir, LANDING_REPO);
  const kandevRepo = await apiClient.createRepository(seedData.workspaceId, kandevDir, "main", {
    name: "Kandev checkout repository",
    pull_before_worktree: false,
  });
  const landingRepo = await apiClient.createRepository(seedData.workspaceId, landingDir, "main", {
    name: "Landing workspace repository",
    pull_before_worktree: false,
  });
  await apiClient.updateRepository(kandevRepo.id, {
    provider: "github",
    provider_host: GITHUB_HOST,
    provider_owner: OWNER,
    provider_name: KANDEV_REPO,
  });
  await apiClient.updateRepository(landingRepo.id, {
    provider: "github",
    provider_host: GITHUB_HOST,
    provider_owner: OWNER,
    provider_name: LANDING_REPO,
  });
  await apiClient.mockGitHubAddPRs(mockPullRequests());
  return {
    checkoutRepositoryId: kandevRepo.id,
    landingRepositoryId: landingRepo.id,
  };
}

async function createObservationTask(
  apiClient: ApiClient,
  seedData: SeedData,
  checkoutRepositoryId: string,
): Promise<ObservationTask> {
  const agentMessage = [
    `${AGENT_MARKER} [Core PR](${KANDEV_URL}) and [Landing PR](${LANDING_URL}).`,
    `Background example only, not task work: ${BACKGROUND_URL}.`,
  ].join("\n\n");
  const script = [
    mcpCall("manage_task_change_request_kandev", {
      operation: "link",
      association_mode: "observation",
      url: KANDEV_URL,
    }),
    mcpCall("manage_task_change_request_kandev", {
      operation: "link",
      association_mode: "observation",
      url: LANDING_URL,
    }),
    mcpCall("get_task_change_requests_kandev", {}),
    `e2e:message(${JSON.stringify(agentMessage)})`,
  ].join("\n");
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Task PR observations",
    seedData.agentProfileId,
    {
      description: script,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [checkoutRepositoryId],
    },
  );
  if (!task.session_id) throw new Error("Task PR observations task has no session");
  return { taskId: task.id, sessionId: task.session_id };
}

function summaryList(prs: Array<{ owner: string; repo: string; pr_number: number }>): string[] {
  return prs.map((pr) => `${pr.owner}/${pr.repo}#${pr.pr_number}`).sort();
}

async function expectLinkedSet(
  apiClient: ApiClient,
  taskId: string,
  linked: LinkedSet,
): Promise<void> {
  const expected = [KANDEV_IDENTITY, LANDING_IDENTITY].sort();
  await expect
    .poll(async () => summaryList(await apiClient.listTaskPRs(taskId)), {
      timeout: 60_000,
      message: "Waiting for both observation PRs to be linked",
    })
    .toEqual(expected);
  const prs = await apiClient.listTaskPRs(taskId);
  expect(prs.map((pr) => pr.repository_id).sort()).toEqual(
    [linked.checkoutRepositoryId, linked.landingRepositoryId].sort(),
  );
  expect(prs.some((pr) => pr.pr_number === BACKGROUND_PR_NUMBER)).toBe(false);
}

async function openObservationSession(
  fixtures: ObservationFixtures,
  task: ObservationTask,
): Promise<SessionPage> {
  const { page, apiClient } = fixtures;
  await page.goto(`/t/${task.taskId}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await waitForAgentMessage(apiClient, task.sessionId, AGENT_MARKER);
  return session;
}

async function ensureChatVisible(session: SessionPage): Promise<void> {
  if (await session.activeChat().isVisible()) return;
  await session.clickSessionChatTab();
  await expect(session.activeChat()).toBeVisible();
}

function chatCard(scope: Locator, identity: string): Locator {
  return scope.locator(`[data-testid="chat-pr-card"][data-pr-identity="${identity}"]`);
}

async function expectChatCards(session: SessionPage): Promise<Locator> {
  await ensureChatVisible(session);
  const chat = session.activeChat();
  const agentMessage = chat
    .getByTestId("agent-message-highlight")
    .filter({ hasText: AGENT_MARKER })
    .last();
  await expect(agentMessage).toBeVisible({ timeout: 30_000 });
  for (const [identity, url] of [
    [KANDEV_IDENTITY, KANDEV_URL],
    [LANDING_IDENTITY, LANDING_URL],
  ]) {
    const card = chatCard(agentMessage, identity);
    await expect(card).toBeVisible();
    if (await card.evaluate((node) => node.tagName === "BUTTON")) {
      await card.tap();
      const dialog = card
        .page()
        .getByRole("dialog")
        .filter({ has: card.page().getByTestId("chat-pr-details") });
      await expect(dialog.getByRole("link")).toHaveAttribute("href", url);
      await dialog.getByRole("button", { name: "Close", exact: true }).tap();
      await expect(dialog).toHaveCount(0);
    } else await expect(card).toHaveAttribute("href", url);
  }
  return agentMessage;
}

function desktopMenuItem(page: Page, repo: string, number: number): Locator {
  return page.getByTestId(`pr-topbar-menu-item-${OWNER}-${repo}-${number}`);
}

async function openDesktopMenu(
  page: Page,
  trigger: Locator,
): Promise<{ kandevRow: Locator; landingRow: Locator }> {
  await trigger.click();
  const kandevRow = desktopMenuItem(page, KANDEV_REPO, KANDEV_PR_NUMBER);
  const landingRow = desktopMenuItem(page, LANDING_REPO, LANDING_PR_NUMBER);
  await expect(kandevRow).toBeVisible();
  await expect(landingRow).toBeVisible();
  await expect(kandevRow).toContainText(`${KANDEV_REPO} #${KANDEV_PR_NUMBER}`);
  await expect(landingRow).toContainText(`${LANDING_REPO} #${LANDING_PR_NUMBER}`);
  await expect(desktopMenuItem(page, KANDEV_REPO, BACKGROUND_PR_NUMBER)).toHaveCount(0);
  return { kandevRow, landingRow };
}

async function expectMenuOpensPR(
  page: Page,
  session: SessionPage,
  row: Locator,
  title: string,
  url: string,
): Promise<void> {
  await row.click();
  const detailTitle = page
    .getByTestId("change-request-detail-title")
    .filter({ hasText: title })
    .last();
  await expect(detailTitle).toBeVisible({ timeout: 15_000 });
  await expect(detailTitle).toHaveAttribute("href", url);
  await ensureChatVisible(session);
}

async function unlinkViaContextMenu(
  page: Page,
  trigger: Locator,
  repo: string,
  number: number,
): Promise<void> {
  await trigger.click({ button: "right" });
  const edit = page.getByRole("menuitem", { name: "Edit" });
  await expect(edit).toBeVisible();
  await edit.focus();
  await page.keyboard.press("ArrowRight");
  const unlinkChoice = page.getByRole("menuitem", {
    name: `Remove ${OWNER}/${repo} #${number} from task`,
  });
  await expect(unlinkChoice).toBeVisible();
  await unlinkChoice.click();
}

async function verifyDesktopObservations(args: VerificationSession): Promise<void> {
  const { page, apiClient, task, session } = args;
  await expectChatCards(session);

  const trigger = session.prTopbarButton();
  await expect(trigger).toHaveAttribute("data-pr-count", "2", { timeout: 30_000 });
  const firstMenu = await openDesktopMenu(page, trigger);
  await expectMenuOpensPR(page, session, firstMenu.kandevRow, "Core change", KANDEV_URL);
  const secondMenu = await openDesktopMenu(page, trigger);
  await expectMenuOpensPR(page, session, secondMenu.landingRow, "Landing change", LANDING_URL);

  await page.reload();
  const reloaded = new SessionPage(page);
  await reloaded.waitForLoad();
  await waitForAgentMessage(apiClient, task.sessionId, AGENT_MARKER);
  await expectChatCards(reloaded);
  const reloadedTrigger = reloaded.prTopbarButton();
  await expect(reloadedTrigger).toHaveAttribute("data-pr-count", "2", { timeout: 30_000 });
  await openDesktopMenu(page, reloadedTrigger);
  await page.keyboard.press("Escape");
  await expect(desktopMenuItem(page, KANDEV_REPO, KANDEV_PR_NUMBER)).toHaveCount(0);

  await unlinkViaContextMenu(page, reloadedTrigger, LANDING_REPO, LANDING_PR_NUMBER);
  await expect
    .poll(async () => summaryList(await apiClient.listTaskPRs(task.taskId)), { timeout: 30_000 })
    .toEqual([KANDEV_IDENTITY]);
  await expect(reloadedTrigger).toHaveAttribute("data-pr-number", String(KANDEV_PR_NUMBER));
  await expectChatCards(reloaded);

  await page.reload();
  const finalSession = new SessionPage(page);
  await finalSession.waitForLoad();
  await waitForAgentMessage(apiClient, task.sessionId, AGENT_MARKER);
  await expectChatCards(finalSession);
  await expect(finalSession.prTopbarButton()).toHaveAttribute(
    "data-pr-number",
    String(KANDEV_PR_NUMBER),
  );
  expect(summaryList(await apiClient.listTaskPRs(task.taskId))).toEqual([KANDEV_IDENTITY]);
}

function mobileTab(page: Page, repo: string, number: number): Locator {
  return page.getByTestId(`pr-popover-tab-${OWNER}-${repo}-${number}`);
}

async function expectMobileDrawerTabs(page: Page, session: SessionPage): Promise<void> {
  await session.tapPRStatusChip();
  const drawer = session.prStatusChipDrawer();
  const kandevTab = mobileTab(page, KANDEV_REPO, KANDEV_PR_NUMBER);
  const landingTab = mobileTab(page, LANDING_REPO, LANDING_PR_NUMBER);
  await expect(kandevTab).toBeVisible();
  await expect(landingTab).toBeVisible();
  await expect(drawer.getByTestId("pr-multi-popover-tabs").getByRole("tab")).toHaveCount(2);
  await expect(
    drawer.getByTestId(`pr-popover-tab-${OWNER}-${KANDEV_REPO}-${BACKGROUND_PR_NUMBER}`),
  ).toHaveCount(0);

  await kandevTab.tap();
  await expect(kandevTab).toHaveAttribute("aria-selected", "true");
  await expect(drawer.getByTestId("pr-popover-pr-link")).toHaveAttribute("href", KANDEV_URL);
  await landingTab.tap();
  await expect(landingTab).toHaveAttribute("aria-selected", "true");
  await expect(drawer.getByTestId("pr-popover-pr-link")).toHaveAttribute("href", LANDING_URL);
  await session.prStatusChipDrawerClose().tap();
  await expect(drawer).toHaveCount(0);
}

async function verifyMobileObservations(args: VerificationSession): Promise<void> {
  const { page, apiClient, task, session } = args;
  await expectChatCards(session);

  const chip = session.prStatusChip();
  await expect(chip).toHaveAttribute("data-pr-count", "2", { timeout: 30_000 });
  await expectMobileDrawerTabs(page, session);

  await page.reload();
  const reloaded = new SessionPage(page);
  await reloaded.waitForLoad();
  await waitForAgentMessage(apiClient, task.sessionId, AGENT_MARKER);
  await expectChatCards(reloaded);
  const reloadedChip = reloaded.prStatusChip();
  await expect(reloadedChip).toHaveAttribute("data-pr-count", "2", { timeout: 30_000 });
  await expectMobileDrawerTabs(page, reloaded);

  await reloaded.tapPRStatusChip();
  await reloaded.prPopoverActions().tap();
  const removeLanding = reloaded.prMultiPopoverRemove(OWNER, LANDING_REPO, LANDING_PR_NUMBER);
  await expect(removeLanding).toBeVisible();
  await removeLanding.tap();
  await expect
    .poll(async () => summaryList(await apiClient.listTaskPRs(task.taskId)), { timeout: 30_000 })
    .toEqual([KANDEV_IDENTITY]);
  await expect(reloadedChip).toHaveAttribute("data-pr-number", String(KANDEV_PR_NUMBER));
  await expect(reloaded.prStatusChipDrawer()).toHaveCount(0);
  await expectChatCards(reloaded);

  await page.reload();
  const finalSession = new SessionPage(page);
  await finalSession.waitForLoad();
  await waitForAgentMessage(apiClient, task.sessionId, AGENT_MARKER);
  await expectChatCards(finalSession);
  await expect(finalSession.prStatusChip()).toHaveAttribute(
    "data-pr-number",
    String(KANDEV_PR_NUMBER),
  );
  expect(summaryList(await apiClient.listTaskPRs(task.taskId))).toEqual([KANDEV_IDENTITY]);
}

export async function verifyTaskPrObservations(fixtures: ObservationFixtures): Promise<void> {
  const repositories = await seedObservationRepositories(
    fixtures.apiClient,
    fixtures.seedData,
    fixtures.tmpDir,
  );
  const task = await createObservationTask(
    fixtures.apiClient,
    fixtures.seedData,
    repositories.checkoutRepositoryId,
  );
  const linked = {
    checkoutRepositoryId: repositories.checkoutRepositoryId,
    landingRepositoryId: repositories.landingRepositoryId,
  };
  const session = await openObservationSession(fixtures, task);
  await expectLinkedSet(fixtures.apiClient, task.taskId, linked);
  const args = { ...fixtures, task, session, linked };
  if (fixtures.mobile) {
    await verifyMobileObservations(args);
    return;
  }
  await verifyDesktopObservations(args);
}
