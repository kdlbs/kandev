import type { Page, TestInfo } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import { test, expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs } from "../../helpers/causal-waits";
import { waitForAgentMessage, waitForSessionDone } from "../../helpers/session";
import { runDynamicFallbackDeliveryScenario } from "../../helpers/dynamic-fallback-delivery-scenario";
import {
  DYNAMIC_FALLBACK_DRAFT,
  cleanupDynamicFallbackProfiles,
  createDynamicFallbackProfile,
  expectCurrentCandidate,
  expectRouteOwnsRecoveryActions,
  expectStaleRouteActionRejected,
  retryCurrentDynamicCandidate,
  startDynamicFallbackSession,
  waitForDynamicRouteRecoveryControls,
  waitForRouteActionRequired,
} from "../../helpers/dynamic-unclassified-fallback";

test.use({ trace: "retain-on-failure" });

async function runDelivery(options: {
  outcome: "accepted" | "held" | "rejected";
  testPage: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  testInfo: TestInfo;
}) {
  test.setTimeout(300_000);
  await runDynamicFallbackDeliveryScenario({
    page: options.testPage,
    apiClient: options.apiClient,
    backend: options.backend,
    seedData: options.seedData,
    testInfo: options.testInfo,
    outcome: options.outcome,
  });
}

