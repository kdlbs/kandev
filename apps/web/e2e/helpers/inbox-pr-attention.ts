import { expect, type Page } from "@playwright/test";
import type { PrAssetCapture } from "./pr-asset-capture";
import type { ApiClient, MockPR } from "./api-client";
import type { SeedData } from "../fixtures/test-base";
import type { PRAttentionPage } from "../../lib/types/pr-attention";
import { pollUntil } from "./poll-until";

type InboxPRAttentionSeedOptions = {
  prOverrides?: Partial<Record<number, Partial<MockPR>>>;
  beforeRefresh?: (context: { api: ApiClient; owner: string; repo: string }) => Promise<void>;
};

export async function seedInboxPRAttention(
  api: ApiClient,
  seed: SeedData,
  { prOverrides = {}, beforeRefresh }: InboxPRAttentionSeedOptions = {},
) {
  await api.mockGitHubReset();
  await api.mockGitHubSetUser("reviewer");
  const owner = "testorg";
  const repo = `inbox-${seed.repositoryId.replace(/[^a-z0-9]/gi, "").slice(0, 12)}`;
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    "Inbox PR review task",
    seed.agentProfileId,
    {
      start_agent: false,
      prepare_session: true,
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [seed.repositoryId],
    },
  );
  const prFixtures: MockPR[] = [21, 22].map((number) => ({
    number,
    title: `Review PR ${number}`,
    state: "open",
    draft: false,
    head_branch: `feat/inbox-${number}`,
    head_sha: `head-${number}`,
    base_branch: "main",
    author_login: "author",
    repo_owner: owner,
    repo_name: repo,
    requested_reviewers: [{ login: "reviewer", type: "User" }],
    html_url: `https://github.com/${owner}/${repo}/pull/${number}`,
    ...prOverrides[number],
  }));
  await api.mockGitHubAddPRs(prFixtures);
  for (const number of [21, 22])
    await api.mockGitHubAssociateTaskPR({
      workspace_id: seed.workspaceId,
      task_id: task.id,
      repository_id: seed.repositoryId,
      owner,
      repo,
      pr_number: number,
      pr_url: `https://github.com/${owner}/${repo}/pull/${number}`,
      pr_title: `Review PR ${number}`,
      head_branch: `feat/inbox-${number}`,
      base_branch: "main",
      author_login: "author",
      head_sha: `head-${number}`,
    });
  await beforeRefresh?.({ api, owner, repo });
  await refreshAndWaitForInboxPRAttention(
    api,
    seed.workspaceId,
    (page) => page.tasks.some((row) => row.task_id === task.id && row.prs.length === 2),
    "canonical provider observations should yield one task with two PRs",
  );
  return { ...task, prFixtures };
}
export async function readInboxPRAttention(api: ApiClient, workspaceId: string) {
  return readInboxPRAttentionPage(api, workspaceId);
}

export async function readInboxPRAttentionPage(
  api: ApiClient,
  workspaceId: string,
  options: { limit?: number; view?: "needs-you" | "hidden"; cursor?: string } = {},
) {
  const query = new URLSearchParams({ workspace_id: workspaceId });
  if (options.limit) query.set("limit", String(options.limit));
  if (options.view) query.set("view", options.view);
  if (options.cursor) query.set("cursor", options.cursor);
  const response = await api.rawRequest("GET", `/api/v1/github/inbox-attention?${query}`);
  if (!response.ok) throw new Error(`PR attention read failed: ${response.status}`);
  return (await response.json()) as PRAttentionPage;
}

