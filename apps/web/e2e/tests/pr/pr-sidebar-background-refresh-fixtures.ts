import type { Page, TestInfo, WebSocketRoute } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";

/**
 * Fixtures for the sidebar PR background-refresh specs. Two tasks are enough:
 * one keeps the route active, the other stays unopened so its row can only be
 * updated by the shared task-status-summary projection.
 */
export const PR_SIDEBAR_REFRESH = {
  navigationTitle: "PR background refresh navigation",
  targetTitle: "PR background refresh target",
  owner: "kandev-e2e",
  repo: "sidebar-background-refresh",
  prNumber: 4733,
  headBranch: "feature/background-refresh",
  headSHA: "sidebar-review-head",
  commentBody: "This review note stays after the request is removed.",
  requestedReviewers: [
    { login: "alice-reviewer", type: "user" },
    { login: "platform-team", type: "team" },
  ],
} as const;

export type PRSidebarRefreshSeed = {
  navigationTaskId: string;
  targetTaskId: string;
};

export type PRSidebarRefreshState = "open" | "merged";

type GatewayFrame = {
  action?: string;
  payload?: Record<string, unknown>;
};

/** Record outbound gateway frames so a spec can reject an unneeded sync. */
export function recordGatewayFrames(page: Page) {
  const sent: GatewayFrame[] = [];
  page.on("websocket", (socket) => {
    if (!socket.url().endsWith("/ws")) return;
    socket.on("framesent", (event) => {
      const text =
        typeof event.payload === "string"
          ? event.payload
          : new TextDecoder("utf-8", { fatal: false }).decode(event.payload);
      try {
        const frame = JSON.parse(text) as GatewayFrame;
        if (frame && typeof frame === "object") sent.push(frame);
      } catch {
        // Terminal and preview sockets carry binary traffic; ignore it.
      }
    });
  });
  return {
    reset(): void {
      sent.length = 0;
    },
    syncRequestsFor(taskId: string): GatewayFrame[] {
      return sent.filter(
        (frame) => frame.action === "github.task_pr.sync" && frame.payload?.task_id === taskId,
      );
    },
  };
}

type TaskPRFrame = {
  action?: string;
  payload?: { task_id?: string };
};

function parseTaskPRFrame(message: string | Buffer): TaskPRFrame | null {
  const text =
    typeof message === "string"
      ? message
      : new TextDecoder("utf-8", { fatal: false }).decode(message);
  try {
    const frame = JSON.parse(text) as TaskPRFrame;
    return frame && typeof frame === "object" ? frame : null;
  } catch {
    return null;
  }
}

/**
 * Hold the target task's sync request and full PR updates while the entry
 * indicator renders from the task summary. Summary updates stay live.
 */
export async function holdTaskPRSync(page: Page, targetTaskId: string) {
  let holding = true;
  let heldResolve: ((frame: TaskPRFrame) => void) | undefined;
  const firstHeld = new Promise<TaskPRFrame>((resolve) => {
    heldResolve = resolve;
  });
  const held: Array<{ message: string | Buffer; destination: WebSocketRoute }> = [];

  await page.routeWebSocket(/\/ws(?:\?.*)?$/, (client) => {
    const server = client.connectToServer();
    client.onMessage((message) => {
      const frame = parseTaskPRFrame(message);
      if (
        holding &&
        frame?.action === "github.task_pr.sync" &&
        frame.payload?.task_id === targetTaskId
      ) {
        held.push({ message, destination: server });
        heldResolve?.(frame);
        return;
      }
      server.send(message);
    });
    server.onMessage((message) => {
      if (!holding || typeof message !== "string") {
        client.send(message);
        return;
      }
      const forwarded: string[] = [];
      for (const part of message.split("\n")) {
        const frame = parseTaskPRFrame(part);
        if (frame?.action === "github.task_pr.updated" && frame.payload?.task_id === targetTaskId) {
          held.push({ message: part, destination: client });
        } else {
          forwarded.push(part);
        }
      }
      if (forwarded.length > 0) client.send(forwarded.join("\n"));
    });
  });

  return {
    waitForRequest(): Promise<TaskPRFrame> {
      return firstHeld;
    },
    release(): void {
      holding = false;
      for (const { destination, message } of held.splice(0)) destination.send(message);
    },
  };
}

