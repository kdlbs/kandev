// Detached-episode status records render localized copy on desktop.
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { useRegularMode } from "../../helpers/regular-mode";
import {
  remoteContinuityFallbackScenario,
  remoteContinuityProfilesScenario,
  remoteContinuityPressureScenario,
  remoteContinuityTaskScenario,
} from "../../helpers/remote-continuity";

useRegularMode();

const DETACHED = "This turn ended while Kandev was disconnected.";
const PAUSED = "Work paused because Kandev could not reconnect.";

test.describe("Detached episode status records (desktop)", () => {
  test("renders the detached and budget-pause notices", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTask(seedData.workspaceId, "Detached Episode desktop", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    const { session_id: sessionId } = await apiClient.seedTaskSession(task.id, { state: "IDLE" });
    await apiClient.seedSessionMessage(sessionId, {
      type: "status",
      content: "fallback detached",
      metadata: { kind: "turn_ended_detached", episode: "stream-1:1" },
    });
    await apiClient.seedSessionMessage(sessionId, {
      type: "status",
      content: "fallback paused",
      metadata: { kind: "paused_offline_budget", episode: "stream-1:2" },
    });

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();

    const chat = session.activeChat();
    await expect(chat.getByText(DETACHED, { exact: true })).toBeVisible({ timeout: 15_000 });
    await expect(chat.getByText(PAUSED, { exact: true })).toBeVisible();
    await expect(testPage.getByTestId("remote-continuity-summary")).toHaveCount(0);
  });

  test("shows remote continuity profile estimates before launch", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }, testInfo) => {
    await remoteContinuityProfilesScenario({
      page: testPage,
      apiClient,
      backend,
      seedData,
      testInfo,
      prCapture,
    });
  });

  test("shows remote continuity session facts, actions, and ordering", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }, testInfo) => {
    await remoteContinuityTaskScenario({
      page: testPage,
      apiClient,
      backend,
      seedData,
      testInfo,
      prCapture,
    });
  });

  test("delivers session memory pressure to the active chat view", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }, testInfo) => {
    await remoteContinuityPressureScenario({
      page: testPage,
      apiClient,
      backend,
      seedData,
      testInfo,
      prCapture,
    });
  });

  test("shows the Connected session fallback without a task cloud", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }, testInfo) => {
    await remoteContinuityFallbackScenario({
      page: testPage,
      apiClient,
      backend,
      seedData,
      testInfo,
      prCapture,
    });
  });
});
