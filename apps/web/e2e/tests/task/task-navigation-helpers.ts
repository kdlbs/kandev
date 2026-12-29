import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import { switchMobileTaskView } from "../../helpers/mobile-task-views";
import { randomUUID } from "node:crypto";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import { resetSeedRepositoryCheckout } from "../../helpers/seed-repository-checkout";
import type { BackendContext } from "../../fixtures/backend";
import type { ApiClient } from "../../helpers/api-client";
import { GitHelper, makeGitEnv, createStandardProfile } from "../../helpers/git-helper";
import {
  routeNavigationResponses,
  type NavigationResponseGate,
} from "../../helpers/navigation-response-hold";
import { SessionPage } from "../../pages/session-page";
import { waitForSessionDone, waitForSessionGitHydration } from "../../helpers/session";
import { watchWs } from "../../helpers/causal-waits";
import { workspaceInventoryRevision } from "../../../components/task/file-browser-repository-labels";
import type { AppState } from "../../../lib/state/store";
import type { StoreApi } from "zustand";

export const AVAILABLE = "navigation-available";
export const HELD = "navigation-held";
export const ROOT_FILE = "navigation-root.ts";

type NavigationTaskOptions = {
  executorProfileId?: string;
  withRepository?: boolean;
};

async function waitForTreeResponse(
  gate: NavigationResponseGate,
  requestOffset: number,
  sessionId: string,
  path: string,
) {
  await expect
    .poll(
      () =>
        gate.requests
          .slice(requestOffset)
          .some(
            (request) =>
              request.action === "workspace.tree.get" &&
              request.payload.session_id === sessionId &&
              request.payload.path === path &&
              request.deliveredAt !== undefined,
          ),
      { timeout: 15_000, intervals: [100, 250, 500] },
    )
    .toBe(true);
}

export function seedNavigationBranch(backend: BackendContext, baselineOID: string) {
  const git = new GitHelper(
    path.join(backend.tmpDir, "repos", "e2e-repo"),
    makeGitEnv(backend.tmpDir),
  );
  const branch = `e2e-navigation-${randomUUID()}`;
  const worktreePath = path.join(backend.tmpDir, branch);
  git.exec(`git worktree add -b ${branch} "${worktreePath}" ${baselineOID}`);
  const branchGit = new GitHelper(worktreePath, makeGitEnv(backend.tmpDir));
  try {
    for (const file of [ROOT_FILE, `${AVAILABLE}/available.ts`, `${HELD}/held.ts`])
      branchGit.createFile(file, "export const navigationFixture = true;\n");
    branchGit.stageAll();
    if (branchGit.exec("git status --short").trim())
      branchGit.commit("seed navigation responsiveness");
    branchGit.exec(`git push origin ${branch}`);
  } finally {
    git.exec(`git worktree remove --force "${worktreePath}"`);
  }
  return branch;
}

export async function seedNavigationTasks(
  api: ApiClient,
  seed: SeedData,
  backend: BackendContext,
  { executorProfileId, withRepository = true }: NavigationTaskOptions = {},
) {
  if (withRepository) resetSeedRepositoryCheckout(seed, backend.tmpDir);
  const branch = withRepository
    ? seedNavigationBranch(backend, seed.repositoryBaselineOID)
    : undefined;
  const profile = await createStandardProfile(api, "navigation-responsiveness");
  const tasks = [];
  for (const suffix of ["A", "B"]) {
    const task = await api.createTaskWithAgent(
      seed.workspaceId,
      `Navigation ${suffix}`,
      profile.id,
      {
        description: "/e2e:simple-message",
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        ...(branch
          ? { repositories: [{ repository_id: seed.repositoryId, base_branch: branch }] }
          : {}),
        executor_profile_id: executorProfileId ?? seed.worktreeExecutorProfileId,
      },
    );
    tasks.push(task);
    // Local executor sessions share the checkout's Git index, so finish each
    // branch checkout before launching the next session.
    await waitForSessionDone(
      api,
      task.id,
      task.session_id!,
      "Navigation fixture turn settled",
      30_000,
    );
  }
  return tasks;
}

export async function exposeNavigationStore(page: Page) {
  await page.addInitScript(() => {
    (window as Window & { __KANDEV_E2E_EXPOSE_STORE__?: boolean }).__KANDEV_E2E_EXPOSE_STORE__ =
      true;
  });
}

