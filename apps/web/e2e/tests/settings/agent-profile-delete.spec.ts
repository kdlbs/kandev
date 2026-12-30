import { test, expect } from "../../fixtures/test-base";
import type { Page } from "@playwright/test";
import { dwell } from "../../helpers/causal-waits";

async function openInitialDeleteConfirmation(page: Page) {
  await page.getByTestId("profile-delete-trigger").click();
  const confirmation = page.getByTestId("agent-profile-delete-confirm-popover");
  await expect(confirmation).toBeVisible({ timeout: 10_000 });
  await expect(page.getByRole("alertdialog")).toHaveCount(0);
  return confirmation;
}

async function openProfileRowDeleteConfirmation(page: Page, profileId: string) {
  await page.getByTestId(`profile-actions-menu-${profileId}`).click();
  await page.getByTestId(`delete-profile-${profileId}`).click();
  const confirmation = page.getByTestId("agent-profile-delete-confirm-popover");
  await expect(confirmation).toBeVisible({ timeout: 10_000 });
  return confirmation;
}

function longProfileDeleteConflict() {
  return {
    active_sessions: Array.from({ length: 40 }, (_, index) => ({
      task_id: `overflow-task-${index}`,
      task_title: `Overflow task ${index}`,
      is_ephemeral: false,
    })),
    watchers: [],
    routing_tiers: [],
    automations: [],
    utility_agents: [],
  };
}

