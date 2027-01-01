import { test, expect } from "../../fixtures/test-base";
import { confirmProfileDuplicate, openProfileRow } from "../../helpers/agent-profile-page";
import { seededAgentProfile } from "../../helpers/seeded-agent-profile";

/**
 * Verifies the agent profile duplicate flow:
 *
 * - At every width a /settings/agents profile row keeps Duplicate and Delete in
 *   its actions menu.
 * - Clicking it creates a "<source> Copy" profile that appears in the list
 *   without a page reload, copying the source's model.
 * - The copy is an independent profile with its own settings page.
 *
 * Uses the seeded default profile (like agent-profile-disable.spec.ts)
 * rather than creating one: the profile list is hydrated on the server, so a
 * freshly POSTed profile race-conditions with SSR.
 */
test.describe("Agent profile duplicate", () => {
  test("duplicates the seeded profile from the settings list", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const { agent, profile } = await seededAgentProfile(apiClient, seedData.agentProfileId);
    const copyName = `${profile.name} Copy`;

    try {
      await testPage.goto("/settings/agents");

      const row = testPage.getByTestId("agent-profile-row").filter({ hasText: profile.name });
      await expect(row).toBeVisible({ timeout: 15_000 });
      await row.getByTestId(`duplicate-profile-inline-${profile.id}`).click();
      await confirmProfileDuplicate(testPage);

      // Backend state: the copy is a new row with the source's model. The
      // duplicate POST is synchronous, so listAgents reflects it immediately.
      let copy: { id: string; model: string } | undefined;
      await expect
        .poll(
          async () => {
            const { agents: after } = await apiClient.listAgents();
            const afterAgent = after.find((a) => a.id === agent.id);
            copy = afterAgent?.profiles.find((p) => p.name === copyName);
            return copy?.id;
          },
          { timeout: 15_000 },
        )
        .toBeTruthy();
      expect(copy?.id).not.toBe(profile.id);
      expect(copy?.model).toBe(profile.model);

      // The copy row appears in the list without a reload. Its row link is
      // the unambiguous handle (the sidebar shows a sibling link with a
      // different accessible name).
      await expect(testPage.getByRole("link", { name: copyName, exact: true })).toBeVisible({
        timeout: 15_000,
      });

      // The copy has its own settings page showing the copied name.
      await testPage.goto(`/settings/agents/${agent.name}/profiles/${copy?.id}`);
      await expect(
        testPage.getByRole("heading", {
          name: new RegExp(copyName.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")),
        }),
      ).toBeVisible({ timeout: 15_000 });
    } finally {
      const { agents: cleanupAgents } = await apiClient.listAgents().catch(() => ({
        agents: [] as typeof agents,
      }));
      const cleanupAgent = cleanupAgents.find((a) => a.id === agent.id);
      const copy = cleanupAgent?.profiles.find((p) => p.name === copyName);
      if (copy) {
        await apiClient.deleteAgentProfile(copy.id, true).catch(() => {});
      }
    }
  });

  test("shows inline profile actions at tablet width", async ({
    tabletTestPage,
    apiClient,
    seedData,
  }) => {
    const { profile } = await seededAgentProfile(apiClient, seedData.agentProfileId);

    await tabletTestPage.goto("/settings/agents");

    await expect
      .poll(
        async () =>
          tabletTestPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
        { timeout: 15_000 },
      )
      .toBe(true);

    const row = tabletTestPage.getByTestId("agent-profile-row").filter({ hasText: profile.name });
    await expect(row).toBeVisible({ timeout: 15_000 });
    await expect(row.getByTestId(`duplicate-profile-inline-${profile.id}`)).toBeVisible();
    await expect(row.getByTestId(`delete-profile-inline-${profile.id}`)).toBeVisible();
  });

  test("duplicates from the profile page header and navigates to the copy", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const { agent, profile } = await seededAgentProfile(apiClient, seedData.agentProfileId);
    const copyName = `${profile.name} Copy`;

    try {
      await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);
      const headerDuplicate = testPage.getByTestId("duplicate-profile-header");
      await expect(headerDuplicate).toBeVisible({ timeout: 15_000 });
      await headerDuplicate.click();
      await confirmProfileDuplicate(testPage);

      // The copy exists server-side and the SPA navigates to its page (no
      // full reload: the URL changes to the copy's profile route).
      let copy: { id: string } | undefined;
      await expect
        .poll(
          async () => {
            const { agents: after } = await apiClient.listAgents();
            const afterAgent = after.find((a) => a.id === agent.id);
            copy = afterAgent?.profiles.find((p) => p.name === copyName);
            return copy?.id;
          },
          { timeout: 15_000 },
        )
        .toBeTruthy();
      expect(copy?.id).not.toBe(profile.id);
      await expect(testPage).toHaveURL(new RegExp(`/profiles/${copy?.id}$`), {
        timeout: 15_000,
      });

      // The copy page renders the copy's name in its header.
      await expect(
        testPage.getByRole("heading", {
          name: new RegExp(copyName.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")),
        }),
      ).toBeVisible({ timeout: 15_000 });
    } finally {
      const { agents: cleanupAgents } = await apiClient.listAgents().catch(() => ({
        agents: [] as typeof agents,
      }));
      const cleanupAgent = cleanupAgents.find((a) => a.id === agent.id);
      const copy = cleanupAgent?.profiles.find((p) => p.name === copyName);
      if (copy) {
        await apiClient.deleteAgentProfile(copy.id, true).catch(() => {});
      }
    }
  });
});

