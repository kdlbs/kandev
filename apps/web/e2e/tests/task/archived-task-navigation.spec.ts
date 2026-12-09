import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import {
  captureGatewayRequests,
  sessionLaunchRequests,
} from "../../helpers/archived-session-recovery";
import { SidebarFilterPopoverPage } from "../../pages/sidebar-filter-popover";
import { SessionPage } from "../../pages/session-page";
import {
  seedActiveConversation,
  seedArchivedConversations,
  seedEnvironmentConversation,
  selectArchivedSidebarView,
} from "./archived-task-navigation-helpers";

type GroupBounds = {
  left: number;
  right: number;
  top: number;
  width: number;
  height: number;
};

type SplitSnapshot = {
  orientation: string;
  rootColumnCount: number;
  rootSizes: number[];
  agentGroup: string | null;
  filesGroup: string | null;
  changesGroup: string | null;
  terminalGroup: string | null;
  agentBounds: GroupBounds | null;
  filesBounds: GroupBounds | null;
  rightColumnPreserved: boolean;
  panelIds: string[];
};

/** Read the live Dockview split placement and root proportions. */
async function dockviewSplitSnapshot(page: Page, sessionId: string) {
  return page.evaluate((currentSessionId) => {
    type GridNode =
      | { type: "branch"; data: GridNode[]; size: number }
      | { type: "leaf"; data: { views: string[] }; size: number };
    type Api = {
      getPanel: (id: string) => { group: { id: string; element?: HTMLElement } } | null;
      panels: Array<{ id: string }>;
      toJSON: () => { grid: { orientation: string; root: GridNode } };
    };
    const api = (window as unknown as { __dockviewApi__?: Api }).__dockviewApi__;
    if (!api) throw new Error("dockview api not exposed");
    const layout = api.toJSON();
    const root = layout.grid.root;
    const rootColumns: GridNode[] = root.type === "branch" ? root.data : [];
    const views = (node: GridNode): string[] =>
      node.type === "leaf" ? node.data.views : node.data.flatMap(views);
    const groupBounds = (panelId: string): GroupBounds | null => {
      const element = api.getPanel(panelId)?.group.element;
      if (!element) return null;
      const rect = element.getBoundingClientRect();
      return {
        left: Math.round(rect.left),
        right: Math.round(rect.right),
        top: Math.round(rect.top),
        width: Math.round(rect.width),
        height: Math.round(rect.height),
      };
    };
    return {
      orientation: layout.grid.orientation,
      rootColumnCount: rootColumns.length,
      rootSizes: rootColumns.map((column) => Math.round(column.size)),
      agentGroup: api.getPanel(`session:${currentSessionId}`)?.group.id ?? null,
      filesGroup: api.getPanel("files")?.group.id ?? null,
      changesGroup: api.getPanel("changes")?.group.id ?? null,
      terminalGroup: api.getPanel("terminal-default")?.group.id ?? null,
      agentBounds: groupBounds(`session:${currentSessionId}`),
      filesBounds: groupBounds("files"),
      rightColumnPreserved: rootColumns.some((column) => {
        const ids = views(column);
        return ids.includes("files") && ids.includes("changes") && ids.includes("terminal-default");
      }),
      panelIds: api.panels.map((panel) => panel.id),
    };
  }, sessionId);
}

function splitStructure(snapshot: SplitSnapshot) {
  return {
    orientation: snapshot.orientation,
    rootColumnCount: snapshot.rootColumnCount,
    agentGroup: snapshot.agentGroup,
    filesGroup: snapshot.filesGroup,
    changesGroup: snapshot.changesGroup,
    terminalGroup: snapshot.terminalGroup,
    rightColumnPreserved: snapshot.rightColumnPreserved,
  };
}

function splitMatches(after: SplitSnapshot, before: SplitSnapshot) {
  const renderedHorizontalSplit =
    Boolean(after.agentBounds && after.filesBounds) &&
    after.agentBounds!.width > 0 &&
    after.filesBounds!.width > 0 &&
    after.agentBounds!.left < after.filesBounds!.left &&
    after.agentBounds!.right <= after.filesBounds!.left + 2 &&
    Math.abs(after.agentBounds!.top - after.filesBounds!.top) <= 2;
  return {
    structure: splitStructure(after),
    sameGeometry:
      after.rootSizes.length === before.rootSizes.length &&
      after.rootSizes.every((size, index) => Math.abs(size - (before.rootSizes[index] ?? 0)) <= 2),
    renderedHorizontalSplit,
  };
}

