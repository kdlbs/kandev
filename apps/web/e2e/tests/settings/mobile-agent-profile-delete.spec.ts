import { test, expect } from "../../fixtures/test-base";
import { seededAgentProfile } from "../../helpers/seeded-agent-profile";
import { waitForFiniteAnimations } from "../../helpers/animations";

function longProfileDeleteConflict() {
  const workspaces = [
    { id: "workspace-mobile-alpha", name: "E2E Workspace Alpha" },
    {
      id: "workspace-mobile-long",
      name: "E2E Workspace With a Very Long Name That Must Wrap on Mobile",
    },
  ];

  return {
    active_sessions: Array.from({ length: 40 }, (_, index) => {
      const workspace = workspaces[index % workspaces.length];
      return {
        task_id: `overflow-task-${index}`,
        task_title: `Overflow task ${index}`,
        is_ephemeral: false,
        workspace_id: workspace.id,
        workspace_name: workspace.name,
      };
    }),
    watchers: [],
    routing_tiers: [],
    automations: [],
    utility_agents: [],
  };
}

test.describe("Agent profile deletion on mobile", () => {
  test("keeps list-row deletion controls above the row link and returns focus on cancel", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { profile } = await seededAgentProfile(apiClient, seedData.agentProfileId);

    await testPage.goto("/settings/agents");

    const trigger = testPage.getByTestId(`profile-actions-menu-${profile.id}`);
    const row = testPage.getByTestId("agent-profile-row").filter({ has: trigger });
    await expect(row).toHaveCount(1);
    await expect(row).toBeVisible({ timeout: 15_000 });
    await trigger.tap();
    await expect(trigger).toHaveAttribute("aria-expanded", "true");
    const menu = testPage.locator('[data-slot="dropdown-menu-content"]:visible');
    await expect(menu).toBeVisible();
    await waitForFiniteAnimations(menu);
    await menu.getByTestId(`delete-profile-${profile.id}`).tap();

    const confirmation = testPage.getByRole("dialog", { name: "Delete agent profile?" });
    await expect(confirmation).toBeVisible();
    await expect(testPage.locator('[data-slot="dropdown-menu-content"]')).toHaveCount(0);
    for (const label of ["Cancel", "Delete"]) {
      const action = confirmation.getByRole("button", { name: label, exact: true });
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

    await confirmation.getByRole("button", { name: "Cancel", exact: true }).tap();
    await expect(confirmation).not.toBeVisible();
    await expect(trigger).toBeFocused();
    await expect(testPage).toHaveURL(/\/settings\/agents$/);
  });

  test("opens simple deletion in a sheet with touch-sized cancel and delete actions", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const { agent, profile: seedProfile } = await seededAgentProfile(
      apiClient,
      seedData.agentProfileId,
    );
    const profile = await apiClient.createAgentProfile(agent.id, "Mobile Delete Me", {
      model: seedProfile.model,
    });

    await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);
    await expect(testPage.getByText("Delete profile", { exact: true })).toBeVisible({
      timeout: 15_000,
    });

    const trigger = testPage.getByTestId("profile-delete-trigger");
    await trigger.tap();

    const confirmation = testPage.getByRole("dialog", { name: "Delete agent profile?" });
    await expect(confirmation).toBeVisible();
    await expect(testPage.getByRole("alertdialog")).toHaveCount(0);
    await waitForFiniteAnimations(confirmation);
    await prCapture.screenshot("mobile-agent-profile-delete-confirmation", {
      caption: "Mobile agent profile deletion confirmation sheet",
    });
    await expect
      .poll(async () =>
        testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      )
      .toBe(true);

    for (const label of ["Cancel", "Delete"]) {
      const action = confirmation.getByRole("button", { name: label, exact: true });
      await expect(action).toBeVisible();
      await expect
        .poll(async () => {
          const box = await action.boundingBox();
          return box ? Math.min(box.width, box.height) : null;
        })
        .toBeGreaterThanOrEqual(44);
    }

    await confirmation.getByRole("button", { name: "Cancel", exact: true }).tap();
    await expect(confirmation).not.toBeVisible();
    await expect(trigger).toBeVisible();
    await expect(trigger).toBeFocused();

    await trigger.tap();
    await testPage
      .getByRole("dialog", { name: "Delete agent profile?" })
      .getByTestId("agent-profile-delete-confirm")
      .tap();

    await expect(testPage).toHaveURL(/\/settings\/agents$/, { timeout: 15_000 });
  });

  test("keeps conflict actions visible with many tasks", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);

    const { agent, profile: seedProfile } = await seededAgentProfile(
      apiClient,
      seedData.agentProfileId,
    );
    const profile = await apiClient.createAgentProfile(agent.id, "Mobile Overflow Profile", {
      model: seedProfile.model,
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

    await testPage.getByTestId("profile-delete-trigger").tap();
    const confirmation = testPage.getByRole("dialog", { name: "Delete agent profile?" });
    await expect(confirmation).toBeVisible();
    await confirmation.getByTestId("agent-profile-delete-confirm").tap();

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
    const workspaceGroups = body.getByTestId("profile-conflict-workspace-group");
    const finalTask = body.getByText("Overflow task 39", { exact: true });

    await expect(workspaceGroups).toHaveCount(2);
    const alphaWorkspace = workspaceGroups.nth(0);
    await expect(alphaWorkspace.getByTestId("profile-conflict-workspace-name")).toHaveText(
      "E2E Workspace Alpha",
    );
    await expect(alphaWorkspace.getByText("Overflow task 0", { exact: true })).toBeVisible();

    const longNameWorkspace = workspaceGroups.nth(1);
    const longWorkspaceName = longNameWorkspace.getByTestId("profile-conflict-workspace-name");
    await expect(longWorkspaceName).toHaveText(
      "E2E Workspace With a Very Long Name That Must Wrap on Mobile",
    );
    await expect(longNameWorkspace.getByText("Overflow task 1", { exact: true })).toBeVisible();

    const scrollable = await body.evaluate((element) => ({
      scrollHeight: element.scrollHeight,
      clientHeight: element.clientHeight,
    }));
    expect(scrollable.scrollHeight).toBeGreaterThan(scrollable.clientHeight);

    const viewportHeight = await testPage.evaluate(() => window.innerHeight);
    const viewportWidth = await testPage.evaluate(() => window.innerWidth);
    const dialogBox = await conflictDialog.boundingBox();
    const titleBox = await title.boundingBox();
    const footerBox = await footer.boundingBox();
    const longWorkspaceNameFits = await longWorkspaceName.evaluate(
      (element) => element.scrollWidth <= element.clientWidth,
    );
    expect(dialogBox).not.toBeNull();
    expect(titleBox).not.toBeNull();
    expect(footerBox).not.toBeNull();
    expect(dialogBox!.x).toBeGreaterThanOrEqual(0);
    expect(dialogBox!.x + dialogBox!.width).toBeLessThanOrEqual(viewportWidth);
    expect(dialogBox!.y).toBeGreaterThanOrEqual(0);
    expect(dialogBox!.y + dialogBox!.height).toBeLessThanOrEqual(viewportHeight);
    expect(titleBox!.y).toBeGreaterThanOrEqual(dialogBox!.y);
    expect(titleBox!.y + titleBox!.height).toBeLessThanOrEqual(dialogBox!.y + dialogBox!.height);
    expect(footerBox!.y).toBeGreaterThanOrEqual(dialogBox!.y);
    expect(footerBox!.y + footerBox!.height).toBeLessThanOrEqual(dialogBox!.y + dialogBox!.height);
    expect(longWorkspaceNameFits).toBe(true);

    await body.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
    });
    await expect.poll(() => body.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);

    const finalTaskBox = await finalTask.boundingBox();
    expect(finalTaskBox).not.toBeNull();
    expect(finalTaskBox!.y).toBeGreaterThanOrEqual(dialogBox!.y);
    expect(finalTaskBox!.y + finalTaskBox!.height).toBeLessThanOrEqual(
      dialogBox!.y + dialogBox!.height,
    );
    const footerAfterBox = await footer.boundingBox();
    expect(footerAfterBox).not.toBeNull();
    expect(footerAfterBox!.y).toBeGreaterThanOrEqual(dialogBox!.y);
    expect(footerAfterBox!.y + footerAfterBox!.height).toBeLessThanOrEqual(
      dialogBox!.y + dialogBox!.height,
    );

    for (const label of ["Cancel", "Delete anyway"]) {
      const action = conflictDialog.getByRole("button", { name: label, exact: true });
      const box = await action.boundingBox();
      expect(box).not.toBeNull();
      expect(box!.height).toBeGreaterThanOrEqual(44);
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

    await conflictDialog.getByRole("button", { name: "Cancel", exact: true }).tap();
    await expect(conflictDialog).not.toBeVisible();
    const documentOverflow = await testPage.evaluate(() => ({
      scrollWidth: document.documentElement.scrollWidth,
      clientWidth: document.documentElement.clientWidth,
    }));
    expect(documentOverflow.scrollWidth).toBeLessThanOrEqual(documentOverflow.clientWidth);
    await apiClient.deleteAgentProfile(profile.id, true);
  });

  test("archives tasks from the agents list with touch controls", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    test.setTimeout(120_000);

    const { agent, profile: seedProfile } = await seededAgentProfile(
      apiClient,
      seedData.agentProfileId,
    );
    const profile = await apiClient.createAgentProfile(agent.id, "Mobile Archive Profile", {
      model: seedProfile.model,
    });
    const taskIds: string[] = [];

    async function openRowDeleteConfirmation() {
      const trigger = testPage.getByTestId(`profile-actions-menu-${profile.id}`);
      await trigger.tap();
      const menu = testPage.locator('[data-slot="dropdown-menu-content"]:visible');
      await expect(menu).toBeVisible();
      await waitForFiniteAnimations(menu);
      await menu.getByTestId(`delete-profile-${profile.id}`).tap();
      const confirmation = testPage.getByRole("dialog", { name: "Delete agent profile?" });
      await expect(confirmation).toBeVisible();
      return confirmation;
    }

    try {
      for (const title of ["Mobile archive task one", "Mobile archive task two"]) {
        const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, profile.id, {
          description: 'e2e:message("mobile profile archive test")',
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

      const firstConfirmation = await openRowDeleteConfirmation();
      await firstConfirmation.getByTestId("agent-profile-delete-confirm").tap();
      const conflictDialog = testPage.getByTestId("agent-profile-delete-conflict-dialog");
      await expect(conflictDialog).toBeVisible({ timeout: 10_000 });
      await prCapture.screenshot("mobile-profile-delete-conflict-default", {
        caption: "Mobile profile delete conflict with task archiving off",
      });
      await conflictDialog.getByRole("button", { name: "Cancel", exact: true }).tap();
      await expect(conflictDialog).not.toBeVisible();
      await expect(testPage).toHaveURL(/\/settings\/agents$/);

      const secondConfirmation = await openRowDeleteConfirmation();
      await secondConfirmation.getByTestId("agent-profile-delete-confirm").tap();
      await expect(conflictDialog).toBeVisible({ timeout: 10_000 });
      await waitForFiniteAnimations(conflictDialog);
      const archiveToggle = conflictDialog.getByTestId("profile-conflict-archive-toggle");
      const toggleBox = await archiveToggle.boundingBox();
      expect(toggleBox).not.toBeNull();
      expect(toggleBox!.height).toBeGreaterThanOrEqual(44);
      await archiveToggle.tap();
      await expect(
        conflictDialog.getByRole("checkbox", { name: "Also archive these tasks" }),
      ).toHaveAttribute("aria-checked", "true");

      const archiveAndDelete = conflictDialog.getByRole("button", {
        name: "Archive 2 tasks and delete profile",
      });
      const actionBox = await archiveAndDelete.boundingBox();
      expect(actionBox).not.toBeNull();
      expect(actionBox!.height).toBeGreaterThanOrEqual(44);
      await expect
        .poll(async () =>
          testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
        )
        .toBe(true);
      await prCapture.screenshot("mobile-profile-delete-archive-selected", {
        caption: "Mobile profile delete with task archiving selected",
      });

      const forcedDeleteResponse = testPage.waitForResponse(
        (response) =>
          response.request().method() === "DELETE" &&
          response.url().includes(profile.id) &&
          new URL(response.url()).searchParams.get("force") === "true",
      );
      await archiveAndDelete.tap();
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
});
