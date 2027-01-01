import { test, expect } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";

/**
 * Verifies the profile enable/disable flow:
 *
 * - The profile settings header toggle persists across reload.
 * - A disabled profile is hidden from the new-task dialog agent selector.
 * - The /settings/agents profile list reports the result as a Disabled badge on
 *   the row, and re-enabling restores the profile to task creation. The list has
 *   no toggle of its own: the header toggle is the single control.
 *
 * Each flow uses a disposable profile so parallel settings tests cannot edit
 * the same seeded profile at the same time.
 */
test.describe("Agent profile — enable/disable", () => {
  test("header toggle persists and disabled profile is hidden from task creation", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);

    const { agents } = await apiClient.listAgents();
    const agent = agents.find((item) => item.name === "mock-agent") ?? agents[0];
    const profile = await apiClient.createAgentProfile(
      agent.id,
      `Disable flow ${test.info().testId}`,
      { model: "mock-fast" },
    );
    const otherProfiles = agents
      .flatMap((a) => a.profiles ?? [])
      .filter((p) => p.id !== profile.id && !p.workspaceId && p.enabled !== false);

    try {
      // 1. Disable via the profile settings header toggle and save.
      await testPage.goto("/settings/agents");
      const profileRow = testPage
        .getByTestId("agent-profile-row")
        .filter({ has: testPage.getByRole("link", { name: profile.name, exact: true }) });
      await expect(profileRow).toBeVisible({ timeout: 15_000 });
      await profileRow.getByTestId("agent-profile-row-link").click();
      await expect(testPage).toHaveURL(new RegExp(`/settings/agents/.+/profiles/${profile.id}$`));
      const headerToggle = testPage.getByTestId("profile-enabled-toggle");
      await expect(headerToggle).toBeVisible({ timeout: 15_000 });
      await expect(headerToggle).toHaveAttribute("data-state", "checked");
      await headerToggle.click();
      await expect(headerToggle).toHaveAttribute("data-state", "unchecked");

      const saveButton = testPage.getByRole("button", { name: /^Save( changes)?$/i });
      await expect(saveButton).toHaveCount(1);
      await expect(saveButton).toBeEnabled({ timeout: 10_000 });
      await saveButton.click();
      await expect(testPage.getByTestId("settings-floating-save")).toHaveAttribute(
        "data-status",
        "saved",
        { timeout: 15_000 },
      );
      await expect
        .poll(async () => (await apiClient.getAgentProfile(profile.id)).enabled, {
          timeout: 15_000,
        })
        .toBe(false);

      // 2. Reload — the toggle must reflect the persisted disabled state.
      await testPage.reload();
      await expect(testPage.getByTestId("profile-enabled-toggle")).toHaveAttribute(
        "data-state",
        "unchecked",
        { timeout: 15_000 },
      );

      // 3. The disabled profile is not offered in the new-task dialog.
      const kanban = new KanbanPage(testPage);
      await kanban.goto();
      await testPage.reload({ waitUntil: "networkidle" });
      await kanban.createTaskButton.first().click();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible({ timeout: 15_000 });
      await testPage.getByTestId("task-title-input").fill("Disable profile e2e");
      await testPage
        .getByTestId("task-description-input")
        .fill("verifies disabled profile is hidden");

      // The disabled profile must not be offered as a choice. With the
      // seeded profile the only profile, the dialog renders the
      // no-compatible-agent state instead of a selector; with other enabled
      // profiles the selector lists them but never the disabled one.
      const agentSelector = testPage.getByTestId("agent-profile-selector");
      const emptyState = testPage.getByTestId("agent-profile-empty-state");
      if (otherProfiles.length === 0) {
        await expect(emptyState).toBeVisible({ timeout: 15_000 });
        await expect(emptyState).toContainText("No compatible agent profiles");
        await expect(agentSelector).toHaveCount(0);
      } else {
        await expect(agentSelector).toBeVisible({ timeout: 15_000 });
        await agentSelector.click();
        const listbox = testPage.getByRole("listbox");
        await expect(listbox.getByRole("option", { name: profile.name, exact: false })).toHaveCount(
          0,
        );
        const other = otherProfiles[0];
        await expect(listbox.getByRole("option", { name: other.name, exact: false })).toHaveCount(
          1,
        );
      }
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true);
    }
  });

  test("the settings list reflects disabling and re-enabling a profile", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(90_000);

    const { agents } = await apiClient.listAgents();
    const agent = agents.find((item) => item.name === "mock-agent") ?? agents[0];
    const profile = await apiClient.createAgentProfile(
      agent.id,
      `Disable list flow ${test.info().testId}`,
      { model: "mock-fast" },
    );

    // The list row is a card whose whole surface is an overlay link named by
    // the profile; matching the card through that link keeps the row unique
    // even when one profile's name is a prefix of another's.
    const row = testPage
      .getByTestId("agent-profile-row")
      .filter({ has: testPage.getByRole("link", { name: profile.name, exact: true }) });
    // The row reports the state as the last part of its one-line summary.
    const disabledBadge = row.getByText(/(^|, )Disabled$/);

    // The list carries no toggle of its own — the header toggle on the profile
    // page is the single control, and the row reports the result in its summary.
    const setEnabledFromProfilePage = async (enable: boolean) => {
      await row.getByTestId("agent-profile-row-link").click();
      await expect(testPage).toHaveURL(new RegExp(`/settings/agents/.+/profiles/${profile.id}$`));
      const headerToggle = testPage.getByTestId("profile-enabled-toggle");
      await expect(headerToggle).toBeVisible({ timeout: 15_000 });
      await expect(headerToggle).toHaveAttribute("data-state", enable ? "unchecked" : "checked");
      await headerToggle.click();
      await expect(headerToggle).toHaveAttribute("data-state", enable ? "checked" : "unchecked");

      const saveButton = testPage.getByRole("button", { name: /^Save( changes)?$/i });
      await expect(saveButton).toBeEnabled({ timeout: 10_000 });
      await saveButton.click();
      await expect(testPage.getByTestId("settings-floating-save")).toHaveAttribute(
        "data-status",
        "saved",
        { timeout: 15_000 },
      );
      await expect
        .poll(async () => (await apiClient.getAgentProfile(profile.id)).enabled, {
          timeout: 15_000,
        })
        .toBe(enable);

      await testPage.goto("/settings/agents");
      await expect(row).toBeVisible({ timeout: 15_000 });
    };

    try {
      await testPage.goto("/settings/agents");
      await expect(row).toBeVisible({ timeout: 15_000 });
      await expect(disabledBadge).toHaveCount(0);

      await setEnabledFromProfilePage(false);
      await expect(disabledBadge).toBeVisible();

      // Persisted across reload.
      await testPage.reload();
      await expect(disabledBadge).toBeVisible({ timeout: 15_000 });

      await setEnabledFromProfilePage(true);
      await expect(disabledBadge).toHaveCount(0);

      // Re-enabling restores the profile to task creation. With a single
      // enabled profile the dialog auto-selects it and hides the selector;
      // with multiple profiles it appears as an option in the open listbox.
      const kanban = new KanbanPage(testPage);
      await kanban.goto();
      await testPage.reload({ waitUntil: "networkidle" });
      await kanban.createTaskButton.first().click();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible({ timeout: 15_000 });
      const selector = testPage.getByTestId("agent-profile-selector");
      if (await selector.count()) {
        await selector.click();
        await expect(
          testPage.getByRole("listbox").getByRole("option", { name: profile.name, exact: false }),
        ).toHaveCount(1);
      } else {
        await expect(testPage.getByTestId("agent-profile-empty-state")).toHaveCount(0);
      }
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true);
    }
  });
});
