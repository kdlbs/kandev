import { test, expect } from "../../fixtures/test-base";
import { randomUUID } from "node:crypto";
import { execFileSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync } from "node:fs";
import path from "node:path";
import {
  assertProgressiveNavigation,
  seedNavigationBranch,
  seedNavigationTasks,
  showNavigationFiles,
} from "./task-navigation-helpers";
import { GitHelper, makeGitEnv } from "../../helpers/git-helper";
import { routeNavigationResponses } from "../../helpers/navigation-response-hold";
import { dwell } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import { KanbanPage } from "../../pages/kanban-page";
import { expandDisplaySettingsGroup } from "../../helpers/display-settings";

test.describe.configure({ retries: 0 });

// @covers AC-UI-TASK-NAVIGATION-RESPONSIVENESS-001.3 AC-UI-TASK-NAVIGATION-RESPONSIVENESS-001.4 AC-UI-TASK-NAVIGATION-RESPONSIVENESS-001.5
test.afterEach(async ({ backend }, testInfo) => {
  if (testInfo.status === testInfo.expectedStatus) return;
  await testInfo.attach("task-navigation-backend.log", {
    path: backend.logPath,
    contentType: "text/plain",
  });
});

test("navigation branch setup leaves a dirty shared checkout untouched", async ({
  backend,
  seedData,
}) => {
  const sharedGit = new GitHelper(seedData.repositoryPath, makeGitEnv(backend.tmpDir));
  const sharedState = {
    branch: sharedGit.exec("git branch --show-current"),
    status: sharedGit.exec("git status --porcelain"),
  };
  const fixtureBackend = {
    ...backend,
    tmpDir: mkdtempSync(path.join(backend.tmpDir, "navigation-dirty-")),
  };
  const repositoryPath = path.join(fixtureBackend.tmpDir, "repos", "e2e-repo");
  mkdirSync(path.dirname(repositoryPath), { recursive: true });
  const fixtureRemote = path.join(fixtureBackend.tmpDir, "isolated-remote.git");
  execFileSync("git", ["clone", "--bare", seedData.repositoryRemoteURL, fixtureRemote], {
    env: makeGitEnv(fixtureBackend.tmpDir),
  });
  execFileSync("git", ["clone", fixtureRemote, repositoryPath], {
    env: makeGitEnv(fixtureBackend.tmpDir),
  });
  const git = new GitHelper(repositoryPath, makeGitEnv(fixtureBackend.tmpDir));
  const originalBranch = git.exec("git branch --show-current").trim();
  const dirtyBranch = `e2e-navigation-dirty-${randomUUID()}`;
  const mainFile = git.exec("git show origin/main:walkthrough_base.txt");
  git.exec(`git checkout -b ${dirtyBranch} origin/main`);
  const committedBranchFile = `${mainFile}committed navigation branch state\n`;
  git.modifyFile("walkthrough_base.txt", committedBranchFile);
  git.stageFile("walkthrough_base.txt");
  git.commit("seed divergent navigation checkout");
  const remoteNoise = "A-archive-noise-navigation.kt";
  git.createFile(remoteNoise, "noise from an earlier test\n");
  git.stageFile(remoteNoise);
  git.commit("seed unrelated remote main files");
  git.exec(`git push origin ${dirtyBranch}:main`);
  git.modifyFile(
    "walkthrough_base.txt",
    `${committedBranchFile}navigation fixture dirty-checkout sentinel\n`,
  );
  let seededBranch: string | undefined;
  try {
    seededBranch = seedNavigationBranch(fixtureBackend, seedData.repositoryBaselineOID);
    expect(git.exec(`git rev-parse ${seededBranch}^`).trim()).toBe(seedData.repositoryBaselineOID);
    expect(git.exec("git branch --show-current").trim()).toBe(dirtyBranch);
    expect(git.exec("git diff -- walkthrough_base.txt")).toContain(
      "navigation fixture dirty-checkout sentinel",
    );
    expect(git.exec(`git ls-remote --heads origin ${seededBranch}`)).toContain(seededBranch);
    expect(git.exec(`git ls-tree -r --name-only ${seededBranch}`)).not.toContain(remoteNoise);
    expect({
      branch: sharedGit.exec("git branch --show-current"),
      status: sharedGit.exec("git status --porcelain"),
    }).toEqual(sharedState);
  } finally {
    git.exec("git restore -- walkthrough_base.txt");
    git.exec(`git checkout ${originalBranch}`);
    git.exec(`git branch -D ${dirtyBranch}`);
    if (seededBranch) {
      git.exec(`git push origin --delete ${seededBranch}`);
      if (git.exec(`git branch --list ${seededBranch}`).trim())
        git.exec(`git branch -D ${seededBranch}`);
    }
    rmSync(fixtureBackend.tmpDir, { recursive: true, force: true });
  }
});

