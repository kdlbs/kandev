import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";

const OWNER = "kdlbs";
const REPO = "kandev";
const CORE_PR_NUMBER = 5890;
const RELEASE_PR_NUMBER = 5891;
const FAILED_PR_NUMBER = 5892;
const CODE_PR_NUMBER = 5893;
const CORE_URL = `https://github.com/${OWNER}/${REPO}/pull/${CORE_PR_NUMBER}`;
const RELEASE_URL = `https://github.com/${OWNER}/${REPO}/pull/${RELEASE_PR_NUMBER}`;
const FAILED_URL = `https://github.com/${OWNER}/${REPO}/pull/${FAILED_PR_NUMBER}`;
const CODE_URL = `https://github.com/${OWNER}/${REPO}/pull/${CODE_PR_NUMBER}`;
const CORE_HEAD_SHA = "chat-pr-cards-core-head";
const LONG_OWNER = "verylongorganizationnamewithseveralwords";
const LONG_REPO = "verylongrepositorynamewithseveralwords";
const LONG_URL = `https://github.com/${LONG_OWNER}/${LONG_REPO}/pull/123456`;
const LONG_IDENTITY = `${LONG_OWNER}/${LONG_REPO}#123456`;
const CORE_IDENTITY = `${OWNER}/${REPO}#${CORE_PR_NUMBER}`;
const RELEASE_IDENTITY = `${OWNER}/${REPO}#${RELEASE_PR_NUMBER}`;
const FAILED_IDENTITY = `${OWNER}/${REPO}#${FAILED_PR_NUMBER}`;
const AGENT_MARKER = "Both PRs are ready for review.";
const USER_MARKER = "User context for the PR cards.";

type ChatPrCardsFixtures = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  mobile: boolean;
};

async function seedProviderFixtures(apiClient: ApiClient, seedData: SeedData) {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");
  await apiClient.mockGitHubSetWorkspaceConnection(seedData.workspaceId, {
    source: "legacy_shared",
    status: "active",
  });
  await apiClient.updateRepository(seedData.repositoryId, {
    provider: "github",
    provider_host: "github.com",
    provider_owner: OWNER,
    provider_name: REPO,
  });
  await apiClient.mockGitHubAddPRs([
    {
      number: CORE_PR_NUMBER,
      title: "Core PR",
      state: "open",
      head_branch: "feat/core-cards",
      head_sha: CORE_HEAD_SHA,
      base_branch: "main",
      author_login: "test-user",
      repo_owner: OWNER,
      repo_name: REPO,
    },
    {
      number: RELEASE_PR_NUMBER,
      title: "Release highlights",
      state: "open",
      head_branch: "feat/release-cards",
      base_branch: "main",
      author_login: "test-user",
      repo_owner: OWNER,
      repo_name: REPO,
    },
  ]);
  await apiClient.mockGitHubAddCheckRuns(OWNER, REPO, CORE_HEAD_SHA, [
    { name: "lint", status: "in_progress", conclusion: "" },
    { name: "tests", status: "in_progress", conclusion: "" },
  ]);
}

const USER_CONTENT = [
  USER_MARKER,
  `Tracking [Core PR](${CORE_URL}) and again ${CORE_URL}?tab=files.`,
  `Inline code \`${CODE_URL}\` and fenced code:`,
  "```",
  CODE_URL,
  "```",
  `<!-- [Hidden comment](${FAILED_URL}) -->`,
].join("\n\n");

const AGENT_CONTENT = [
  AGENT_MARKER,
  `[Core](${CORE_URL}) and [Core duplicate](https://github.com/KDLBS/Kandev/pull/${CORE_PR_NUMBER}#discussion).`,
  `Website: [Release highlights](${RELEASE_URL}) and duplicate ${RELEASE_URL}?tab=checks.`,
  `Unavailable: ${FAILED_URL}.`,
  `Long name: [Long](${LONG_URL}).`,
  `Code: \`${CODE_URL}\``,
  "```",
  CODE_URL,
  "```",
  `Other host: https://example.com/${OWNER}/${REPO}/pull/${RELEASE_PR_NUMBER}`,
].join("\n\n");