export async function saveExpandedPaths(
  page: Page,
  sessionId: string,
  paths: string[],
  mobile = false,
) {
  const browserState = await page.evaluate(
    ({ sessionId, mobile }) => {
      const state = (
        window as Window & { __KANDEV_E2E_STORE__: StoreApi<AppState> }
      ).__KANDEV_E2E_STORE__.getState();
      const env = mobile ? sessionId : (state.environmentIdBySessionId[sessionId] ?? sessionId);
      const worktreeCount =
        state.sessionWorktreesBySessionId.itemsBySessionId[sessionId]?.length ?? 0;
      const worktrees = state.taskSessions.items[sessionId]?.worktrees ?? [];
      const refresh = state.workspaceFilesRefresh.bySessionId[sessionId] ?? 0;
      return { env, worktreeCount, worktrees, refresh };
    },
    { sessionId, mobile },
  );
  const resetKey = `${browserState.env}:${browserState.worktreeCount}:${workspaceInventoryRevision(browserState.worktrees)}:${browserState.refresh}`;
  await page.evaluate(
    ({ resetKey, paths }) => {
      sessionStorage.setItem(`kandev.filesPanel.expanded.${resetKey}`, JSON.stringify(paths));
    },
    { resetKey, paths },
  );
}

export async function showNavigationFiles(page: Page, mobile: boolean, sessionId?: string) {
  if (mobile) {
    await switchMobileTaskView(page, "Files");
  } else {
    const session = new SessionPage(page);
    await session.waitForDockviewReady();
    if (!sessionId) throw new Error("A session ID is required to open desktop Files navigation");
    const sessionTab = session.sessionTabBySessionId(sessionId);
    await expect(sessionTab).toBeVisible();
    await sessionTab.click();
    await expect(session.activeChat()).toBeVisible();
    await session.waitForChatIdle();
    await expect(page.getByTestId("dockview-task-layout")).toHaveAttribute("aria-busy", "false");
    let previousGroups: string | null = null;
    await expect
      .poll(
        async () => {
          const currentGroups = await page.evaluate(() => {
            const layout = document.querySelector('[data-testid="dockview-task-layout"]');
            if (layout?.getAttribute("aria-busy") !== "false") return null;
            return JSON.stringify(
              Array.from(document.querySelectorAll(".dv-groupview")).map((element) => {
                const rect = element.getBoundingClientRect();
                return [
                  Math.round(rect.x),
                  Math.round(rect.y),
                  Math.round(rect.width),
                  Math.round(rect.height),
                ];
              }),
            );
          });
          const settled = currentGroups !== null && currentGroups === previousGroups;
          previousGroups = currentGroups;
          return settled;
        },
        { timeout: 15_000, message: "Dockview did not settle after session navigation" },
      )
      .toBe(true);
    await session.clickTab("Files");
    const filesTab = page.locator(".dv-tab:visible").filter({
      has: page.locator(".dv-default-tab").filter({ hasText: /^Files$/ }),
    });
    await expect(filesTab).toHaveClass(/dv-active-tab/, { timeout: 15_000 });
  }
  await expect(page.locator('[data-testid="files-panel"]:visible').first()).toBeVisible({
    timeout: 15_000,
  });
}

async function waitForNavigationCommitDiscovery(page: Page, sessionId: string) {
  // Initial commit discovery can activate Changes. Select Files after its read settles.
  await expect
    .poll(
      () =>
        page.evaluate((sessionId) => {
          const state = (
            window as Window & { __KANDEV_E2E_STORE__: StoreApi<AppState> }
          ).__KANDEV_E2E_STORE__.getState();
          const env = state.environmentIdBySessionId[sessionId] ?? sessionId;
          return {
            hasCommits: state.sessionCommits.byEnvironmentId[env] !== undefined,
            loading: state.sessionCommits.loading[env] === true,
          };
        }, sessionId),
      { timeout: 15_000, message: "Session commit discovery did not settle" },
    )
    .toMatchObject({ hasCommits: true, loading: false });
}

export async function selectNavigationTask(page: Page, title: string, mobile = false) {
  if (mobile) {
    await openPhoneTaskSwitcher(page);
    const sheet = page.getByRole("dialog", { name: "Tasks", exact: true });
    await sheet
      .getByTestId("sidebar-task-item")
      .filter({ has: page.getByText(title, { exact: true }) })
      .tap();
    await expect(sheet).not.toBeVisible();
  } else await new SessionPage(page).sidebarTaskItem(title).click();
}

