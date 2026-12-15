import { expect, type Locator, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { SessionPage } from "../../pages/session-page";

const OWNER = "kdlbs";
const REPO = "kandev";
const CORE_PR_NUMBER = 5890;
const RELEASE_PR_NUMBER = 5891;
const FAILED_PR_NUMBER = 5892;
const CODE_PR_NUMBER = 5893;
const CLOSED_PR_NUMBER = 5894;
const CORE_URL = `https://github.com/${OWNER}/${REPO}/pull/${CORE_PR_NUMBER}`;
const RELEASE_URL = `https://github.com/${OWNER}/${REPO}/pull/${RELEASE_PR_NUMBER}`;
const FAILED_URL = `https://github.com/${OWNER}/${REPO}/pull/${FAILED_PR_NUMBER}`;
const CODE_URL = `https://github.com/${OWNER}/${REPO}/pull/${CODE_PR_NUMBER}`;
const CLOSED_URL = `https://github.com/${OWNER}/${REPO}/pull/${CLOSED_PR_NUMBER}`;
const CORE_HEAD_SHA = "chat-pr-cards-core-head";
const LONG_OWNER = "verylongorganizationnamewithseveralwords";
const LONG_REPO = "verylongrepositorynamewithseveralwords";
const LONG_URL = `https://github.com/${LONG_OWNER}/${LONG_REPO}/pull/123456`;
const LONG_IDENTITY = `${LONG_OWNER}/${LONG_REPO}#123456`;
const CORE_IDENTITY = `${OWNER}/${REPO}#${CORE_PR_NUMBER}`;
const RELEASE_IDENTITY = `${OWNER}/${REPO}#${RELEASE_PR_NUMBER}`;
const FAILED_IDENTITY = `${OWNER}/${REPO}#${FAILED_PR_NUMBER}`;
const CLOSED_IDENTITY = `${OWNER}/${REPO}#${CLOSED_PR_NUMBER}`;
const AGENT_MARKER = "Both PRs are ready for review.";
const USER_MARKER = "User context for the PR cards.";
const NEUTRAL_ICON = /text-muted-foreground/;

type RgbColor = { r: number; g: number; b: number };

function channelLuminance(value: number): number {
  const scaled = value / 255;
  return scaled <= 0.04045 ? scaled / 12.92 : ((scaled + 0.055) / 1.055) ** 2.4;
}

function relativeLuminance({ r, g, b }: RgbColor): number {
  return 0.2126 * channelLuminance(r) + 0.7152 * channelLuminance(g) + 0.0722 * channelLuminance(b);
}

function hueDegrees({ r, g, b }: RgbColor): number {
  const max = Math.max(r, g, b);
  const min = Math.min(r, g, b);
  if (max === min) return 0;
  const delta = max - min;
  let sector: number;
  if (max === r) sector = ((g - b) / delta) % 6;
  else if (max === g) sector = (b - r) / delta + 2;
  else sector = (r - g) / delta + 4;
  const degrees = sector * 60;
  return degrees < 0 ? degrees + 360 : degrees;
}

function hueDistance(first: RgbColor, second: RgbColor): number {
  const difference = Math.abs(hueDegrees(first) - hueDegrees(second)) % 360;
  return Math.min(difference, 360 - difference);
}

async function computedColorRgb(locator: Locator): Promise<RgbColor> {
  return locator.evaluate((element) => {
    const canvas = document.createElement("canvas");
    canvas.width = 1;
    canvas.height = 1;
    const context = canvas.getContext("2d");
    if (!context) throw new Error("canvas 2d context unavailable");
    context.fillStyle = getComputedStyle(element).color;
    context.fillRect(0, 0, 1, 1);
    const [r, g, b] = context.getImageData(0, 0, 1, 1).data;
    return { r, g, b };
  });
}

type ChatPrCardsFixtures = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  mobile: boolean;
  prCapture?: PrAssetCapture;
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
      state: "merged",
      head_branch: "feat/release-cards",
      base_branch: "main",
      author_login: "test-user",
      repo_owner: OWNER,
      repo_name: REPO,
    },
    {
      number: CLOSED_PR_NUMBER,
      title: "Closed in provider",
      state: "closed",
      head_branch: "feat/closed-cards",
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
  `Closed: [Closed PR](${CLOSED_URL}).`,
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

function coreTaskPR(seedData: SeedData, taskId: string) {
  return {
    workspace_id: seedData.workspaceId,
    task_id: taskId,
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
  };
}

type CoreTaskPRUpdate = Partial<Parameters<ApiClient["mockGitHubAssociateTaskPR"]>[0]>;

async function updateCoreTaskPR(args: {
  gateway: ReturnType<typeof watchWs>;
  apiClient: ApiClient;
  seedData: SeedData;
  taskId: string;
  update: CoreTaskPRUpdate;
}) {
  const { gateway, apiClient, seedData, taskId, update } = args;
  const updated = gateway.waitForEvent("github.task_pr.updated", {
    where: (payload) =>
      payload.task_id === taskId &&
      payload.state === (update.state ?? "open") &&
      payload.checks_state === (update.checks_state ?? ""),
  });
  await apiClient.mockGitHubAssociateTaskPR({ ...coreTaskPR(seedData, taskId), ...update });
  await updated;
}

type CoreCardExpectation = {
  stateLabel: string;
  iconClass: RegExp;
  badgeClass: RegExp;
  badgeNeutral: boolean;
  checksLabel: string;
  accentClass: RegExp | null;
  ciCorner: string | null;
};

const CORE_OPEN_RUNNING: CoreCardExpectation = {
  stateLabel: "Open",
  iconClass: /text-yellow-500/,
  badgeClass: /bg-muted/,
  badgeNeutral: true,
  checksLabel: "Checks running",
  accentClass: /text-yellow-500/,
  ciCorner: "pr-ci-bubble-in-progress",
};

const CORE_OPEN_AWAITING_REVIEW: CoreCardExpectation = {
  stateLabel: "Open",
  iconClass: /text-sky-400/,
  badgeClass: /bg-muted/,
  badgeNeutral: true,
  checksLabel: "Checks passed",
  accentClass: /text-green-500/,
  ciCorner: null,
};

const CORE_OPEN_FAILED: CoreCardExpectation = {
  stateLabel: "Open",
  iconClass: /text-red-500/,
  badgeClass: /bg-muted/,
  badgeNeutral: true,
  checksLabel: "Checks failed",
  accentClass: /text-red-500/,
  ciCorner: "pr-ci-bubble-failed",
};

const CORE_MERGED_FAILED: CoreCardExpectation = {
  stateLabel: "Merged",
  iconClass: /text-purple-500/,
  badgeClass: /bg-purple-500\/15/,
  badgeNeutral: false,
  checksLabel: "Checks failed",
  accentClass: /text-red-500/,
  ciCorner: null,
};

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
    ...coreTaskPR(seedData, task.id),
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
  await expect(card.locator("svg").first()).toHaveClass(NEUTRAL_ICON);
  await expect(card.getByTestId("chat-pr-card-title")).toHaveCount(0);
  await expect(card.getByTestId("chat-pr-card-state")).toHaveCount(0);
  await expect(card.getByTestId("chat-pr-card-checks")).toHaveCount(0);
  await expect(card.getByTestId("chat-pr-card-checks-accent")).toHaveCount(0);
}