test("falls back on one logical tab and keeps the composer draft through recovery and reload", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  test.setTimeout(300_000);
  const releaseFeature = await backend.useEnv({ KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true" });
  const gateway = watchWs(testPage);
  const dynamicProfileIds: string[] = [];
  const candidateProfileIds: string[] = [];
  let taskId = "";
  try {
    const profile = await createDynamicFallbackProfile(apiClient, seedData, {
      name: `Dynamic routing desktop ${Date.now().toString(36)}`,
      enabled: true,
    });
    dynamicProfileIds.push(profile.dynamicProfile.id);
    candidateProfileIds.push(profile.secondCandidate.id);
    const started = await startDynamicFallbackSession(
      testPage,
      apiClient,
      seedData,
      {
        title: "Dynamic routing desktop recovery",
        prompt: "/e2e:dynamic-unclassified:same:3",
        profileId: profile.dynamicProfile.id,
      },
      (created) => (taskId = created),
    );
    const failed = await waitForRouteActionRequired(apiClient, started.taskId, started.sessionId);
    await waitForDynamicRouteRecoveryControls(testPage, started.sessionId);
    await expectRouteOwnsRecoveryActions(testPage);
    await expectCurrentCandidate(
      apiClient,
      started.taskId,
      started.sessionId,
      profile.dynamicProfile.id,
      profile.firstCandidate.id,
    );
    const failedGeneration = failed.route_generation ?? 1;
    const turnsBeforeStale = await apiClient.listSessionTurns(started.sessionId);
    await expectStaleRouteActionRejected({
      apiClient,
      sessionId: started.sessionId,
      staleGeneration: failedGeneration - 1,
      currentGeneration: failedGeneration,
      currentExecutionProfileId: profile.firstCandidate.id,
    });
    const unchanged = await expectCurrentCandidate(
      apiClient,
      started.taskId,
      started.sessionId,
      profile.dynamicProfile.id,
      profile.firstCandidate.id,
    );
    expect(unchanged?.route_state).toBe("action_required");
    expect(unchanged?.route_generation).toBe(failedGeneration);
    expect((await apiClient.listSessionTurns(started.sessionId)).turns).toHaveLength(
      turnsBeforeStale.turns.length,
    );

    const composer = started.session
      .activeChat()
      .locator('.tiptap.ProseMirror[contenteditable="true"]')
      .first();
    await expect(composer).toBeVisible();
    await composer.evaluate((element) => {
      (element as HTMLElement).dataset.e2eComposerNode = "kept";
    });

    await retryCurrentDynamicCandidate({
      page: testPage,
      apiClient,
      taskId: started.taskId,
      sessionId: started.sessionId,
    });
    const routeChanged = gateway.waitForEvent("session.route_changed", {
      timeout: 30_000,
      where: (payload) =>
        payload.session_id === started.sessionId &&
        payload.execution_profile_id === profile.secondCandidate.id,
    });
    const capabilitiesReplaced = gateway.waitForEvent("session.capabilities_replaced", {
      timeout: 30_000,
      where: (payload) =>
        payload.session_id === started.sessionId &&
        payload.execution_profile_id === profile.secondCandidate.id,
    });
    await started.session.activeChat().getByTestId("dynamic-route-retry").click();
    const [changed, replaced] = await Promise.all([routeChanged, capabilitiesReplaced]);
    expect(changed.payload).toMatchObject({
      session_id: started.sessionId,
      execution_profile_id: profile.secondCandidate.id,
      route_state: "active",
    });
    const capabilities = replaced.payload.capabilities as Record<string, unknown>;
    expect(capabilities).toMatchObject({
      models: expect.any(Array),
      modes: expect.any(Array),
      config_options: expect.any(Array),
      custom_commands: expect.any(Array),
      current_model: replaced.payload.model,
    });
    await expect(composer).toHaveAttribute("data-e2e-composer-node", "kept");
    await waitForAgentMessage(
      apiClient,
      started.sessionId,
      "Dynamic fallback successor response.",
      120_000,
    );
    await waitForSessionDone(
      apiClient,
      started.taskId,
      started.sessionId,
      "successor response settled",
    );
    const current = await expectCurrentCandidate(
      apiClient,
      started.taskId,
      started.sessionId,
      profile.dynamicProfile.id,
      profile.secondCandidate.id,
    );
    expect(current?.route_generation).toBeGreaterThan(failedGeneration);
    const { turns } = await apiClient.listSessionTurns(started.sessionId);
    expect(turns.length).toBeGreaterThanOrEqual(3);
    const attributed = turns.map((turn) => turn.execution_profile_id).filter(Boolean);
    expect(attributed).toContain(profile.firstCandidate.id);
    expect(attributed[attributed.length - 1]).toBe(profile.secondCandidate.id);
    expect((await apiClient.listTaskSessions(started.taskId)).sessions).toHaveLength(1);
    const routeRows = started.session.activeChat().getByTestId("route-event-row");
    await expect(routeRows.first()).toBeVisible();
    expect(await routeRows.count()).toBeGreaterThan(0);
    const draft = started.session
      .activeChat()
      .locator('.tiptap.ProseMirror[contenteditable="true"]')
      .first();
    await expect(draft).toBeEditable();
    await draft.fill(DYNAMIC_FALLBACK_DRAFT);
    await testPage.reload();
    await started.session.waitForLoad();
    await expect(
      started.session.activeChat().locator('.tiptap.ProseMirror[contenteditable="true"]').first(),
    ).toHaveText(DYNAMIC_FALLBACK_DRAFT);
    expect((await apiClient.listTaskSessions(started.taskId)).sessions).toHaveLength(1);
  } finally {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    await cleanupDynamicFallbackProfiles(apiClient, dynamicProfileIds, candidateProfileIds).catch(
      () => undefined,
    );
    await releaseFeature();
  }
});

test("restores a persisted dynamic route action_required across backend restart", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}) => {
  test.setTimeout(300_000);
  const releaseFeature = await backend.useEnv({ KANDEV_FEATURES_DYNAMIC_AGENT_ROUTING: "true" });
  const dynamicProfileIds: string[] = [];
  const candidateProfileIds: string[] = [];
  let taskId = "";
  try {
    const profile = await createDynamicFallbackProfile(apiClient, seedData, {
      name: `Dynamic routing restart ${Date.now().toString(36)}`,
      enabled: true,
    });
    dynamicProfileIds.push(profile.dynamicProfile.id);
    candidateProfileIds.push(profile.secondCandidate.id);
    const started = await startDynamicFallbackSession(
      testPage,
      apiClient,
      seedData,
      {
        title: "Dynamic routing restart recovery",
        prompt: "/e2e:dynamic-unclassified:same:3",
        profileId: profile.dynamicProfile.id,
      },
      (created) => (taskId = created),
    );
    const failed = await waitForRouteActionRequired(apiClient, started.taskId, started.sessionId);
    await waitForDynamicRouteRecoveryControls(testPage, started.sessionId);
    const failedGeneration = failed.route_generation ?? 1;
    const draft = started.session
      .activeChat()
      .locator('.tiptap.ProseMirror[contenteditable="true"]')
      .first();
    const restartDraft = `${DYNAMIC_FALLBACK_DRAFT} across restart`;
    await draft.fill(restartDraft);

    await backend.restart();
    await testPage.reload();
    await started.session.waitForLoad();
    await waitForDynamicRouteRecoveryControls(testPage, started.sessionId);
    await expectRouteOwnsRecoveryActions(testPage);
    const restored = await expectCurrentCandidate(
      apiClient,
      started.taskId,
      started.sessionId,
      profile.dynamicProfile.id,
      profile.firstCandidate.id,
    );
    expect(restored?.route_state).toBe("action_required");
    expect(restored?.route_generation).toBe(failedGeneration);
    expect((await apiClient.listTaskSessions(started.taskId)).sessions).toHaveLength(1);
    expect((await apiClient.listSessionTurns(started.sessionId)).turns).toHaveLength(1);
    await expect(draft).toHaveText(restartDraft);

    await retryCurrentDynamicCandidate({
      page: testPage,
      apiClient,
      taskId: started.taskId,
      sessionId: started.sessionId,
    });
    await started.session.activeChat().getByTestId("dynamic-route-retry").click();
    await waitForAgentMessage(
      apiClient,
      started.sessionId,
      "Dynamic fallback successor response.",
      120_000,
    );
    await waitForSessionDone(
      apiClient,
      started.taskId,
      started.sessionId,
      "restarted successor response settled",
    );
    const current = await expectCurrentCandidate(
      apiClient,
      started.taskId,
      started.sessionId,
      profile.dynamicProfile.id,
      profile.secondCandidate.id,
    );
    expect(current?.route_generation).toBeGreaterThan(failedGeneration);
    expect((await apiClient.listTaskSessions(started.taskId)).sessions).toHaveLength(1);
  } finally {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    await cleanupDynamicFallbackProfiles(apiClient, dynamicProfileIds, candidateProfileIds).catch(
      () => undefined,
    );
    await releaseFeature();
  }
});

test("delivers the accepted automatic fallback without opening another session", async ({
  testPage,
  apiClient,
  backend,
  seedData,
}, testInfo) => {
  await runDelivery({ outcome: "accepted", testPage, apiClient, backend, seedData, testInfo });
});