export async function assertProgressiveNavigation(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  backend: BackendContext,
  mobile: boolean,
) {
  resetSeedRepositoryCheckout(seed, backend.tmpDir);
  const [a, b] = await seedNavigationTasks(api, seed, backend);
  const gate = await routeNavigationResponses(page);
  const initialRequestOffset = gate.requests.length;
  const ws = watchWs(page);
  await exposeNavigationStore(page);
  await page.clock.install();
  await page.goto(`/t/${a.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForChatIdle();
  await waitForSessionGitHydration(page, a.session_id!);
  await waitForNavigationCommitDiscovery(page, a.session_id!);
  await showNavigationFiles(page, mobile, a.session_id!);
  await waitForTreeResponse(gate, initialRequestOffset, a.session_id!, "");
  await expect(session.fileTreeNode(ROOT_FILE)).toBeVisible({ timeout: 15_000 });
  await saveExpandedPaths(page, a.session_id!, [AVAILABLE, HELD], mobile);
  gate.hold((r) => r.action === "workspace.tree.get" && r.payload.path === HELD);
  const reloadRequestOffset = gate.requests.length;
  const restoredCommits = ws.waitForResponse("session.git.commits", {
    requestWhere: (payload) => payload.session_id === a.session_id,
    where: (payload) => {
      const response = payload as { ready?: boolean; commits?: unknown };
      return response?.ready !== false && Array.isArray(response?.commits);
    },
  });
  await page.reload();
  if (!mobile) await session.waitForDockviewReady();
  await restoredCommits;
  await waitForSessionGitHydration(page, a.session_id!);
  await waitForNavigationCommitDiscovery(page, a.session_id!);
  await showNavigationFiles(page, mobile, a.session_id!);
  await expect.poll(() => gate.heldCount(), { timeout: 15_000 }).toBeGreaterThan(0);
  await waitForTreeResponse(gate, reloadRequestOffset, a.session_id!, "");
  await waitForTreeResponse(gate, reloadRequestOffset, a.session_id!, AVAILABLE);
  // This assertion is deliberately before release: an unfinished sibling cannot hide the root.
  await expect(session.fileTreeNode(ROOT_FILE)).toBeVisible({ timeout: 15_000 });
  await expect(session.fileTreeNode(`${AVAILABLE}/available.ts`)).toBeVisible({ timeout: 15_000 });
  const status = page
    .locator('[data-testid="files-panel"]:visible')
    .getByTestId("file-tree-refresh-status");
  const retry = status.getByRole("button", { name: "Retry", exact: true });
  // Keep the automatic retry timer paused until the Retry control starts a read.
  await page.clock.pauseAt(await page.evaluate(() => Date.now() + 1_000));
  try {
    const error = "temporary navigation folder failure";
    gate.release(error);
    await expect(status).toContainText(error, { timeout: 15_000 });
    await expect(session.fileTreeNode(`${AVAILABLE}/available.ts`)).toBeVisible({
      timeout: 15_000,
    });
    await expect(retry).toBeVisible();
    const retryRequestOffset = gate.requests.length;
    if (mobile) {
      const box = await retry.boundingBox();
      expect(box!.height).toBeGreaterThanOrEqual(44);
      expect(box!.width).toBeGreaterThanOrEqual(44);
      await retry.tap();
    } else await retry.click();
    await waitForTreeResponse(gate, retryRequestOffset, a.session_id!, HELD);
  } finally {
    await page.clock.resume();
  }
  await expect(session.fileTreeNode(`${HELD}/held.ts`)).toBeVisible({ timeout: 15_000 });
  await expect(status).toHaveCount(0);
  const taskBRequestOffset = gate.requests.length;
  await selectNavigationTask(page, b.title, mobile);
  await expect(page).toHaveURL(new RegExp(`/t/${b.id}(?:\\?sessionId=[^&]+)?$`));
  await session.waitForChatIdle();
  await waitForSessionGitHydration(page, b.session_id!);
  await waitForNavigationCommitDiscovery(page, b.session_id!);
  await showNavigationFiles(page, mobile, b.session_id!);
  await waitForTreeResponse(gate, taskBRequestOffset, b.session_id!, "");
  await expect(session.fileTreeNode(ROOT_FILE)).toBeVisible({ timeout: 15_000 });
  // Task A's environment-scoped tree cache remains available while returning from B.
  await selectNavigationTask(page, a.title, mobile);
  await expect(page).toHaveURL(new RegExp(`/t/${a.id}$`));
  await waitForSessionGitHydration(page, a.session_id!);
  await waitForNavigationCommitDiscovery(page, a.session_id!);
  await showNavigationFiles(page, mobile, a.session_id!);
  await expect(session.fileTreeNode(`${AVAILABLE}/available.ts`)).toBeVisible();
  if (mobile) {
    await session.fileTreeNodeActions(ROOT_FILE).tap();
    await expect(session.fileTreeTouchMenu()).toBeVisible();
    await page.keyboard.press("Escape");
    await session.fileTreeNode(ROOT_FILE).tap();
    await expect(page.getByTestId("mobile-file-viewer-panel")).toBeVisible();
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
  } else {
    await session.fileTreeNode(ROOT_FILE).dblclick();
    await expect(page.getByTestId("preview-tab-file-editor")).toBeVisible();
  }
  gate.release();
}
