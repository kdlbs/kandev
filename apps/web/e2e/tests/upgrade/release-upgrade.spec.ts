import type { APIRequestContext } from "@playwright/test";
import { test, expect } from "../../fixtures/upgrade-backend";
import { seedUpgrade, interruptUpgrade } from "../../helpers/upgrade-seed";

import {
  assertHistoricalMessagesPreserved,
  assertPassiveUpgradeReads,
  assertPreserved,
  captureUpgradeState,
  saveUpgradeSnapshot,
} from "../../helpers/upgrade-oracle";
import { checkUpgradeDatabase } from "../../helpers/upgrade-database";

import {
  assertUpgradeLifecycleResult,
  browserUpgradeFollowup,
  exerciseUpgradeLifecycle,
} from "../../helpers/upgrade-lifecycle";

// @covers AC-PLATFORM-UPGRADE-REGRESSION-001.1, AC-PLATFORM-UPGRADE-REGRESSION-001.2
test("baseline seed provenance", async ({ upgrade }) => {
  const seed = await seedUpgrade(upgrade);
  expect(seed.tasks.waiting.session_id).toBeTruthy();
  expect((await upgrade.api.listTaskSessions(seed.tasks.waiting.id)).sessions).toHaveLength(2);
});

// @covers AC-PLATFORM-UPGRADE-REGRESSION-002.1, AC-PLATFORM-UPGRADE-REGRESSION-002.2, AC-PLATFORM-UPGRADE-REGRESSION-002.3, AC-PLATFORM-UPGRADE-REGRESSION-002.4
test("preserves release data and replays startup", async ({ upgrade }) => {
  const seed = await seedUpgrade(upgrade);
  const before = await interruptUpgrade(upgrade, seed);
  await upgrade.start("candidate");
  const after = await captureUpgradeState(upgrade, seed);
  saveUpgradeSnapshot(upgrade, "candidate-state.json", after);
  assertPreserved(before, after);
  await upgrade.stop();
  checkUpgradeDatabase(upgrade, seed, true);
  await upgrade.start("candidate");
  assertPreserved(before, await captureUpgradeState(upgrade, seed));
  await upgrade.stop();
  checkUpgradeDatabase(upgrade, seed, false);
});

async function assertPersonalTokenReads(
  account: APIRequestContext,
  bearer: APIRequestContext,
  tokenID: string,
) {
  expect((await bearer.get("/api/v1/workspaces")).status()).toBe(200);
  const list = await account.get("/api/v1/auth/tokens");
  expect(list.status()).toBe(200);
  const { tokens } = (await list.json()) as { tokens: { id: string }[] };
  expect(tokens.some((token) => token.id === tokenID)).toBe(true);
}

type RollbackTask = { id: string; workspace_id: string; title: string };
type RollbackWorkspace = { id: string; owner_id: string; workflowID: string };

async function createRollbackWorkspace(account: APIRequestContext) {
  const created = await account.post("/api/v1/workspaces", {
    data: { name: "Binary rollback workspace" },
  });
  expect(created.status()).toBe(200);
  const workspace = (await created.json()) as { id: string; owner_id: string };
  const listed = await account.get(`/api/v1/workspaces/${workspace.id}/workflows`);
  expect(listed.status()).toBe(200);
  const body = (await listed.json()) as { workflows: { id: string }[] };
  expect(body.workflows.length).toBeGreaterThan(0);
  return { ...workspace, workflowID: body.workflows[0].id };
}

async function expectRollbackWorkspace(api: APIRequestContext, workspace: RollbackWorkspace) {
  const response = await api.get(`/api/v1/workspaces/${workspace.id}`);
  expect(response.status()).toBe(200);
  expect(await response.json()).toMatchObject({ id: workspace.id, owner_id: workspace.owner_id });
}

async function createRollbackTask(
  account: APIRequestContext,
  workspaceID: string,
  workflowID: string,
  title: string,
) {
  const created = await account.post("/api/v1/tasks", {
    data: { workspace_id: workspaceID, workflow_id: workflowID, title },
  });
  expect(created.status()).toBe(200);
  const { id, workspace_id } = (await created.json()) as RollbackTask;
  expect(workspace_id).toBe(workspaceID);
  return { id, workspace_id, title };
}

async function expectRollbackTask(api: APIRequestContext, task: RollbackTask) {
  const response = await api.get(`/api/v1/tasks/${task.id}`);
  expect(response.status()).toBe(200);
  const current = (await response.json()) as RollbackTask;
  expect(current).toMatchObject(task);
}

