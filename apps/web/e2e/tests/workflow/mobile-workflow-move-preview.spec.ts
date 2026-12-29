import type { Locator, Page, Request } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { dwell } from "../../helpers/causal-waits";
import { waitForLatestSessionDone } from "../../helpers/session";
import { KanbanPage } from "../../pages/kanban-page";
import { SessionPage } from "../../pages/session-page";
import { waitForWorkflowMoveLifecycle } from "../task/task-workflow-agent-overrides-helpers";
import {
  applyHarmlessPreviewUpdate,
  movePreviewRequestPredicate,
  waitForPreviewTaskSessionsLoaded,
} from "./workflow-move-preview-stability-helpers";
import {
  EDITED_RESTORE_MODEL,
  EDITED_RESTORE_OPTIONS,
  expectRestorePreview,
  expectRestoredSession,
  expectRestoredSessionUI,
  readRestoreSessionMetadata,
  seedRestorePreviewFixture,
  setEditedRestorePreference,
  waitForRestoredModel,
} from "./workflow-restore-preview-helpers";

type PreviewStoreWindow = Window & {
  __KANDEV_E2E_STORE__?: {
    getState: () => {
      taskSessionsByTask: {
        loadedByTaskId: Record<string, boolean>;
        itemsByTaskId: Record<string, Array<{ id: string; state?: string }>>;
      };
      sessionModels: {
        bySessionId: Record<string, { currentModelId: string; models: Array<{ modelId: string }> }>;
      };
    };
  };
};