test("copies the chosen start values once and keeps the list open", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const { agent } = await seededAgentProfile(apiClient, seedData.agentProfileId);
  const source = await apiClient.createAgentProfile(agent.id, "Dialog source", {
    model: "mock-fast",
  });
  const copyName = "Dialog chosen copy";
  const copies = async () => {
    const { agents } = await apiClient.listAgents();
    return agents.flatMap((item) => item.profiles).filter((item) => item.name === copyName);
  };
  try {
    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`duplicate-profile-inline-${source.id}`).click();
    const dialog = testPage.getByTestId("profile-duplicate-dialog");
    const name = dialog.getByLabel("Profile name");
    await expect(name).toHaveValue("Dialog source Copy");
    await expect(name).toBeFocused();
    await name.fill(copyName);
    await dialog.getByRole("button", { name: "Profile start model settings" }).click();
    await testPage.getByRole("option", { name: /Mock Smart/ }).click();
    await testPage.keyboard.press("Escape");
    await dialog.getByTestId("profile-duplicate-confirm").dblclick();

    await expect(dialog).toHaveCount(0);
    await expect(testPage).toHaveURL(/\/settings\/agents$/);
    await expect(testPage.getByRole("link", { name: copyName, exact: true })).toBeFocused();
    await testPage.reload();
    await expect(testPage.getByRole("link", { name: copyName, exact: true })).toBeVisible();
    expect((await copies()).map((item) => item.model)).toEqual(["mock-smart"]);
  } finally {
    for (const copy of await copies()) await apiClient.deleteAgentProfile(copy.id, true);
    await apiClient.deleteAgentProfile(source.id, true);
  }
});

test("gives unsaved page changes to the copy and leaves the source as saved", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const { agent } = await seededAgentProfile(apiClient, seedData.agentProfileId);
  const source = await apiClient.createAgentProfile(agent.id, "Unsaved source", {
    model: "mock-fast",
  });
  await apiClient.updateAgentProfileMcpConfig(source.id, {
    enabled: true,
    servers: { local: { type: "stdio", command: "local-mcp" } },
  });
  let copyId: string | undefined;
  try {
    // The legacy MCP editor is offered for a workspace that has not imported it.
    await testPage.goto(
      `/settings/agents/${agent.name}/profiles/${source.id}?workspaceId=${seedData.workspaceId}`,
    );
    await openProfileRow(testPage, "profile-cli-flags-row");
    await testPage.getByTestId("cli-flag-new-flag-input").fill("--only-in-copy");
    await testPage.getByTestId("cli-flag-add-button").click();
    await openProfileRow(testPage, "profile-mcp-row");
    await testPage.getByRole("button", { name: "Global profile legacy configuration" }).click();
    await testPage.getByTestId("mcp-enabled").click();

    await testPage.getByTestId("duplicate-profile-header").click();
    const dialog = testPage.getByTestId("profile-duplicate-dialog");
    await expect(dialog).toContainText("unsaved changes");
    await dialog.getByRole("button", { name: "Cancel" }).click();
    await expect(testPage.getByTestId("settings-floating-save")).toBeVisible();
    await expect(testPage.getByTestId("mcp-enabled")).toHaveAttribute("data-state", "unchecked");

    await testPage.getByTestId("duplicate-profile-header").click();
    await confirmProfileDuplicate(testPage);
    await expect(testPage).not.toHaveURL(new RegExp(source.id), { timeout: 15_000 });
    copyId = testPage.url().split("/profiles/")[1];

    const flags = async (id: string) =>
      (await apiClient.getAgentProfile(id)).cliFlags.map((flag) => flag.flag);
    expect(await flags(copyId)).toContain("--only-in-copy");
    expect(await flags(source.id)).not.toContain("--only-in-copy");
    expect((await apiClient.getAgentProfileMcpConfig(copyId)).enabled).toBe(false);
    expect((await apiClient.getAgentProfileMcpConfig(source.id)).enabled).toBe(true);
  } finally {
    if (copyId) await apiClient.deleteAgentProfile(copyId, true);
    await apiClient.deleteAgentProfile(source.id, true);
  }
});

test("keeps the values after a failed copy and creates one on retry", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const { agent } = await seededAgentProfile(apiClient, seedData.agentProfileId);
  const source = await apiClient.createAgentProfile(agent.id, "Retry source", {
    model: "mock-fast",
  });
  const copyName = "Retried copy";
  let fail = true;
  await testPage.route(`**/api/v1/agent-profiles/${source.id}/duplicate`, async (route) => {
    if (!fail) return route.continue();
    fail = false;
    await route.fulfill({ status: 500, json: { error: "duplicate unavailable" } });
  });
  const copies = async () => {
    const { agents } = await apiClient.listAgents();
    return agents.flatMap((item) => item.profiles).filter((item) => item.name === copyName);
  };
  try {
    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`duplicate-profile-inline-${source.id}`).click();
    const dialog = testPage.getByTestId("profile-duplicate-dialog");
    const name = dialog.getByLabel("Profile name");
    const confirm = dialog.getByTestId("profile-duplicate-confirm");
    await name.fill("");
    await confirm.click();
    await expect(dialog.getByText("Profile name is required.")).toBeVisible();

    await name.fill(copyName);
    await confirm.click();
    await expect(dialog.getByRole("alert")).toContainText("duplicate unavailable");
    await expect(name).toHaveValue(copyName);

    await confirm.click();
    await expect(dialog).toHaveCount(0);
    expect(await copies()).toHaveLength(1);
  } finally {
    for (const copy of await copies()) await apiClient.deleteAgentProfile(copy.id, true);
    await apiClient.deleteAgentProfile(source.id, true);
  }
});