async function expectCoreCard(card: Locator, expected: CoreCardExpectation) {
  await expect(card.locator("svg").first(), "PR icon color").toHaveClass(expected.iconClass);
  const state = card.getByTestId("chat-pr-card-state");
  await expect(state).toHaveText(expected.stateLabel);
  await expect(state).toHaveClass(expected.badgeClass);
  if (expected.badgeNeutral) {
    await expect(state).not.toHaveClass(/(purple|red)-500/);
  } else {
    await expect(state).not.toHaveClass(/bg-muted/);
  }
  await expect(card.getByTestId("chat-pr-card-checks")).toHaveText(expected.checksLabel);
  if (expected.accentClass) {
    await expect(card.getByTestId("chat-pr-card-checks-accent")).toHaveClass(expected.accentClass);
  } else {
    await expect(card.getByTestId("chat-pr-card-checks-accent")).toHaveCount(0);
  }
  if (expected.ciCorner) {
    await expect(card.getByTestId(expected.ciCorner)).toBeVisible();
  } else {
    await expect(card.getByTestId("pr-ci-bubble-in-progress")).toHaveCount(0);
    await expect(card.getByTestId("pr-ci-bubble-failed")).toHaveCount(0);
  }
}

async function expectProviderTerminalCard(
  card: Locator,
  expected: {
    url: string;
    title: string;
    stateLabel: string;
    iconClass: RegExp;
    badgeClasses: RegExp[];
  },
) {
  await expect(card).toHaveAttribute("href", expected.url);
  await expect(card.getByTestId("chat-pr-card-title")).toHaveText(expected.title, {
    timeout: 30_000,
  });
  await expect(card.locator("svg").first(), "provider PR icon color").toHaveClass(
    expected.iconClass,
  );
  const state = card.getByTestId("chat-pr-card-state");
  await expect(state).toHaveText(expected.stateLabel);
  for (const badgeClass of expected.badgeClasses) {
    await expect(state).toHaveClass(badgeClass);
  }
  await expect(state).not.toHaveClass(/bg-muted/);
  await expect(card.getByTestId("chat-pr-card-checks")).toHaveCount(0);
  await expect(card.getByTestId("chat-pr-card-checks-accent")).toHaveCount(0);
}

