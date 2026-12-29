import { expect, type Page } from "@playwright/test";
import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { firstSessionId } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

/** The hook reads once on mount and again when its live subscription is ready. */
const INITIAL_READS = 2;

export async function expectLiveJobSurvivesSnapshot(
  page: Page,
  apiClient: ApiClient,
  seedData: SeedData,
): Promise<void> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Background snapshot ordering",
    seedData.agentProfileId,
    {
      description: "background snapshot ordering",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sessionId = await firstSessionId(apiClient, task.id);
  let startedReads = 0;
  let capturedReads = 0;
  let heldReleased = false;
  let extraHeldReads = 0;
  let snapshotsCaptured!: () => void;
  let releaseSnapshot!: () => void;
  const captured = new Promise<void>((resolve) => (snapshotsCaptured = resolve));
  const released = new Promise<void>((resolve) => (releaseSnapshot = resolve));
  await page.route(`**/api/v1/task-sessions/${sessionId}/background-work`, async (route) => {
    // A later read is newer than the job and may include it.
    startedReads += 1;
    if (startedReads > INITIAL_READS) {
      // A read while the first two are held would supersede them and hide the ordering under test.
      if (!heldReleased) extraHeldReads += 1;
      return route.continue();
    }
    const response = await route.fetch();
    expect((await response.json()).workloads).toEqual([]);
    capturedReads += 1;
    if (capturedReads === INITIAL_READS) snapshotsCaptured();
    await released;
    await route.fulfill({ response });
  });
  const ws = watchWs(page);
  try {
    await page.goto(`/t/${task.id}`);
    await new SessionPage(page).waitForLoad();
    // Recording the job earlier would let the second read already include it.
    await captured;
    const update = ws.waitForEvent("session.background_work.updated");
    await apiClient.recordBackgroundWorkload(sessionId, {
      work_id: "snapshot-race-job",
      run_id: "snapshot-race-run",
      kind: "shell",
      title: "Live background job",
      state: "running",
      revision: 1,
    });
    await update;
    const chip = page.getByTestId("background-work-chip");
    await expect(chip).toBeVisible();
    await expect(chip).toHaveAccessibleName(/Background Job/);

    heldReleased = true;
    releaseSnapshot();
    // The store bridge observes the production HTTP publication settling, so
    // the assertion cannot pass before the stale response has been applied.
    await page.waitForFunction((id) => {
      const store = (window as Window & { __KANDEV_E2E_STORE__: StoreApi<AppState> })
        .__KANDEV_E2E_STORE__;
      return store.getState().backgroundWork.loadingBySessionId[id] === false;
    }, sessionId);
    await expect(chip).toBeVisible();
    await expect(chip).toHaveAccessibleName(/Background Job/);
    expect(extraHeldReads).toBe(0);
  } finally {
    releaseSnapshot();
  }
}