test("keeps personal tokens usable across a binary rollback", async ({ upgrade, playwright }) => {
  upgrade.env.KANDEV_FEATURES_AUTH = "true";
  await upgrade.start("baseline");
  const account = await playwright.request.newContext({ baseURL: upgrade.baseUrl });
  try {
    const setup = await account.post("/api/v1/auth/setup", {
      data: { email: "token-rollback@e2e.dev", password: "rollback-fixture-123" },
    });
    expect(setup.status()).toBe(200);
    const minted = await account.post("/api/v1/auth/tokens", { data: { name: "Release fixture" } });
    expect(minted.status()).toBe(201);
    const { token, record } = (await minted.json()) as { token: string; record: { id: string } };
    const bearer = await playwright.request.newContext({
      baseURL: upgrade.baseUrl,
      extraHTTPHeaders: { Authorization: `Bearer ${token}` },
    });
    try {
      await assertPersonalTokenReads(account, bearer, record.id);
      const workspace = await createRollbackWorkspace(account);
      await expectRollbackWorkspace(account, workspace);
      await expectRollbackWorkspace(bearer, workspace);
      const tasks = [
        await createRollbackTask(account, workspace.id, workspace.workflowID, "Release task"),
      ];
      upgrade.sealBaseline();
      await upgrade.start("candidate", token);
      await assertPersonalTokenReads(account, bearer, record.id);
      await expectRollbackWorkspace(account, workspace);
      await expectRollbackWorkspace(bearer, workspace);
      for (const task of tasks) {
        await expectRollbackTask(account, task);
        await expectRollbackTask(bearer, task);
      }
      tasks.push(
        await createRollbackTask(account, workspace.id, workspace.workflowID, "Candidate task"),
      );
      await upgrade.start("baseline");
      await assertPersonalTokenReads(account, bearer, record.id);
      await expectRollbackWorkspace(account, workspace);
      await expectRollbackWorkspace(bearer, workspace);
      for (const task of tasks) {
        await expectRollbackTask(account, task);
        await expectRollbackTask(bearer, task);
      }
      tasks.push(
        await createRollbackTask(
          account,
          workspace.id,
          workspace.workflowID,
          "Returned release task",
        ),
      );
      await upgrade.start("candidate", token);
      await assertPersonalTokenReads(account, bearer, record.id);
      await expectRollbackWorkspace(account, workspace);
      await expectRollbackWorkspace(bearer, workspace);
      for (const task of tasks) {
        await expectRollbackTask(account, task);
        await expectRollbackTask(bearer, task);
      }
      const last = tasks.at(-1)!;
      const updatedTitle = "Returned release task edited by candidate";
      const updated = await account.patch(`/api/v1/tasks/${last.id}`, {
        data: { title: updatedTitle },
      });
      expect(updated.status()).toBe(200);
      last.title = updatedTitle;
      for (const task of tasks) {
        await expectRollbackTask(account, task);
        await expectRollbackTask(bearer, task);
      }
    } finally {
      await bearer.dispose();
    }
  } finally {
    await account.dispose();
  }
});

// @covers AC-PLATFORM-UPGRADE-REGRESSION-003.1, AC-PLATFORM-UPGRADE-REGRESSION-003.2, AC-PLATFORM-UPGRADE-REGRESSION-003.3, AC-PLATFORM-UPGRADE-REGRESSION-003.4
test("executes old and new task lifecycles after upgrade", async ({ upgrade, page }) => {
  const seed = await seedUpgrade(upgrade);
  const before = await interruptUpgrade(upgrade, seed);
  await upgrade.start("candidate");
  assertPreserved(before, await captureUpgradeState(upgrade, seed));
  await assertPassiveUpgradeReads(upgrade, seed);
  await exerciseUpgradeLifecycle(upgrade, seed);
  if (upgrade.engine === "sqlite") await browserUpgradeFollowup(page, upgrade, seed);
  const changed = await captureUpgradeState(upgrade, seed);
  assertHistoricalMessagesPreserved(before, changed);
  saveUpgradeSnapshot(upgrade, "post-action.json", changed);
  await upgrade.stop();
  checkUpgradeDatabase(upgrade, seed, true);
  await upgrade.start("candidate");
  assertPreserved(changed, await captureUpgradeState(upgrade, seed));
  await assertUpgradeLifecycleResult(upgrade, seed);
  await upgrade.stop();
  checkUpgradeDatabase(upgrade, seed, false);
});