async function longPress(page: Page, target: Locator): Promise<void> {
  await target.scrollIntoViewIfNeeded();
  const bounds = await target.boundingBox();
  if (!bounds) throw new Error("next-step button has no bounding box");

  const cdp = await page.context().newCDPSession(page);
  const x = bounds.x + bounds.width / 2;
  const y = bounds.y + bounds.height / 2;
  await cdp.send("Input.dispatchTouchEvent", {
    type: "touchStart",
    touchPoints: [{ x, y }],
  });
  await dwell(page, 600, "library-timer", "workflow move long-press threshold settles");
  await cdp.send("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  await cdp.detach().catch(() => undefined);
}

async function openPhoneMoveDrawer(page: Page, stepName: string) {
  const proceed = page.getByTestId("proceed-next-step");
  await expect(proceed).toContainText(stepName, { timeout: 15_000 });
  await longPress(page, proceed);
  const drawer = page.locator('[data-slot="drawer-content"][data-state="open"]');
  await expect(drawer).toBeVisible();
  await expect(page.getByTestId("workflow-move-options")).toBeVisible();
  const preview = drawer.getByTestId("workflow-move-preview");
  await expect(preview).toBeVisible({ timeout: 15_000 });
  return { drawer, preview };
}

test.describe("mobile: workflow move preview", () => {
  test("shows the same prediction and details inside the touch drawer", async ({
    tabletTestPage,
    apiClient,
    seedData,
  }) => {
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile Move Preview Task",
      seedData.agentProfileId,
      {
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    await waitForLatestSessionDone(
      apiClient,
      task.id,
      1,
      "Mobile move preview task must finish before navigation",
      30_000,
    );
    const sortedSteps = [...seedData.steps].sort((left, right) => left.position - right.position);
    const currentIndex = sortedSteps.findIndex((step) => step.id === seedData.startStepId);
    const targetStep = sortedSteps[currentIndex + 1] ?? sortedSteps[currentIndex - 1];
    if (!targetStep) throw new Error("mobile move preview requires an adjacent target");

    const kanban = new KanbanPage(tabletTestPage);
    const { settings } = await apiClient.getUserSettings();
    const previousPreviewOnClick = settings.enable_preview_on_click === true;
    await apiClient.saveUserSettings({ enable_preview_on_click: true });
    const isMovePreviewRequest = movePreviewRequestPredicate(task.id, targetStep.id);
    let requestCount = 0;
    let requestPhase = "loading-board";
    const previewRequestEvents: Array<{ phase: string; body: unknown }> = [];
    const requestListener = (request: Request) => {
      if (isMovePreviewRequest(request)) {
        requestCount += 1;
        previewRequestEvents.push({ phase: requestPhase, body: request.postDataJSON() });
      }
    };
    tabletTestPage.on("request", requestListener);
    try {
      await kanban.goto();
      const card = kanban.taskCardByTitle("Mobile Move Preview Task");
      await expect(card).toBeVisible({ timeout: 10_000 });
      await card.tap();

      const previewPanel = tabletTestPage.getByTestId("task-preview-panel");
      await expect(previewPanel).toBeVisible({ timeout: 10_000 });
      await waitForPreviewTaskSessionsLoaded(tabletTestPage, task.id);
      const trigger = previewPanel.getByTestId("workflow-stepper-minimal");
      await expect(trigger).toBeVisible({ timeout: 15_000 });

      // Wait for the preview task-session and model projections before opening
      // the drawer, so their initial loads cannot trigger a preview refresh.
      const sessionId = task.primary_session_id ?? task.session_id ?? "";
      await tabletTestPage.waitForFunction(
        ({ taskId, sessionId }) => {
          const store = (window as PreviewStoreWindow).__KANDEV_E2E_STORE__;
          if (!store) return false;
          const state = store.getState();
          const sessions = state.taskSessionsByTask.itemsByTaskId[taskId] ?? [];
          const primarySession = sessions.find((session) => session.id === sessionId);
          const modelCatalog = state.sessionModels.bySessionId[sessionId];
          return (
            state.taskSessionsByTask.loadedByTaskId[taskId] === true &&
            (primarySession?.state === "WAITING_FOR_INPUT" ||
              primarySession?.state === "COMPLETED") &&
            modelCatalog !== undefined &&
            modelCatalog.currentModelId !== "" &&
            modelCatalog.models.length > 0
          );
        },
        { taskId: task.id, sessionId },
        { timeout: 15_000 },
      );
      const requestsBeforeOpeningDisclosure = requestCount;

      requestPhase = "opening-disclosure";
      await trigger.tap();
      requestPhase = "disclosure-open";

      const drawer = tabletTestPage.locator('[data-slot="drawer-content"][data-state="open"]');
      await expect(drawer).toBeVisible();
      const row = drawer.getByTestId(`workflow-step-disclosure-row-${targetStep.id}`);
      await expect(row).toBeVisible();
      const preview = row.getByTestId("workflow-move-preview");
      await expect(preview).toBeVisible({ timeout: 15_000 });
      await expect(preview).toContainText("Continues the current session");
      await expect(preview).toContainText("mock-fast");
      expect(
        requestCount - requestsBeforeOpeningDisclosure,
        `Move-preview requests: ${JSON.stringify(previewRequestEvents)}`,
      ).toBe(1);

      await waitForFiniteAnimations(drawer);
      const move = row.getByTestId(`workflow-step-disclosure-move-${targetStep.id}`);
      await expect(move).toBeVisible();
      await expect(row.getByTestId("workflow-move-preview-details")).toHaveCount(0);
      const labelBox = await row.getByText(targetStep.name, { exact: true }).boundingBox();
      const moveBox = await move.boundingBox();
      expect(labelBox).not.toBeNull();
      expect(moveBox).not.toBeNull();
      // Text glyph bounds and the 44px touch target use different font
      // metrics on Chromium. Allow the normal glyph offset while still catching
      // a row that is visibly off-center.
      expect(
        Math.abs(labelBox!.y + labelBox!.height / 2 - moveBox!.y - moveBox!.height / 2),
      ).toBeLessThan(8);
      await expect(preview).toHaveCSS("text-align", "left");
      const detailsToggle = row.getByTestId(`workflow-step-disclosure-options-${targetStep.id}`);
      const toggleBox = await detailsToggle.boundingBox();
      expect(toggleBox).not.toBeNull();
      if (!toggleBox) return;
      expect(toggleBox.height).toBeGreaterThanOrEqual(44);
      expect(toggleBox.width).toBeGreaterThanOrEqual(44);
      requestPhase = "opening-options";
      await detailsToggle.tap();
      requestPhase = "options-open";
      await expect(row.getByTestId("workflow-move-preview-details")).toHaveCount(0);
      await row.getByTestId("workflow-move-preview-details-toggle").tap();
      await expect(row.getByTestId("workflow-move-preview-details")).toBeVisible();
      await dwell(
        tabletTestPage,
        500,
        "negative-assertion",
        "observe no duplicate preview request when opening move options",
      );
      expect(
        requestCount - requestsBeforeOpeningDisclosure,
        `Move-preview requests: ${JSON.stringify(previewRequestEvents)}`,
      ).toBe(1);

      let unexpectedRequest = false;
      void tabletTestPage
        .waitForRequest(isMovePreviewRequest)
        .then(() => {
          unexpectedRequest = true;
        })
        .catch(() => undefined);
      for (const revision of [1, 2, 3]) {
        await applyHarmlessPreviewUpdate(tabletTestPage, task.id, revision);
      }
      await dwell(
        tabletTestPage,
        500,
        "negative-assertion",
        "observe no move-preview refresh after harmless touch updates",
      );
      expect(unexpectedRequest).toBe(false);
      expect(requestCount - requestsBeforeOpeningDisclosure).toBe(1);
      await expect(row.getByTestId("workflow-move-preview-details")).toBeVisible();
      await expect(row.getByTestId("workflow-move-preview-loading")).toHaveCount(0);

      const movePreviewUrl = `**/api/v1/tasks/${task.id}/move-preview`;
      let releaseHeldRequest: (() => void) | undefined;
      let resolveHeldRequest!: () => void;
      const heldRequest = new Promise<void>((resolve) => {
        resolveHeldRequest = resolve;
      });
      let held = false;
      await tabletTestPage.route(movePreviewUrl, async (route) => {
        if (isMovePreviewRequest(route.request()) && !held) {
          held = true;
          resolveHeldRequest();
          await new Promise<void>((resolve) => {
            releaseHeldRequest = resolve;
          });
        }
        await route.continue();
      });
      try {
        const currentTask = await apiClient.getTask(task.id);
        const modelUpdate = apiClient.setSessionModel(currentTask.primary_session_id, "mock-slow");
        await heldRequest;
        expect(requestCount - requestsBeforeOpeningDisclosure).toBe(2);
        await expect(row.getByTestId("workflow-move-preview-loading")).toBeVisible();
        releaseHeldRequest?.();
        await modelUpdate;
        await expect(preview).toContainText("mock-slow");
      } finally {
        releaseHeldRequest?.();
        await tabletTestPage.unroute(movePreviewUrl);
      }

      for (const testId of [
        "workflow-step-disclosure-options-" + targetStep.id,
        "workflow-step-disclosure-move-" + targetStep.id,
      ]) {
        const box = await drawer.getByTestId(testId).boundingBox();
        expect(box).not.toBeNull();
        if (!box) return;
        expect(box.height).toBeGreaterThanOrEqual(44);
      }
      await assertNoDocumentHorizontalOverflow(tabletTestPage);

      await tabletTestPage.keyboard.press("Escape");
      await expect(
        tabletTestPage.locator('[data-slot="drawer-content"][data-state="open"]'),
      ).toHaveCount(0);
      await expect(trigger).toBeFocused();
    } finally {
      tabletTestPage.off("request", requestListener);
      await apiClient.saveUserSettings({ enable_preview_on_click: previousPreviewOnClick });
    }
  });

  test("previews and applies both restore rules on phone across reloads", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(150_000);
    const fixture = await seedRestorePreviewFixture(apiClient, seedData, "Mobile Restore Preview");
    const readPreview = async (stepId: string) => {
      const response = await apiClient.rawRequest(
        "POST",
        `/api/v1/tasks/${fixture.taskId}/move-preview`,
        { workflow_id: fixture.workflowId, workflow_step_id: stepId },
      );
      const payload = await response.json();
      expect(response.ok).toBe(true);
      return payload as {
        outcome: string;
        recipient?: { session_id?: string };
        model: {
          after: {
            id?: string;
            label?: string;
            config_options?: Record<string, string>;
          };
          after_source?: string;
        };
      };
    };

    await testPage.goto(`/t/${fixture.taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();

    const originalDrawer = await openPhoneMoveDrawer(testPage, "Restore Original");
    const originalPreview = await readPreview(fixture.restoreOriginalStepId);
    const originalLabel = expectRestorePreview(
      originalPreview,
      fixture,
      fixture.originalModel,
      "original",
    );
    await expect(originalDrawer.preview).toContainText(originalLabel);
    await prCapture.screenshot("mobile-restore-original-preview", {
      caption: "Phone move options drawer predicting the starting model for Restore original.",
    });

    const originalMove = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname === `/api/v1/tasks/${fixture.taskId}/move`,
    );
    await originalDrawer.drawer.getByTestId("workflow-move-submit").tap();
    expect((await originalMove).ok()).toBe(true);
    await waitForRestoredModel(apiClient, fixture, fixture.originalModel);
    const restoredOriginal = await readRestoreSessionMetadata(apiClient, fixture.primarySessionId);
    expectRestoredSession(restoredOriginal, fixture, fixture.originalModel);
    expect(restoredOriginal.user_session_settings?.model).toBe("mock-slow");
    await testPage.reload();
    await session.waitForLoad();
    expect(
      (await readRestoreSessionMetadata(apiClient, fixture.primarySessionId))
        .runtime_config_overrides?.model,
    ).toBe(fixture.originalModel);
    await expectRestoredSessionUI(
      testPage,
      fixture.originalModel,
      fixture.originalConfigOptions,
      true,
    );
    await prCapture.screenshot("mobile-restored-original", {
      caption: "Phone task after Restore original, reloaded with the starting model retained.",
    });

    expectRestorePreview(
      await readPreview(fixture.restoreUserStepId),
      fixture,
      "mock-slow",
      "step_rule",
    );

    await setEditedRestorePreference(apiClient, fixture);
    const proceed = testPage.getByTestId("proceed-next-step");
    await expect(proceed).toContainText("Override Again");
    const overrideMove = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname === `/api/v1/tasks/${fixture.taskId}/move`,
    );
    await proceed.tap();
    expect((await overrideMove).ok()).toBe(true);
    await waitForWorkflowMoveLifecycle(apiClient, fixture.taskId);
    await expect
      .poll(
        async () =>
          (await readRestoreSessionMetadata(apiClient, fixture.primarySessionId))
            .runtime_config_overrides?.model,
        { timeout: 15_000 },
      )
      .toBe("mock-fast");
    await testPage.reload();
    await session.waitForLoad();

    const editedUserDrawer = await openPhoneMoveDrawer(testPage, "Restore User");
    const editedPreview = await readPreview(fixture.restoreUserStepId);
    const editedLabel = expectRestorePreview(
      editedPreview,
      fixture,
      EDITED_RESTORE_MODEL,
      "step_rule",
      EDITED_RESTORE_OPTIONS,
    );
    await expect(editedUserDrawer.preview).toContainText(editedLabel);
    await expect(editedUserDrawer.preview).toContainText("mock-fast to mock-smart");
    await prCapture.screenshot("mobile-restore-user-preview", {
      caption: "Phone move options drawer predicting the edited manual model after a Set override.",
    });
    const userMove = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname === `/api/v1/tasks/${fixture.taskId}/move`,
    );
    await editedUserDrawer.drawer.getByTestId("workflow-move-submit").tap();
    expect((await userMove).ok()).toBe(true);
    await waitForRestoredModel(apiClient, fixture, EDITED_RESTORE_MODEL);
    const restoredUser = await readRestoreSessionMetadata(apiClient, fixture.primarySessionId);
    expectRestoredSession(restoredUser, fixture, EDITED_RESTORE_MODEL, EDITED_RESTORE_OPTIONS);
    expect(restoredUser.user_session_settings?.model).toBe(EDITED_RESTORE_MODEL);
    await testPage.reload();
    await session.waitForLoad();
    expectRestoredSession(
      await readRestoreSessionMetadata(apiClient, fixture.primarySessionId),
      fixture,
      EDITED_RESTORE_MODEL,
      EDITED_RESTORE_OPTIONS,
    );
    await expectRestoredSessionUI(testPage, EDITED_RESTORE_MODEL, EDITED_RESTORE_OPTIONS, true);
    await prCapture.screenshot("mobile-restored-user", {
      caption: "Phone task after Restore user settings, reloaded with the latest manual choice.",
    });
    await assertNoDocumentHorizontalOverflow(testPage);
  });
});