test("desktop navigates from an active task to and between archived conversations without launching sessions", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const archived = await seedArchivedConversations(
    apiClient,
    seedData,
    `Archived SPA ${Date.now()}`,
  );
  const active = await seedActiveConversation(
    apiClient,
    seedData,
    `Active before archived SPA ${Date.now()}`,
    "active conversation before archive navigation",
  );
  const requests = captureGatewayRequests(testPage);
  const documentRequests: string[] = [];
  testPage.on("request", (request) => {
    if (request.isNavigationRequest() && request.frame() === testPage.mainFrame()) {
      documentRequests.push(request.url());
    }
  });

  await testPage.goto(`/t/${active.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await expect(session.activeChat().getByText(active.response).last()).toBeVisible({
    timeout: 30_000,
  });
  await selectArchivedSidebarView(testPage);

  const rowA = session.sidebar
    .getByTestId("sidebar-task-item")
    .filter({ hasText: archived[0].title });
  await expect(rowA).toBeVisible({ timeout: 20_000 });
  const documentRequestCount = documentRequests.length;
  await rowA.click();
  await expect(testPage).toHaveURL(
    new RegExp(`/t/${archived[0].id}\\?sessionId=${archived[0].sessionId}$`),
  );
  await expect(session.activeChat().getByText(archived[0].response).last()).toBeVisible({
    timeout: 30_000,
  });
  await expect(testPage.getByTestId("task-unarchive-button")).toBeVisible();

  const rowB = session.sidebar
    .getByTestId("sidebar-task-item")
    .filter({ hasText: archived[1].title });
  await expect(rowB).toBeVisible({ timeout: 20_000 });
  await rowB.click();
  await expect(testPage).toHaveURL(
    new RegExp(`/t/${archived[1].id}\\?sessionId=${archived[1].sessionId}$`),
  );
  await expect(session.activeChat().getByText(archived[1].response).last()).toBeVisible({
    timeout: 30_000,
  });
  expect(documentRequests).toHaveLength(documentRequestCount);

  for (const conversation of archived) {
    expect(sessionLaunchRequests(requests, conversation.sessionId)).toEqual([]);
  }
  await testPage.reload();
  await session.waitForLoad();
  await expect(session.activeChat().getByText(archived[1].response).last()).toBeVisible({
    timeout: 30_000,
  });
  for (const conversation of archived) {
    expect(sessionLaunchRequests(requests, conversation.sessionId)).toEqual([]);
  }
});

test("desktop restores the task split after visiting an archived conversation", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(180_000);
  const title = `Environment layout source ${Date.now()}`;
  const active = await seedEnvironmentConversation(
    apiClient,
    seedData,
    title,
    "environment layout response",
  );
  const archived = await seedArchivedConversations(
    apiClient,
    seedData,
    `Archived layout visit ${Date.now()}`,
  );
  const session = new SessionPage(testPage);

  await testPage.goto(`/t/${active.id}`);
  await session.waitForLoad();
  await expect(session.activeChat().getByText(active.response).last()).toBeVisible({
    timeout: 30_000,
  });
  await expect
    .poll(() => dockviewSplitSnapshot(testPage, active.sessionId), {
      timeout: 15_000,
      message: "Waiting for the environment-backed split layout",
    })
    .toMatchObject({ rootColumnCount: 2, rightColumnPreserved: true });
  const before = await dockviewSplitSnapshot(testPage, active.sessionId);
  expect(before.panelIds).toContain(`session:${active.sessionId}`);
  expect(before.agentGroup).not.toBe(before.filesGroup);

  await selectArchivedSidebarView(testPage);
  const archivedRow = session.sidebar
    .getByTestId("sidebar-task-item")
    .filter({ hasText: archived[0].title });
  await expect(archivedRow).toBeVisible({ timeout: 20_000 });
  await archivedRow.click();
  await expect(testPage).toHaveURL(new RegExp(`/t/${archived[0].id}\\?sessionId=`));
  await expect(session.activeChat().getByText(archived[0].response).last()).toBeVisible({
    timeout: 30_000,
  });
  await expect(testPage.getByTestId("task-unarchive-button")).toBeVisible();

  // The departing task's saved record must still own its Agent tab and split
  // while the archived task uses the unowned default workbench.
  await expect
    .poll(
      async () =>
        testPage.evaluate(
          ({ envId, sessionId }) => {
            const raw = sessionStorage.getItem(`kandev.dockview.env-layout-v3.${envId}`);
            if (!raw) return null;
            const layout = JSON.parse(raw) as { panels?: Record<string, unknown> };
            return Boolean(layout.panels?.[`session:${sessionId}`]);
          },
          { envId: active.environmentId, sessionId: active.sessionId },
        ),
      { timeout: 10_000, message: "Waiting for the departing task layout record" },
    )
    .toBe(true);

  const filters = new SidebarFilterPopoverPage(testPage);
  await filters.open();
  await filters.removeClause(0);
  await filters.close();
  await testPage.locator(`[data-task-row-id="${active.id}"]`).click();
  await expect(testPage).toHaveURL(new RegExp(`/t/${active.id}(?:\\?|$)`));
  await expect(session.activeChat().getByText(active.response).last()).toBeVisible({
    timeout: 30_000,
  });

  await expect
    .poll(
      async () => splitMatches(await dockviewSplitSnapshot(testPage, active.sessionId), before),
      { timeout: 15_000, message: "Waiting for the returning task layout" },
    )
    .toEqual({
      structure: splitStructure(before),
      sameGeometry: true,
      renderedHorizontalSplit: true,
    });
  const returned = await dockviewSplitSnapshot(testPage, active.sessionId);
  expect(returned.agentGroup).not.toBe(returned.filesGroup);
  expect(returned.filesGroup).toBe(returned.changesGroup);

  const persisted = await testPage.evaluate(
    (envId) => sessionStorage.getItem(`kandev.dockview.env-layout-v3.${envId}`),
    active.environmentId,
  );
  expect(persisted).not.toBeNull();
  const persistedPanels = Object.keys(
    (JSON.parse(persisted!) as { panels?: Record<string, unknown> }).panels ?? {},
  );
  expect(persistedPanels).toEqual(
    expect.arrayContaining([`session:${active.sessionId}`, "files", "changes"]),
  );

  await testPage.reload();
  await session.waitForLoad();
  await expect(session.activeChat().getByText(active.response).last()).toBeVisible({
    timeout: 30_000,
  });
  await expect
    .poll(
      async () => splitMatches(await dockviewSplitSnapshot(testPage, active.sessionId), before),
      { timeout: 15_000, message: "Waiting for the reloaded task layout" },
    )
    .toEqual({
      structure: splitStructure(before),
      sameGeometry: true,
      renderedHorizontalSplit: true,
    });
});