test("Files stays usable during restoration, retry, and return navigation", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  test.setTimeout(90_000);
  await assertProgressiveNavigation(testPage, apiClient, seedData, backend, false);
});

test("navigation task setup restores a dirty fixture checkout before launch", async ({
  apiClient,
  seedData,
  backend,
}) => {
  const git = new GitHelper(seedData.repositoryPath, makeGitEnv(backend.tmpDir));
  const original = git.exec("git show HEAD:walkthrough_base.txt");
  git.modifyFile("walkthrough_base.txt", `${original}dirty navigation task fixture\n`);
  try {
    const tasks = await seedNavigationTasks(apiClient, seedData, backend);
    expect(tasks).toHaveLength(2);
    expect(git.exec("git diff -- walkthrough_base.txt")).toBe("");
  } finally {
    git.exec("git restore -- walkthrough_base.txt");
  }
});

// @covers AC-UI-TASK-NAVIGATION-RESPONSIVENESS-001.2
test("mounted task panels share pending shell, commit, and diff requests", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  const [a] = await seedNavigationTasks(apiClient, seedData, backend);
  const gate = await routeNavigationResponses(testPage);
  const actions = ["user_shell.list", "session.git.commits", "session.cumulative_diff"];
  gate.hold((r) => actions.includes(r.action));
  await testPage.goto(`/t/${a.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle();
  await showNavigationFiles(testPage, false, a.session_id!);
  await session.clickTab("Changes");
  await expect
    .poll(
      () =>
        new Set(gate.requests.filter((r) => actions.includes(r.action)).map((r) => r.action)).size,
    )
    .toBe(3);
  await dwell(
    testPage,
    400,
    "negative-assertion",
    "observe duplicate initial reads while all matching replies remain held and panels finish mounting",
  );
  const counts = new Map<string, number>();
  for (const request of gate.requests.filter((r) => actions.includes(r.action))) {
    const key = JSON.stringify([request.action, request.payload]);
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  const expectedDiffKey = JSON.stringify(["session.cumulative_diff", { session_id: a.session_id }]);
  // A restoration/environment rebind retires an obsolete in-flight diff read.
  // That startup transition may issue one replacement; panels must still share
  // the current read, and shell/commit requests must never be duplicated.
  const diffReads = [...counts.entries()].filter(([key]) => {
    const [action] = JSON.parse(key) as [string, Record<string, unknown>];
    return action === "session.cumulative_diff";
  });
  const diffReadCount = counts.get(expectedDiffKey) ?? 0;
  expect(diffReads.map(([key]) => key)).toEqual([expectedDiffKey]);
  expect(diffReadCount).toBeGreaterThanOrEqual(1);
  expect(diffReadCount).toBeLessThanOrEqual(2);
  expect(
    [...counts.entries()].filter(([key, count]) => key !== expectedDiffKey && count !== 1),
  ).toEqual([]);
  gate.release();
});

// The real-store hook test supplies RED for the missing projection; boot hydration
// avoids that race in this fixture. This browser case protects workflow filtering.
// @covers AC-UI-TASK-NAVIGATION-RESPONSIVENESS-001.1
test("overview keeps workflow filters scoped", async ({ testPage, apiClient, seedData }) => {
  const workflow = await apiClient.createWorkflow(
    seedData.workspaceId,
    "Second navigation workflow",
    "simple",
  );
  const steps = (await apiClient.listWorkflowSteps(workflow.id)).steps;
  const delayed = await apiClient.createTask(seedData.workspaceId, "Second navigation task", {
    workflow_id: workflow.id,
    workflow_step_id: steps[0].id,
  });
  const available = await apiClient.createTask(seedData.workspaceId, "Available navigation task", {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
  });
  await apiClient.saveUserSettings({ workspace_id: seedData.workspaceId, workflow_filter_id: "" });
  try {
    const kanban = new KanbanPage(testPage);
    await testPage.goto("/?home=overview");
    await expect(kanban.taskCard(available.id)).toBeVisible();
    await expect(kanban.taskCard(delayed.id)).toBeVisible();
    await expect(testPage.getByTestId("task-listing-filter-button")).toBeEnabled();
    await testPage.getByTestId("task-listing-filter-button").click();
    await expandDisplaySettingsGroup(testPage, "filters");
    await testPage.getByTestId("display-workflow-filter").click();
    await testPage
      .getByRole("listbox")
      .getByRole("option", { name: workflow.name, exact: true })
      .click();
    await testPage.keyboard.press("Escape");
    await expect(kanban.taskCard(delayed.id)).toBeVisible();
    await expect(kanban.taskCard(available.id)).toHaveCount(0);
  } finally {
    await apiClient.saveUserSettings({
      workspace_id: seedData.workspaceId,
      workflow_filter_id: seedData.workflowId,
    });
    await apiClient.deleteWorkflow(workflow.id);
  }
});