export async function seedManySnoozedPRAttention(
  api: ApiClient,
  seed: SeedData,
  extraTaskCount = 50,
) {
  const firstTask = await seedInboxPRAttention(api, seed);
  const owner = firstTask.prFixtures[0].repo_owner;
  const repo = firstTask.prFixtures[0].repo_name;
  const extraTasks = [];
  for (let index = 0; index < extraTaskCount; index += 1) {
    extraTasks.push(
      await api.createTaskWithAgent(
        seed.workspaceId,
        `Inbox hidden PR pagination ${index + 1}`,
        seed.agentProfileId,
        {
          start_agent: false,
          prepare_session: true,
          workflow_id: seed.workflowId,
          workflow_step_id: seed.startStepId,
          repository_ids: [seed.repositoryId],
        },
      ),
    );
  }
  const extraPRs: MockPR[] = extraTasks.map((task, index) => {
    const number = 100 + index;
    return {
      number,
      title: `Review pagination PR ${number}`,
      state: "open",
      draft: false,
      head_branch: `feat/inbox-pagination-${number}`,
      head_sha: `head-pagination-${number}`,
      base_branch: "main",
      author_login: "author",
      repo_owner: owner,
      repo_name: repo,
      requested_reviewers: [{ login: "reviewer", type: "User" }],
      html_url: `https://github.com/${owner}/${repo}/pull/${number}`,
    };
  });
  await api.mockGitHubAddPRs(extraPRs);
  for (const [index, task] of extraTasks.entries()) {
    const pr = extraPRs[index];
    await api.mockGitHubAssociateTaskPR({
      workspace_id: seed.workspaceId,
      task_id: task.id,
      repository_id: seed.repositoryId,
      owner,
      repo,
      pr_number: pr.number,
      pr_url: pr.html_url ?? `https://github.com/${owner}/${repo}/pull/${pr.number}`,
      pr_title: pr.title,
      head_branch: pr.head_branch,
      base_branch: pr.base_branch,
      author_login: pr.author_login,
      head_sha: pr.head_sha,
    });
  }

  const refresh = await api.rawRequest(
    "POST",
    `/api/v1/github/inbox-attention/refresh?workspace_id=${encodeURIComponent(seed.workspaceId)}`,
  );
  if (!refresh.ok) throw new Error(`PR attention refresh failed: ${refresh.status}`);
  const expectedCount = extraTaskCount + 1;
  const expectedTaskIDs = new Set([firstTask.id, ...extraTasks.map((task) => task.id)]);
  const deadline = Date.now() + 30_000;
  const readVisibleTasks = async () => {
    const tasks: PRAttentionPage["tasks"] = [];
    let cursor: string | undefined;
    do {
      const page = await readInboxPRAttentionPage(api, seed.workspaceId, { limit: 50, cursor });
      tasks.push(...page.tasks);
      cursor = page.next_cursor;
    } while (cursor);
    return [
      ...new Map(
        tasks
          .filter((task) => expectedTaskIDs.has(task.task_id))
          .map((task) => [task.task_id, task]),
      ).values(),
    ];
  };
  let visible = await readVisibleTasks();
  while (visible.length < expectedCount) {
    const previousCount = visible.length;
    const remaining = deadline - Date.now();
    if (remaining <= 0) {
      throw new Error(`expected ${expectedCount} PR tasks before snoozing, got ${visible.length}`);
    }
    visible = await pollUntil(
      async () => {
        const refresh = await api.rawRequest(
          "POST",
          `/api/v1/github/inbox-attention/refresh?workspace_id=${encodeURIComponent(seed.workspaceId)}`,
        );
        if (!refresh.ok) throw new Error(`PR attention refresh failed: ${refresh.status}`);
        return readVisibleTasks();
      },
      (tasks) => tasks.length > previousCount,
      remaining,
      `expected another PR attention batch after ${previousCount} tasks`,
    );
  }
  for (const task of visible) {
    const hidden = await api.rawRequest("PUT", "/api/v1/inbox/hidden", {
      workspace_id: seed.workspaceId,
      kind: "pull_request",
      key: task.task_id,
      revision: task.revision,
      state: "snoozed",
      duration: "1h",
    });
    if (!hidden.ok) throw new Error(`PR task ${task.task_id} snooze failed: ${hidden.status}`);
  }
  const hiddenFirstPage = await readInboxPRAttentionPage(api, seed.workspaceId, {
    limit: 50,
    view: "hidden",
  });
  if (!hiddenFirstPage.has_more || !hiddenFirstPage.next_cursor) {
    throw new Error(`expected a second hidden PR page: ${JSON.stringify(hiddenFirstPage)}`);
  }
  const hiddenSecondPage = await readInboxPRAttentionPage(api, seed.workspaceId, {
    limit: 50,
    view: "hidden",
    cursor: hiddenFirstPage.next_cursor,
  });
  const target = hiddenSecondPage.tasks[0];
  if (!target) throw new Error("expected a hidden PR task on the second page");
  const targetTitle = [firstTask, ...extraTasks].find((task) => task.id === target.task_id)?.title;
  if (!targetTitle) throw new Error(`no title for second-page PR task ${target.task_id}`);
  return { count: expectedCount, targetTitle };
}
export async function refreshAndWaitForInboxPRAttention(
  api: ApiClient,
  workspaceId: string,
  ready: (page: PRAttentionPage) => boolean,
  message: string,
) {
  let lastPage: PRAttentionPage | undefined;
  try {
    return await pollUntil(
      async () => {
        const refresh = await api.rawRequest(
          "POST",
          `/api/v1/github/inbox-attention/refresh?workspace_id=${workspaceId}`,
        );
        if (!refresh.ok) throw new Error(`PR attention refresh failed: ${refresh.status}`);
        lastPage = await readInboxPRAttention(api, workspaceId);
        return lastPage;
      },
      ready,
      30_000,
      message,
    );
  } catch (cause) {
    throw new Error(`${message}; last local projection: ${JSON.stringify(lastPage)}`, { cause });
  }
}