async function expectLiveCards(
  session: SessionPage,
  coreExpectation: CoreCardExpectation = CORE_OPEN_RUNNING,
) {
  const chat = session.activeChat();
  const userBubble = chat.getByTestId("user-message-bubble").filter({ hasText: USER_MARKER });
  await expect(userBubble).toBeVisible({ timeout: 30_000 });
  await expect(userBubble.getByTestId("chat-pr-card")).toHaveCount(1);
  const userCore = cardByIdentity(userBubble, CORE_IDENTITY);
  await expect(userCore).toHaveAttribute("href", CORE_URL);
  await expect(userCore.getByTestId("chat-pr-card-title")).toHaveText("Core PR", {
    timeout: 30_000,
  });
  await expectCoreCard(userCore, coreExpectation);

  const agentMessage = chat
    .getByTestId("agent-message-highlight")
    .filter({ hasText: AGENT_MARKER })
    .last();
  await expect(agentMessage).toBeVisible({ timeout: 30_000 });
  await expect(agentMessage.getByTestId("chat-pr-card")).toHaveCount(5);
  const identities = await agentMessage
    .getByTestId("chat-pr-card")
    .evaluateAll((cards) => cards.map((card) => card.getAttribute("data-pr-identity")));
  expect(identities).toEqual([
    CORE_IDENTITY,
    RELEASE_IDENTITY,
    CLOSED_IDENTITY,
    FAILED_IDENTITY,
    LONG_IDENTITY,
  ]);

  const agentCore = cardByIdentity(agentMessage, CORE_IDENTITY);
  await expect(agentCore).toHaveAttribute("href", CORE_URL);
  await expect(agentCore.getByTestId("chat-pr-card-title")).toHaveText("Core PR", {
    timeout: 30_000,
  });
  await expectCoreCard(agentCore, coreExpectation);

  const releaseCard = cardByIdentity(agentMessage, RELEASE_IDENTITY);
  await expectProviderTerminalCard(releaseCard, {
    url: RELEASE_URL,
    title: "Release highlights",
    stateLabel: "Merged",
    iconClass: /text-purple-500/,
    badgeClasses: [/bg-purple-500\/15/, /text-purple-700/, /dark:text-purple-300/],
  });
  const closedCard = cardByIdentity(agentMessage, CLOSED_IDENTITY);
  await expectProviderTerminalCard(closedCard, {
    url: CLOSED_URL,
    title: "Closed in provider",
    stateLabel: "Closed",
    iconClass: /text-red-500/,
    badgeClasses: [/bg-red-500\/15/, /text-red-700/, /dark:text-red-300/],
  });

  await expectCardIdentityOnly(
    cardByIdentity(agentMessage, FAILED_IDENTITY),
    FAILED_URL,
    `#${FAILED_PR_NUMBER}`,
  );
  await expectCardIdentityOnly(cardByIdentity(agentMessage, LONG_IDENTITY), LONG_URL, "#123456");
  await expect(
    agentMessage.locator(`[data-pr-identity="${OWNER}/${REPO}#${CODE_PR_NUMBER}"]`),
  ).toHaveCount(0);
  await expect(agentMessage.getByTestId("chat-pr-card")).toHaveCount(5);
  return { userBubble, agentMessage, agentCore, releaseCard, closedCard };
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

async function expectBothThemes(
  page: Page,
  agentMessage: Locator,
  mobile: boolean,
  prCapture?: PrAssetCapture,
) {
  const badgeColors: Record<"merged" | "closed", Partial<Record<"light" | "dark", RgbColor>>> = {
    merged: {},
    closed: {},
  };
  for (const theme of ["light", "dark"] as const) {
    await page.evaluate((value) => {
      document.documentElement.classList.remove("light", "dark");
      document.documentElement.classList.add(value);
    }, theme);
    const core = cardByIdentity(agentMessage, CORE_IDENTITY);
    const release = cardByIdentity(agentMessage, RELEASE_IDENTITY);
    const closed = cardByIdentity(agentMessage, CLOSED_IDENTITY);
    await expect(core.getByTestId("chat-pr-card-state")).toHaveText("Open");
    await expect(core.getByTestId("chat-pr-card-checks")).toHaveText("Checks running");
    const mergedBadge = release.getByTestId("chat-pr-card-state");
    await expect(mergedBadge).toHaveText("Merged");
    badgeColors.merged[theme] = await computedColorRgb(mergedBadge);
    const closedBadge = closed.getByTestId("chat-pr-card-state");
    await expect(closedBadge).toHaveText("Closed");
    badgeColors.closed[theme] = await computedColorRgb(closedBadge);
    if (prCapture) {
      await prCapture.screenshot(`${mobile ? "mobile" : "desktop"}-ui-01-${theme}`, {
        caption: `Chat PR card status colors (${theme} theme)`,
      });
    }
  }

  const mergedLight = badgeColors.merged.light!;
  const mergedDark = badgeColors.merged.dark!;
  const closedLight = badgeColors.closed.light!;
  const closedDark = badgeColors.closed.dark!;
  expect(mergedLight).not.toEqual(mergedDark);
  expect(closedLight).not.toEqual(closedDark);
  expect(relativeLuminance(mergedDark)).toBeGreaterThan(relativeLuminance(mergedLight));
  expect(relativeLuminance(closedDark)).toBeGreaterThan(relativeLuminance(closedLight));
  expect(hueDistance(mergedLight, closedLight)).toBeGreaterThan(45);
  expect(hueDistance(mergedDark, closedDark)).toBeGreaterThan(45);
}

export async function verifyChatPrCards({
  page,
  apiClient,
  seedData,
  mobile,
  prCapture,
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
  const closedInfo = waitForHttp(
    page,
    "GET",
    new RegExp(`/api/v1/github/prs/${OWNER}/${REPO}/${CLOSED_PR_NUMBER}/info$`),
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
  await closedInfo;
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
  await expectBothThemes(page, live.agentMessage, mobile, prCapture);
  await expectKeyboardOrTouchOpen(page, live.agentCore, mobile);

  await updateCoreTaskPR({
    gateway,
    apiClient,
    seedData,
    taskId,
    update: {
      state: "open",
      checks_state: "success",
      checks_total: 2,
      checks_passing: 2,
      review_state: "pending",
      pending_review_count: 1,
    },
  });
  await expectLiveCards(session, CORE_OPEN_AWAITING_REVIEW);

  await updateCoreTaskPR({
    gateway,
    apiClient,
    seedData,
    taskId,
    update: {
      state: "open",
      checks_state: "failure",
      checks_total: 2,
      checks_passing: 0,
      review_state: "",
    },
  });
  await expectLiveCards(session, CORE_OPEN_FAILED);

  await updateCoreTaskPR({
    gateway,
    apiClient,
    seedData,
    taskId,
    update: {
      state: "merged",
      merged_at: new Date().toISOString(),
      checks_state: "failure",
      checks_total: 2,
      checks_passing: 0,
      review_state: "",
    },
  });
  await expectLiveCards(session, CORE_MERGED_FAILED);

  const replayReleaseInfo = waitForHttp(
    page,
    "GET",
    new RegExp(`/api/v1/github/prs/${OWNER}/${REPO}/${RELEASE_PR_NUMBER}/info$`),
    { timeout: 30_000 },
  );
  const replayClosedInfo = waitForHttp(
    page,
    "GET",
    new RegExp(`/api/v1/github/prs/${OWNER}/${REPO}/${CLOSED_PR_NUMBER}/info$`),
    { timeout: 30_000 },
  );
  await page.reload();
  await session.waitForLoad();
  await Promise.all([replayReleaseInfo, replayClosedInfo]);
  const replayed = await expectLiveCards(session, CORE_MERGED_FAILED);
  await expect(replayed.agentMessage.getByTestId("chat-pr-card")).toHaveCount(5);
  await expect(replayed.userBubble.getByTestId("chat-pr-card")).toHaveCount(1);
  if (mobile) {
    await expectMobileWrapping(page, replayed.agentMessage, replayed.agentCore);
  }
}