function completedTurn(at: string) {
  return { newTurn: true, turnStartedAt: at, turnCompletedAt: at };
}

async function createCardTask(
  apiClient: ApiClient,
  seedData: SeedData,
): Promise<{ taskId: string; sessionId: string }> {
  const task = await apiClient.createTask(seedData.workspaceId, "Chat PR cards", {
    description: "Chat PR cards",
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    agent_profile_id: seedData.agentProfileId,
    repository_ids: [seedData.repositoryId],
  });
  const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, {
    state: "IDLE",
    agentProfileId: seedData.agentProfileId,
    repositoryId: seedData.repositoryId,
  });
  await apiClient.mockGitHubAssociateTaskPR({
    workspace_id: seedData.workspaceId,
    task_id: task.id,
    repository_id: seedData.repositoryId,
    owner: OWNER,
    repo: REPO,
    pr_number: CORE_PR_NUMBER,
    pr_url: CORE_URL,
    pr_title: "Core PR",
    head_branch: "feat/core-cards",
    head_sha: CORE_HEAD_SHA,
    base_branch: "main",
    author_login: "test-user",
    state: "open",
    checks_state: "pending",
    checks_total: 2,
    checks_passing: 0,
  });
  return { taskId: task.id, sessionId };
}

function cardByIdentity(scope: Locator, identity: string): Locator {
  return scope.locator(`[data-testid="chat-pr-card"][data-pr-identity="${identity}"]`);
}

async function expectCardIdentityOnly(card: Locator, url: string, numberLabel: string) {
  await expect(card).toBeVisible();
  await expect(card).toHaveAttribute("href", url);
  await expect(card).toHaveAttribute("target", "_blank");
  await expect(card).toHaveAttribute("rel", "noopener noreferrer");
  await expect(card).toContainText(numberLabel);
  await expect(card.getByTestId("chat-pr-card-title")).toHaveCount(0);
  await expect(card.getByTestId("chat-pr-card-state")).toHaveCount(0);
  await expect(card.getByTestId("chat-pr-card-checks")).toHaveCount(0);
}

async function expectLiveCards(session: SessionPage) {
  const chat = session.activeChat();
  const userBubble = chat.getByTestId("user-message-bubble").filter({ hasText: USER_MARKER });
  await expect(userBubble).toBeVisible({ timeout: 30_000 });
  await expect(userBubble.getByTestId("chat-pr-card")).toHaveCount(1);
  const userCore = cardByIdentity(userBubble, CORE_IDENTITY);
  await expect(userCore).toHaveAttribute("href", CORE_URL);
  await expect(userCore.getByTestId("chat-pr-card-title")).toHaveText("Core PR", {
    timeout: 30_000,
  });
  await expect(userCore.getByTestId("chat-pr-card-state")).toHaveText("Open");
  await expect(userCore.getByTestId("chat-pr-card-checks")).toHaveText("Checks running");

  const agentMessage = chat
    .getByTestId("agent-message-highlight")
    .filter({ hasText: AGENT_MARKER })
    .last();
  await expect(agentMessage).toBeVisible({ timeout: 30_000 });
  await expect(agentMessage.getByTestId("chat-pr-card")).toHaveCount(4);
  const identities = await agentMessage
    .getByTestId("chat-pr-card")
    .evaluateAll((cards) => cards.map((card) => card.getAttribute("data-pr-identity")));
  expect(identities).toEqual([CORE_IDENTITY, RELEASE_IDENTITY, FAILED_IDENTITY, LONG_IDENTITY]);

  const agentCore = cardByIdentity(agentMessage, CORE_IDENTITY);
  await expect(agentCore).toHaveAttribute("href", CORE_URL);
  await expect(agentCore.getByTestId("chat-pr-card-title")).toHaveText("Core PR", {
    timeout: 30_000,
  });
  await expect(agentCore.getByTestId("chat-pr-card-state")).toHaveText("Open");
  await expect(agentCore.getByTestId("chat-pr-card-checks")).toHaveText("Checks running");

  const releaseCard = cardByIdentity(agentMessage, RELEASE_IDENTITY);
  await expect(releaseCard).toHaveAttribute("href", RELEASE_URL);
  await expect(releaseCard.getByTestId("chat-pr-card-title")).toHaveText("Release highlights", {
    timeout: 30_000,
  });
  await expect(releaseCard.getByTestId("chat-pr-card-state")).toHaveText("Open");
  await expect(releaseCard.getByTestId("chat-pr-card-checks")).toHaveCount(0);

  await expectCardIdentityOnly(
    cardByIdentity(agentMessage, FAILED_IDENTITY),
    FAILED_URL,
    `#${FAILED_PR_NUMBER}`,
  );
  await expectCardIdentityOnly(cardByIdentity(agentMessage, LONG_IDENTITY), LONG_URL, "#123456");
  await expect(
    agentMessage.locator(`[data-pr-identity="${OWNER}/${REPO}#${CODE_PR_NUMBER}"]`),
  ).toHaveCount(0);
  await expect(agentMessage.getByTestId("chat-pr-card")).toHaveCount(4);
  return { userBubble, agentMessage, agentCore, releaseCard };
}