export async function captureInboxThemes(page: Page, capture: PrAssetCapture, name: string) {
  if (!capture.capturing) return;
  await page.emulateMedia({ colorScheme: "light" });
  await expect(page.locator("html")).toHaveClass(/light/);
  await capture.screenshot(name);
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(page.locator("html")).toHaveClass(/dark/);
  await capture.screenshot(`${name}-dark`);
  await page.emulateMedia({ colorScheme: "light" });
  capture.flush();
}
export async function verifyInboxPRConnectionRecovery(
  page: Page,
  api: ApiClient,
  workspaceId: string,
  linkedTask: { taskId: string; repositoryId: string },
) {
  await api.mockGitHubDeleteWorkspaceConnection(workspaceId);
  await page.reload();
  const notice = page.getByTestId("pr-attention-status");
  await expect(notice).toHaveCount(0);
  const providerPR = {
    number: 99,
    title: "Unconfigured connection recovery PR",
    state: "closed",
    repo_owner: "testorg",
    repo_name: "inbox-recovery",
    html_url: "https://github.com/testorg/inbox-recovery/pull/99",
    head_branch: "feat/recovery",
    base_branch: "main",
    author_login: "author",
    head_sha: "head-recovery",
  } satisfies MockPR;
  await api.mockGitHubAssociateTaskPR({
    workspace_id: workspaceId,
    task_id: linkedTask.taskId,
    repository_id: linkedTask.repositoryId,
    owner: providerPR.repo_owner,
    repo: providerPR.repo_name,
    pr_number: providerPR.number,
    pr_url: providerPR.html_url,
    pr_title: providerPR.title,
    head_branch: providerPR.head_branch,
    base_branch: providerPR.base_branch,
    author_login: providerPR.author_login,
    head_sha: providerPR.head_sha,
    state: "open",
  });
  await page.reload();
  await expect(notice).toContainText("Connect GitHub in workspace settings");
  const settings = notice.getByRole("link", { name: "Settings" });
  const settingsPath = `/settings/workspaces/${workspaceId}/integrations/github`;
  await expect(settings).toHaveAttribute("href", settingsPath);
  await settings.click();
  await expect(page).toHaveURL(new RegExp(`${settingsPath}$`));
  await api.mockGitHubSetWorkspaceConnection(workspaceId, {
    source: "legacy_shared",
    status: "invalid",
  });
  await page.goto("/needs-you-inbox");
  await expect(notice).toContainText("GitHub authorization needs attention");
  await page.clock.install();
  const refreshPath = "**/api/v1/github/inbox-attention/refresh?*";
  await page.route(
    refreshPath,
    (route) =>
      route.fulfill({
        status: 429,
        headers: { "Retry-After": "30" },
        contentType: "application/json",
        body: JSON.stringify({ error: "rate limited" }),
      }),
    { times: 1 },
  );
  const rateLimited = page.waitForResponse(
    (response) =>
      response.url().includes("/github/inbox-attention/refresh?") && response.status() === 429,
  );
  await notice.getByRole("button", { name: "Retry", exact: true }).click();
  await rateLimited;
  await expect(notice.getByRole("button", { name: "Retry", exact: true })).toBeDisabled();
  await page.clock.fastForward(30_001);
  await expect(notice).toContainText("GitHub authorization needs attention");
  await expect(notice.getByRole("button", { name: "Retry", exact: true })).toBeEnabled();
  await api.mockGitHubSetUser("reviewer");
  await api.mockGitHubAddPRs([providerPR]);
  const accepted = page.waitForResponse(
    (response) =>
      response.url().includes("/github/inbox-attention/refresh?") && response.status() === 202,
  );
  await notice.getByRole("button", { name: "Retry", exact: true }).click();
  await accepted;
  await pollUntil(
    () => readInboxPRAttention(api, workspaceId),
    (projection) => projection.complete && projection.health.state === "ready",
    30_000,
    "a successful provider refresh should record actual connection recovery",
  );
  await expect
    .poll(async () => {
      const links = await api.listTaskPRs(linkedTask.taskId);
      return links.find((pr) => pr.pr_number === providerPR.number)?.state;
    })
    .toBe("closed");
  await expect(notice).toHaveCount(0);
}
