import { test, expect } from "../../fixtures/test-base";
import { confirmProfileDuplicate } from "../../helpers/agent-profile-page";
import { seededAgentProfile } from "../../helpers/seeded-agent-profile";

/**
 * Mobile parity for the agent profile duplicate flow: the row-level
 * Duplicate control must be reachable by touch on a phone viewport (the
 * 44px hitbox), complete the same copy, and keep the document free of
 * horizontal overflow. Uses the seeded default profile like the desktop
 * spec: the /settings/agents list is server-hydrated, so a freshly POSTed
 * profile would race with SSR.
 */
test.describe("Mobile agent profile duplicate", () => {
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

      // No document-level horizontal overflow on the list page.
      await expect
        .poll(
          async () =>
            testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
          { timeout: 15_000 },
        )
        .toBe(true);

      const row = testPage.getByTestId("agent-profile-row").filter({ hasText: profile.name });
      await expect(row).toBeVisible({ timeout: 15_000 });
      // The inline action exposes a touch-sized hitbox (>= 44px).
      // Poll for the box: layout can settle a frame after visibility.
      const duplicate = row.getByTestId(`duplicate-profile-inline-${profile.id}`);
      await expect
        .poll(
          async () => {
            const box = await duplicate.boundingBox();
            if (!box) return null;
            return Math.min(box.width, box.height);
          },
          { timeout: 10_000 },
        )
        .toBeGreaterThanOrEqual(44);
      await duplicate.tap();
      await confirmProfileDuplicate(testPage, { touch: true });

      // The copy appears as its own row without a reload.
      await expect
        .poll(
          async () => {
            const { agents: after } = await apiClient.listAgents();
            const afterAgent = after.find((a) => a.id === agent.id);
            const copy = afterAgent?.profiles.find((p) => p.name === copyName);
            return copy?.id;
          },
          { timeout: 15_000 },
        )
        .toBeTruthy();

      await expect(testPage.getByRole("link", { name: copyName, exact: true })).toBeVisible({
        timeout: 15_000,
      });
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
    await testPage.getByTestId(`duplicate-profile-inline-${source.id}`).tap();
    const dialog = testPage.getByTestId("profile-duplicate-dialog");
    const name = dialog.getByLabel("Profile name");
    const confirm = dialog.getByTestId("profile-duplicate-confirm");
    await name.fill("");
    await confirm.tap();
    await expect(dialog.getByText("Profile name is required.")).toBeVisible();

    await name.fill(copyName);
    await confirm.tap();
    await expect(dialog.getByRole("alert")).toContainText("duplicate unavailable");
    await expect(name).toHaveValue(copyName);

    await confirm.tap();
    await expect(dialog).toHaveCount(0);
    expect(await copies()).toHaveLength(1);
  } finally {
    for (const copy of await copies()) await apiClient.deleteAgentProfile(copy.id, true);
    await apiClient.deleteAgentProfile(source.id, true);
  }
});