async function expectKeyboardOrTouchOpen(page: Page, card: Locator, mobile: boolean) {
  await page.context().route("https://github.com/**", (route) =>
    route.fulfill({
      status: 200,
      contentType: "text/html",
      body: "<html><body>PR destination</body></html>",
    }),
  );
  if (mobile) {
    const popupPromise = page.waitForEvent("popup");
    await card.tap();
    const popup = await popupPromise;
    await popup.waitForLoadState("domcontentloaded");
    expect(popup.url()).toBe(CORE_URL);
    await popup.close();
    return;
  }
  await card.focus();
  await expect(card).toBeFocused();
  const popupPromise = page.waitForEvent("popup");
  await card.press("Enter");
  const popup = await popupPromise;
  await popup.waitForLoadState("domcontentloaded");
  expect(popup.url()).toBe(CORE_URL);
  await popup.close();
}

async function expectMobileWrapping(page: Page, agentMessage: Locator, coreCard: Locator) {
  const longCard = cardByIdentity(agentMessage, LONG_IDENTITY);
  await longCard.scrollIntoViewIfNeeded();
  const metrics = await longCard.evaluate((card) => {
    const repository = card.querySelector('[data-testid="chat-pr-card-repository"]');
    if (!repository) return null;
    const range = document.createRange();
    range.selectNodeContents(repository);
    const cardRect = card.getBoundingClientRect();
    return {
      repositoryLineCount: range.getClientRects().length,
      overflow: card.scrollWidth > card.clientWidth + 1,
      viewportWidth: window.innerWidth,
      cardRight: cardRect.right,
      documentOverflow:
        document.documentElement.scrollWidth > document.documentElement.clientWidth + 1,
    };
  });
  expect(metrics).not.toBeNull();
  expect(metrics!.repositoryLineCount).toBeGreaterThan(1);
  expect(metrics!.overflow).toBe(false);
  expect(metrics!.cardRight).toBeLessThanOrEqual(metrics!.viewportWidth + 1);
  expect(metrics!.documentOverflow).toBe(false);

  await coreCard.scrollIntoViewIfNeeded();
  const tapTarget = await coreCard.evaluate((card) => {
    const state = card.querySelector('[data-testid="chat-pr-card-state"]');
    const checks = card.querySelector('[data-testid="chat-pr-card-checks"]');
    if (!state || !checks) return null;
    const cardRect = card.getBoundingClientRect();
    const inside = (element: Element) => {
      const rect = element.getBoundingClientRect();
      return (
        rect.left >= cardRect.left - 1 &&
        rect.right <= cardRect.right + 1 &&
        rect.top >= cardRect.top - 1 &&
        rect.bottom <= cardRect.bottom + 1
      );
    };
    const hitsAnchor = (element: Element) => {
      const rect = element.getBoundingClientRect();
      const target = document.elementFromPoint(
        rect.left + rect.width / 2,
        rect.top + rect.height / 2,
      );
      return target?.closest("a") === card;
    };
    return {
      inside: inside(state) && inside(checks),
      hit: hitsAnchor(state) && hitsAnchor(checks),
      height: cardRect.height,
    };
  });
  expect(tapTarget).not.toBeNull();
  expect(tapTarget!.inside).toBe(true);
  expect(tapTarget!.hit).toBe(true);
  expect(tapTarget!.height).toBeGreaterThanOrEqual(44);
}