test.describe("Agent profile deletion", () => {
  test("deleting profile with no active sessions shows confirm dialog then succeeds", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    test.setTimeout(60_000);

    // Create a test profile to delete
    const { agents } = await apiClient.listAgents();
    const agent = agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Delete Me", {
      model: agent.profiles[0].model,
    });

    // Navigate to profile settings page
    await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);

    // Wait for the delete card to load (the card title is "Delete profile")
    await expect(testPage.getByText("Delete profile", { exact: true })).toBeVisible({
      timeout: 15_000,
    });

    // Click the delete button inside the delete card
    const confirmation = await openInitialDeleteConfirmation(testPage);
    await expect(
      confirmation.getByText("This will permanently delete this profile."),
    ).toBeVisible();
    await prCapture.screenshot("desktop-agent-profile-delete-confirmation", {
      caption: "Desktop agent profile deletion confirmation",
    });

    // Confirm the deletion
    await confirmation.getByTestId("agent-profile-delete-confirm").click();

    // Should redirect to agents settings page
    await expect(testPage).toHaveURL(/\/settings\/agents$/, { timeout: 15_000 });
  });

  test("deleting profile with active task shows confirm then conflict dialog and allows cancel", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    // Create a test profile
    const { agents } = await apiClient.listAgents();
    const agent = agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Busy Profile", {
      model: agent.profiles[0].model,
    });

    // Create a task using this profile (this creates an active session)
    await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Active Task For Profile",
      profile.id,
      {
        description: 'e2e:message("profile test")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    // Navigate to profile settings page
    await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);

    // Wait for the delete card to load (the card title is "Delete profile")
    await expect(testPage.getByText("Delete profile", { exact: true })).toBeVisible({
      timeout: 15_000,
    });

    // Click the delete button
    const confirmDialog = await openInitialDeleteConfirmation(testPage);

    // Confirm the initial deletion
    const conflictResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "DELETE" &&
        response.url().includes(profile.id) &&
        response.status() === 409,
    );
    await confirmDialog.getByTestId("agent-profile-delete-confirm").click();
    // The 409 body itself must carry the workspace name: the UI label could
    // otherwise pass through the store fallback with the backend silent.
    const conflictBody = (await (await conflictResponse).json()) as {
      active_sessions: Array<{ workspace_name?: string }>;
    };
    expect(conflictBody.active_sessions.map((s) => s.workspace_name)).toEqual(["E2E Workspace"]);

    // The conflict dialog should appear with active session info
    const conflictDialog = testPage.getByRole("alertdialog");
    await expect(conflictDialog).toBeVisible({ timeout: 10_000 });
    await expect(conflictDialog.getByText("Active Task For Profile")).toBeVisible();
    await expect(
      conflictDialog.getByText(
        "1 task still uses this profile. If you delete it, the task cannot continue with it.",
      ),
    ).toBeVisible();
    await expect(conflictDialog.getByText("This profile is currently in use")).toHaveCount(0);
    await expect(conflictDialog.getByText(/These sessions will no longer be able/)).toHaveCount(0);

    // The task is listed under the workspace that contains it.
    const workspaceGroup = conflictDialog.getByTestId("profile-conflict-workspace-group");
    await expect(workspaceGroup).toHaveCount(1);
    await expect(workspaceGroup.getByTestId("profile-conflict-workspace-name")).toHaveText(
      "E2E Workspace",
    );
    await expect(workspaceGroup.getByText("Active Task For Profile")).toBeVisible();

    // Cancel the deletion
    await conflictDialog.getByRole("button", { name: "Cancel" }).click();

    // Dialog should close and we should still be on the profile page
    await expect(conflictDialog).not.toBeVisible();
    await expect(testPage).toHaveURL(
      new RegExp(`/settings/agents/${agent.name}/profiles/${profile.id}`),
    );
  });

  test("deleting profile referenced by a watcher shows watcher in conflict dialog", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);

    // Linear config has to be present before /api/v1/linear/watches/issue
    // accepts the create POST; the auth-health probe is also what surfaces
    // hasSecret on the watch row's downstream consumers.
    await apiClient.setLinearConfig({ secret: "lin_api_xxx" });
    await apiClient.waitForIntegrationAuthHealthy("linear");

    const { agents } = await apiClient.listAgents();
    const agent = agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Watched Profile", {
      model: agent.profiles[0].model,
    });

    await apiClient.createLinearIssueWatch({
      workspaceId: seedData.workspaceId,
      workflowId: seedData.workflowId,
      workflowStepId: seedData.startStepId,
      agentProfileId: profile.id,
      filter: { teamKey: "ENG" },
    });

    await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);
    await expect(testPage.getByText("Delete profile", { exact: true })).toBeVisible({
      timeout: 15_000,
    });

    const confirmDialog = await openInitialDeleteConfirmation(testPage);
    await confirmDialog.getByTestId("agent-profile-delete-confirm").click();

    // Conflict dialog pops with NO active sessions — only the watcher path.
    // Without the cycle-5 frontend wiring the dialog would either not pop
    // (sessions-only check) or pop empty (watchers ignored).
    const conflictDialog = testPage.getByRole("alertdialog");
    await expect(conflictDialog).toBeVisible({ timeout: 10_000 });
    await expect(conflictDialog.getByText("Watchers (will be disabled):")).toBeVisible();
    await expect(conflictDialog.getByText(/Linear:/)).toBeVisible();
    await expect(conflictDialog.getByText(/team ENG/)).toBeVisible();

    await conflictDialog.getByRole("button", { name: "Cancel" }).click();
    await expect(conflictDialog).not.toBeVisible();
  });

  test("force-deleting profile with watcher disables the watcher row", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);

    await apiClient.setLinearConfig({ secret: "lin_api_xxx" });
    await apiClient.waitForIntegrationAuthHealthy("linear");

    const { agents } = await apiClient.listAgents();
    const agent = agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Watched ForceRemove", {
      model: agent.profiles[0].model,
    });

    const watch = await apiClient.createLinearIssueWatch({
      workspaceId: seedData.workspaceId,
      workflowId: seedData.workflowId,
      workflowStepId: seedData.startStepId,
      agentProfileId: profile.id,
      filter: { teamKey: "ENG" },
    });
    expect(watch.enabled).toBe(true);

    await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);
    await expect(testPage.getByText("Delete profile", { exact: true })).toBeVisible({
      timeout: 15_000,
    });

    const confirmDialog = await openInitialDeleteConfirmation(testPage);
    await confirmDialog.getByTestId("agent-profile-delete-confirm").click();

    const conflictDialog = testPage.getByRole("alertdialog");
    await expect(conflictDialog).toBeVisible({ timeout: 10_000 });
    await conflictDialog.getByRole("button", { name: "Delete anyway" }).click();

    await expect(testPage).toHaveURL(/\/settings\/agents$/, { timeout: 15_000 });

    // The eager-disable path (DeleteProfile disables referencing watchers
    // after the row delete succeeds) must have flipped the watcher row to
    // enabled=0 and stamped a cause — without it the watcher would stay live,
    // orphaned at the now-deleted profile, and only self-heal whenever the
    // next external issue happens to match its filter (could be never for a
    // narrow filter).
    const after = await apiClient.getLinearIssueWatch(seedData.workspaceId, watch.id);
    expect(after).not.toBeNull();
    expect(after!.enabled).toBe(false);
    expect(after!.lastError ?? "").toContain(profile.id);
  });

  test("force-deleting profile with active task succeeds after both confirmations", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    // Create a test profile
    const { agents } = await apiClient.listAgents();
    const agent = agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "ForceRemove Profile", {
      model: agent.profiles[0].model,
    });

    // Create a task using this profile
    await apiClient.createTaskWithAgent(seedData.workspaceId, "Task For Force Delete", profile.id, {
      description: 'e2e:message("force delete test")',
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });

    // Navigate to profile settings page
    await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);

    // Wait for the delete card to load (the card title is "Delete profile")
    await expect(testPage.getByText("Delete profile", { exact: true })).toBeVisible({
      timeout: 15_000,
    });

    // Click the delete button
    const confirmDialog = await openInitialDeleteConfirmation(testPage);

    // Confirm the initial deletion
    await confirmDialog.getByTestId("agent-profile-delete-confirm").click();

    // Conflict dialog should appear with active session info
    const conflictDialog = testPage.getByRole("alertdialog");
    await expect(conflictDialog).toBeVisible({ timeout: 10_000 });
    await expect(conflictDialog.getByText("Task For Force Delete")).toBeVisible();

    // Confirm force deletion
    await conflictDialog.getByRole("button", { name: "Delete anyway" }).click();

    // Should redirect to agents settings page
    await expect(testPage).toHaveURL(/\/settings\/agents$/, { timeout: 15_000 });
  });

  test("keeps conflict actions visible with many tasks", async ({ testPage, apiClient }) => {
    test.setTimeout(60_000);

    const { agents } = await apiClient.listAgents();
    const agent = agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Overflow Profile", {
      model: agent.profiles[0].model,
    });
    await testPage.route(`**/api/v1/agent-profiles/${profile.id}**`, async (route) => {
      if (route.request().method() !== "DELETE") {
        await route.continue();
        return;
      }
      await route.fulfill({
        status: 409,
        contentType: "application/json",
        body: JSON.stringify(longProfileDeleteConflict()),
      });
    });

    await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);
    await expect(testPage.getByText("Delete profile", { exact: true })).toBeVisible({
      timeout: 15_000,
    });

    const confirmDialog = await openInitialDeleteConfirmation(testPage);
    await confirmDialog.getByTestId("agent-profile-delete-confirm").click();

    const conflictDialog = testPage.getByTestId("agent-profile-delete-conflict-dialog");
    await expect(conflictDialog).toBeVisible({ timeout: 10_000 });
    await conflictDialog.evaluate(async (element) => {
      const animations = element.getAnimations({ subtree: true }).filter((animation) => {
        if (animation.playState !== "running") {
          return false;
        }

        const iterations = animation.effect?.getComputedTiming().iterations;
        return typeof iterations === "number" && Number.isFinite(iterations);
      });

      await Promise.all(animations.map((animation) => animation.finished.catch(() => undefined)));
    });
    const body = conflictDialog.getByTestId("agent-profile-delete-conflict-body");
    const footer = conflictDialog.getByTestId("agent-profile-delete-conflict-footer");
    const title = conflictDialog.locator('[data-slot="alert-dialog-title"]');
    const finalTask = body.getByText("Overflow task 39", { exact: true });

    const scrollable = await body.evaluate((element) => ({
      scrollHeight: element.scrollHeight,
      clientHeight: element.clientHeight,
    }));
    expect(scrollable.scrollHeight).toBeGreaterThan(scrollable.clientHeight);

    const viewportHeight = await testPage.evaluate(() => window.innerHeight);
    const dialogBox = await conflictDialog.boundingBox();
    const titleBox = await title.boundingBox();
    const footerBox = await footer.boundingBox();
    expect(dialogBox).not.toBeNull();
    expect(titleBox).not.toBeNull();
    expect(footerBox).not.toBeNull();
    expect(dialogBox!.y).toBeGreaterThanOrEqual(0);
    expect(dialogBox!.y + dialogBox!.height).toBeLessThanOrEqual(viewportHeight);
    expect(titleBox!.y).toBeGreaterThanOrEqual(dialogBox!.y);
    expect(titleBox!.y + titleBox!.height).toBeLessThanOrEqual(dialogBox!.y + dialogBox!.height);
    expect(footerBox!.y).toBeGreaterThanOrEqual(dialogBox!.y);
    expect(footerBox!.y + footerBox!.height).toBeLessThanOrEqual(dialogBox!.y + dialogBox!.height);

    await body.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
    });
    await expect.poll(() => body.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);

    const finalTaskBox = await finalTask.boundingBox();
    const footerAfterBox = await footer.boundingBox();
    expect(finalTaskBox).not.toBeNull();
    expect(footerAfterBox).not.toBeNull();
    expect(finalTaskBox!.y).toBeGreaterThanOrEqual(dialogBox!.y);
    expect(finalTaskBox!.y + finalTaskBox!.height).toBeLessThanOrEqual(
      dialogBox!.y + dialogBox!.height,
    );
    expect(footerAfterBox!.y).toBeGreaterThanOrEqual(dialogBox!.y);
    expect(footerAfterBox!.y + footerAfterBox!.height).toBeLessThanOrEqual(
      dialogBox!.y + dialogBox!.height,
    );

    for (const label of ["Cancel", "Delete anyway"]) {
      const action = conflictDialog.getByRole("button", { name: label, exact: true });
      await expect(action).toBeVisible();
      await expect
        .poll(async () =>
          action.evaluate((element) => {
            const rect = element.getBoundingClientRect();
            const hit = document.elementFromPoint(
              rect.left + rect.width / 2,
              rect.top + rect.height / 2,
            );
            return hit === element || element.contains(hit);
          }),
        )
        .toBe(true);
    }

    await conflictDialog.getByRole("button", { name: "Cancel", exact: true }).click();
    await expect(conflictDialog).not.toBeVisible();
    await apiClient.deleteAgentProfile(profile.id, true);
  });

  test("archives tasks from the agents list only after confirmation and then deletes the profile", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);

    const { agents } = await apiClient.listAgents();
    const agent = agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Archive From List", {
      model: agent.profiles[0].model,
    });
    const taskIds: string[] = [];

    try {
      for (const title of ["Archive profile task one", "Archive profile task two"]) {
        const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, profile.id, {
          description: 'e2e:message("profile archive test")',
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        });
        taskIds.push(task.id);
      }

      await testPage.goto("/settings/agents");
      const row = testPage
        .getByTestId("agent-profile-row")
        .filter({ has: testPage.getByTestId(`profile-actions-menu-${profile.id}`) });
      await expect(row).toBeVisible({ timeout: 15_000 });

      const firstConfirmation = await openProfileRowDeleteConfirmation(testPage, profile.id);
      const firstConflictResponse = testPage.waitForResponse(
        (response) =>
          response.request().method() === "DELETE" &&
          response.url().includes(profile.id) &&
          response.status() === 409,
      );
      await firstConfirmation.getByTestId("agent-profile-delete-confirm").click();
      await firstConflictResponse;

      const conflictDialog = testPage.getByTestId("agent-profile-delete-conflict-dialog");
      await expect(conflictDialog).toBeVisible({ timeout: 10_000 });
      await expect(conflictDialog.getByText("Archive profile task one")).toBeVisible();
      await expect(conflictDialog.getByText("Archive profile task two")).toBeVisible();
      const archiveToggle = conflictDialog.getByRole("checkbox", {
        name: "Also archive these tasks",
      });
      await expect(archiveToggle).toHaveAttribute("aria-checked", "false");
      await prCapture.screenshot("desktop-profile-delete-conflict-from-list", {
        caption: "Desktop profile delete conflict from the agents list",
      });

      await conflictDialog.getByRole("button", { name: "Cancel", exact: true }).click();
      await expect(conflictDialog).not.toBeVisible();
      await expect(testPage).toHaveURL(/\/settings\/agents$/);

      const secondConfirmation = await openProfileRowDeleteConfirmation(testPage, profile.id);
      const secondConflictResponse = testPage.waitForResponse(
        (response) =>
          response.request().method() === "DELETE" &&
          response.url().includes(profile.id) &&
          response.status() === 409,
      );
      await secondConfirmation.getByTestId("agent-profile-delete-confirm").click();
      await secondConflictResponse;
      await expect(conflictDialog).toBeVisible();
      await conflictDialog.getByRole("checkbox", { name: "Also archive these tasks" }).click();
      const archiveAndDelete = conflictDialog.getByRole("button", {
        name: "Archive 2 tasks and delete profile",
      });
      await expect(archiveAndDelete).toBeEnabled();
      await prCapture.screenshot("desktop-profile-delete-archive-selected", {
        caption: "Desktop profile delete with task archiving selected",
      });

      const forcedDeleteResponse = testPage.waitForResponse(
        (response) =>
          response.request().method() === "DELETE" &&
          response.url().includes(profile.id) &&
          new URL(response.url()).searchParams.get("force") === "true",
      );
      await archiveAndDelete.click();
      expect((await forcedDeleteResponse).status()).toBe(200);

      await expect(row).toHaveCount(0, { timeout: 15_000 });
      const { agents: updatedAgents } = await apiClient.listAgents();
      expect(
        updatedAgents
          .find((item) => item.id === agent.id)
          ?.profiles.some((item) => item.id === profile.id),
      ).toBe(false);
      for (const taskId of taskIds) {
        expect((await apiClient.getTask(taskId)).archived_at).toBeTruthy();
      }
    } finally {
      for (const taskId of taskIds) await apiClient.archiveTask(taskId).catch(() => {});
      await apiClient.deleteAgentProfile(profile.id, true).catch(() => {});
    }
  });

  test("keeps the profile when any listed task fails to archive", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);

    const { agents } = await apiClient.listAgents();
    const agent = agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Partial Archive Profile", {
      model: agent.profiles[0].model,
    });
    const taskIds: string[] = [];
    const deleteRequests: string[] = [];
    let archiveRequestCount = 0;
    let failedTaskId: string | null = null;

    try {
      for (const title of ["Partial archive task one", "Partial archive task two"]) {
        const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, profile.id, {
          description: 'e2e:message("profile archive failure test")',
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        });
        taskIds.push(task.id);
      }

      testPage.on("request", (request) => {
        if (request.method() === "DELETE" && request.url().includes(profile.id)) {
          deleteRequests.push(request.url());
        }
      });
      await testPage.route("**/api/v1/tasks/*/archive", async (route) => {
        if (route.request().method() !== "POST") {
          await route.continue();
          return;
        }
        archiveRequestCount += 1;
        if (archiveRequestCount === 1) {
          await route.continue();
          return;
        }
        failedTaskId = new URL(route.request().url()).pathname.split("/").at(-2) ?? null;
        await route.fulfill({
          status: 404,
          contentType: "application/json",
          body: JSON.stringify({ error: "Task not found" }),
        });
      });

      await testPage.goto("/settings/agents");
      const row = testPage
        .getByTestId("agent-profile-row")
        .filter({ has: testPage.getByTestId(`profile-actions-menu-${profile.id}`) });
      await expect(row).toBeVisible({ timeout: 15_000 });
      const confirmation = await openProfileRowDeleteConfirmation(testPage, profile.id);
      const conflictResponse = testPage.waitForResponse(
        (response) =>
          response.request().method() === "DELETE" &&
          response.url().includes(profile.id) &&
          response.status() === 409,
      );
      await confirmation.getByTestId("agent-profile-delete-confirm").click();
      await conflictResponse;

      const conflictDialog = testPage.getByTestId("agent-profile-delete-conflict-dialog");
      await expect(conflictDialog).toBeVisible();
      await conflictDialog.getByRole("checkbox", { name: "Also archive these tasks" }).click();
      const failedArchiveResponse = testPage.waitForResponse(
        (response) =>
          response.request().method() === "POST" &&
          response.url().endsWith("/archive") &&
          response.status() === 404,
      );
      await conflictDialog
        .getByRole("button", { name: "Archive 2 tasks and delete profile" })
        .click();
      await failedArchiveResponse;

      await expect(conflictDialog.getByRole("alert")).toHaveText(
        "1 task could not be archived. The profile was not deleted.",
      );
      await expect(conflictDialog.getByTestId("profile-conflict-archive-failure")).toHaveText(
        "Could not archive",
      );
      await prCapture.screenshot("desktop-profile-delete-archive-failed", {
        caption: "Desktop profile delete after one task could not be archived",
      });
      await expect(
        conflictDialog.getByRole("button", { name: "Archive 1 task and delete profile" }),
      ).toBeEnabled();
      await dwell(
        testPage,
        500,
        "negative-assertion",
        "failed task archive must not delete profile",
      );
      expect(deleteRequests).toHaveLength(1);
      expect(archiveRequestCount).toBe(2);
      expect(failedTaskId).not.toBeNull();
      const archivedTaskId = taskIds.find((taskId) => taskId !== failedTaskId);
      expect(archivedTaskId).toBeTruthy();

      const { agents: updatedAgents } = await apiClient.listAgents();
      expect(
        updatedAgents
          .find((item) => item.id === agent.id)
          ?.profiles.some((item) => item.id === profile.id),
      ).toBe(true);
      expect((await apiClient.getTask(failedTaskId!)).archived_at).toBeFalsy();
      expect((await apiClient.getTask(archivedTaskId!)).archived_at).toBeTruthy();
    } finally {
      await testPage.unroute("**/api/v1/tasks/*/archive").catch(() => {});
      for (const taskId of taskIds) await apiClient.archiveTask(taskId).catch(() => {});
      await apiClient.deleteAgentProfile(profile.id, true).catch(() => {});
    }
  });
});