function prPayload(
  targetTaskId: string,
  state: PRSidebarRefreshState,
  reviewState = state === "merged" ? "" : "pending",
  pendingReviewCount = state === "merged" ? 0 : PR_SIDEBAR_REFRESH.requestedReviewers.length,
) {
  const merged = state === "merged";
  return {
    task_id: targetTaskId,
    owner: PR_SIDEBAR_REFRESH.owner,
    repo: PR_SIDEBAR_REFRESH.repo,
    pr_number: PR_SIDEBAR_REFRESH.prNumber,
    pr_url: `https://github.test/${PR_SIDEBAR_REFRESH.owner}/${PR_SIDEBAR_REFRESH.repo}/pull/${PR_SIDEBAR_REFRESH.prNumber}`,
    pr_title: "Sidebar background refresh PR",
    head_branch: PR_SIDEBAR_REFRESH.headBranch,
    head_sha: PR_SIDEBAR_REFRESH.headSHA,
    base_branch: "main",
    author_login: "test-user",
    state,
    review_state: reviewState,
    checks_state: "success",
    mergeable_state: merged ? "clean" : "blocked",
    review_count: 0,
    pending_review_count: pendingReviewCount,
    required_reviews: 0,
    checks_total: 1,
    checks_passing: 1,
    unresolved_review_threads: 1,
  } as const;
}

export async function seedPRSidebarBackgroundRefresh(
  apiClient: ApiClient,
  seedData: SeedData,
): Promise<PRSidebarRefreshSeed> {
  await apiClient.mockGitHubReset();
  await apiClient.mockGitHubSetUser("test-user");
  const stepOptions = {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  };
  const navigation = await apiClient.seedTask(
    seedData.workspaceId,
    PR_SIDEBAR_REFRESH.navigationTitle,
    stepOptions,
  );
  const target = await apiClient.seedTask(
    seedData.workspaceId,
    PR_SIDEBAR_REFRESH.targetTitle,
    stepOptions,
  );
  for (const taskId of [navigation.task_id, target.task_id]) {
    await apiClient.seedTaskSession(taskId, {
      state: "WAITING_FOR_INPUT",
      agentProfileId: seedData.agentProfileId,
    });
  }
  const seed = { navigationTaskId: navigation.task_id, targetTaskId: target.task_id };
  const pr = prPayload(seed.targetTaskId, "open");
  await apiClient.mockGitHubAddPRs([
    {
      number: pr.pr_number,
      title: pr.pr_title,
      html_url: pr.pr_url,
      state: pr.state,
      head_branch: pr.head_branch,
      head_sha: pr.head_sha,
      base_branch: pr.base_branch,
      author_login: pr.author_login,
      repo_owner: pr.owner,
      repo_name: pr.repo,
      mergeable_state: pr.mergeable_state,
    },
  ]);
  await publishPRSidebarReviewUpdate(apiClient, seedData, seed, true);
  return seed;
}

/** Publish a newer provider status for the unopened target task. */
export async function publishPRSidebarBackgroundRefresh(
  apiClient: ApiClient,
  seedData: SeedData,
  seed: PRSidebarRefreshSeed,
  state: PRSidebarRefreshState,
): Promise<void> {
  await apiClient.mockGitHubAssociateTaskPR({
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    ...prPayload(seed.targetTaskId, state),
  });
}

/** Publish a review-only mutation while preserving the PR head, state, and CI. */
export async function publishPRSidebarReviewUpdate(
  apiClient: ApiClient,
  seedData: SeedData,
  seed: PRSidebarRefreshSeed,
  hasRequests: boolean,
): Promise<void> {
  await apiClient.mockGitHubSeedPRFeedback({
    owner: PR_SIDEBAR_REFRESH.owner,
    repo: PR_SIDEBAR_REFRESH.repo,
    pr_number: PR_SIDEBAR_REFRESH.prNumber,
    checks: [{ name: "unit", status: "completed", conclusion: "success" }],
    reviews: [],
    requested_reviewers: hasRequests ? [...PR_SIDEBAR_REFRESH.requestedReviewers] : [],
    comments: [
      {
        id: 1,
        author: "alice-reviewer",
        body: PR_SIDEBAR_REFRESH.commentBody,
        path: "src/reviewed.ts",
        line: 12,
        comment_type: "review",
      },
    ],
  });
  await apiClient.mockGitHubAssociateTaskPR({
    workspace_id: seedData.workspaceId,
    repository_id: seedData.repositoryId,
    ...prPayload(
      seed.targetTaskId,
      "open",
      hasRequests ? "pending" : "",
      hasRequests ? PR_SIDEBAR_REFRESH.requestedReviewers.length : 0,
    ),
  });
}

export async function capturePRSidebarRefreshScreenshot(
  page: Page,
  testInfo: TestInfo,
  name: string,
): Promise<string> {
  const path = testInfo.outputPath(name);
  await page.screenshot({ path });
  await testInfo.attach(name, { path, contentType: "image/png" });
  return path;
}