export async function verifyChatPrCards({
  page,
  apiClient,
  seedData,
  mobile,
}: ChatPrCardsFixtures) {
  await seedProviderFixtures(apiClient, seedData);
  const { taskId, sessionId } = await createCardTask(apiClient, seedData);

  const gateway = watchWs(page);
  const sessionSubscriptionsReady = Promise.all([
    gateway.waitForResponse("session.subscribe", {
      requestWhere: (payload) => payload.session_id === sessionId,
    }),
    gateway.waitForResponse("session.conversation.subscribe", {
      requestWhere: (payload) => payload.session_id === sessionId,
    }),
  ]);
  const releaseInfo = waitForHttp(
    page,
    "GET",
    new RegExp(`/api/v1/github/prs/${OWNER}/${REPO}/${RELEASE_PR_NUMBER}/info$`),
    { timeout: 30_000 },
  );
  const failedInfo = waitForHttp(
    page,
    "GET",
    new RegExp(`/api/v1/github/prs/${OWNER}/${REPO}/${FAILED_PR_NUMBER}/info$`),
    { timeout: 30_000 },
  );

  await page.goto(`/t/${taskId}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await sessionSubscriptionsReady;

  const now = Date.now();
  const userAdded = gateway.waitForEvent("session.message.added", {
    where: (payload) =>
      payload.session_id === sessionId &&
      payload.author_type === "user" &&
      typeof payload.content === "string" &&
      payload.content.includes(USER_MARKER),
  });
  await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    authorType: "user",
    content: USER_CONTENT,
    ...completedTurn(new Date(now - 1_000).toISOString()),
  });
  await userAdded;
  await expect(
    session.activeChat().getByTestId("user-message-bubble").filter({ hasText: USER_MARKER }),
  ).toBeVisible({ timeout: 30_000 });

  const messageAdded = gateway.waitForEvent("session.message.added", {
    where: (payload) =>
      payload.session_id === sessionId &&
      payload.author_type === "agent" &&
      typeof payload.content === "string" &&
      payload.content.includes(AGENT_MARKER),
  });
  await apiClient.seedSessionMessage(sessionId, {
    type: "message",
    content: AGENT_CONTENT,
    ...completedTurn(new Date(now).toISOString()),
  });
  await messageAdded;
  await releaseInfo;
  await failedInfo;

  const live = await expectLiveCards(session);
  const offsets = await live.agentMessage.getByTestId("chat-pr-card").evaluateAll((cards) =>
    cards.flatMap((card) => {
      const repository = card.querySelector('[data-testid="chat-pr-card-repository"]');
      const title = card.querySelector('[data-testid="chat-pr-card-title"]');
      if (!repository || !title) return [];
      const range = document.createRange();
      range.selectNodeContents(title);
      return [
        Math.abs(range.getBoundingClientRect().left - repository.getBoundingClientRect().left),
      ];
    }),
  );
  expect(Math.max(...offsets)).toBeLessThanOrEqual(1);
  if (mobile) {
    await expectMobileWrapping(page, live.agentMessage, live.agentCore);
  }
  await expectKeyboardOrTouchOpen(page, live.agentCore, mobile);

  await page.reload();
  await session.waitForLoad();
  const replayed = await expectLiveCards(session);
  await expect(replayed.agentMessage.getByTestId("chat-pr-card")).toHaveCount(4);
  await expect(replayed.userBubble.getByTestId("chat-pr-card")).toHaveCount(1);
  if (mobile) {
    await expectMobileWrapping(page, replayed.agentMessage, replayed.agentCore);
  }
}
