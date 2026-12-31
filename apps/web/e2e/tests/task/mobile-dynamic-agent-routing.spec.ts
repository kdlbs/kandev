import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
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
import { waitForAgentMessage, waitForSessionDone } from "../../helpers/session";

test("phone keeps route recovery, composer state, and concrete attribution inline", async ({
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
      name: `Dynamic routing mobile ${Date.now().toString(36)}`,
      enabled: true,
    });
    dynamicProfileIds.push(profile.dynamicProfile.id);
    candidateProfileIds.push(profile.secondCandidate.id);
    const started = await startDynamicFallbackSession(
      testPage,
      apiClient,
      seedData,
      {
        title: "Dynamic routing mobile recovery",
        prompt: "/e2e:dynamic-unclassified:same:3",
        profileId: profile.dynamicProfile.id,
      },
      (created) => (taskId = created),
    );
    const failed = await waitForRouteActionRequired(apiClient, started.taskId, started.sessionId);
    await waitForDynamicRouteRecoveryControls(testPage, started.sessionId);
    await expectRouteOwnsRecoveryActions(testPage);
    await assertNoDocumentHorizontalOverflow(testPage, "phone route recovery");
    const failedGeneration = failed.route_generation ?? 1;
    await expectStaleRouteActionRejected({
      apiClient,
      sessionId: started.sessionId,
      staleGeneration: failedGeneration - 1,
      currentGeneration: failedGeneration,
      currentExecutionProfileId: profile.firstCandidate.id,
    });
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
      mobile: true,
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
    await started.session.activeChat().getByTestId("dynamic-route-retry").tap();
    const [changed, replaced] = await Promise.all([routeChanged, capabilitiesReplaced]);
    expect(changed.payload).toMatchObject({
      session_id: started.sessionId,
      execution_profile_id: profile.secondCandidate.id,
      route_state: "active",
    });
    expect(replaced.payload.capabilities).toMatchObject({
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
      "mobile successor settled",
    );
    await expectCurrentCandidate(
      apiClient,
      started.taskId,
      started.sessionId,
      profile.dynamicProfile.id,
      profile.secondCandidate.id,
    );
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
    const routeRows = started.session.activeChat().getByTestId("route-event-row");
    await expect(routeRows.first()).toBeVisible();
    expect(await routeRows.count()).toBeGreaterThan(0);
    await assertNoDocumentHorizontalOverflow(testPage, "phone route recovery reloaded");
  } finally {
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    await cleanupDynamicFallbackProfiles(apiClient, dynamicProfileIds, candidateProfileIds).catch(
      () => undefined,
    );
    await releaseFeature();
  }
});
