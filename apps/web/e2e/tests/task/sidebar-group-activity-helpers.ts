import { expect, type Locator, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";

export const PARENT_TITLE = "Group Activity Parent";
const CHILD_TITLE = "Group Activity Child";

const FINISHED_SCRIPT = 'e2e:message("parent done")';
/** Long enough to collapse, reload, expand and change motion while the child runs. */
const WORKING_SCRIPT = [
  'e2e:message("child working")',
  "e2e:delay(25000)",
  'e2e:message("child done")',
].join("\n");

export async function waitForSessionState(apiClient: ApiClient, taskId: string, state: string) {
  await expect
    .poll(async () => (await apiClient.listTaskSessions(taskId)).sessions[0]?.state ?? "", {
      timeout: 60_000,
    })
    .toBe(state);
}

/** A parent that finished its turn, one idle subtask, and one subtask ready to start. */
export async function seedFinishedParent(apiClient: ApiClient, seedData: SeedData) {
  const base = {
    workflow_id: seedData.workflowId,
    workflow_step_id: seedData.startStepId,
    agent_profile_id: seedData.agentProfileId,
    repository_ids: [seedData.repositoryId],
  };
  const parent = await apiClient.createTask(seedData.workspaceId, PARENT_TITLE, {
    ...base,
    description: FINISHED_SCRIPT,
  });
  await apiClient.ensureTaskSession(parent.id);
  await waitForSessionState(apiClient, parent.id, "WAITING_FOR_INPUT");
  await apiClient.createTask(seedData.workspaceId, "Group Activity Idle Child", {
    ...base,
    parent_id: parent.id,
  });
  const child = await apiClient.createTask(seedData.workspaceId, CHILD_TITLE, {
    ...base,
    parent_id: parent.id,
    description: WORKING_SCRIPT,
  });
  return { parentId: parent.id, childId: child.id };
}

export function parentRow(scope: Locator, parentId: string) {
  return scope.locator(`[data-testid='sidebar-task-item'][data-task-row-id='${parentId}']`);
}

export async function expectGroupRing(row: Locator) {
  const icon = row.getByTestId("task-state-group-working");
  await expect(icon).toBeVisible({ timeout: 20_000 });
  await expect(icon).toHaveAttribute("aria-label", /1 subtask working$/);
  await expect(icon.getByTestId("task-state-group-check")).toBeVisible();
  await expect.poll(() => ringDurations(icon)).toEqual([3000]);
}

/** Reduced motion keeps the ring visible but still. */
export async function expectStaticRingWithReducedMotion(page: Page, row: Locator) {
  const icon = row.getByTestId("task-state-group-working");
  await page.emulateMedia({ reducedMotion: "reduce" });
  await expect(icon).toBeVisible();
  await expect.poll(() => ringDurations(icon)).toEqual([]);
  await page.emulateMedia({ reducedMotion: "no-preference" });
}

function ringDurations(icon: Locator) {
  return icon.locator("[data-compositor-spin]").evaluate((ring) =>
    ring
      .getAnimations()
      .filter((animation) => animation.playState === "running")
      .map((animation) => animation.effect?.getTiming().duration),
  );
}
