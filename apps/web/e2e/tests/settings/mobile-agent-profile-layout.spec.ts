import { openProfileRow } from "../../helpers/agent-profile-page";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { test, expect } from "../../fixtures/test-base";
import { openAgentsPageMenu } from "../../helpers/agents-settings-menus";
import { seededAgentProfile } from "../../helpers/seeded-agent-profile";

test.describe("Agent settings profile layout on mobile", () => {
  test("keeps creation reachable without horizontal overflow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // The seeded profile's owner is stable; list order is not, and a virtual
    // family such as Dynamic can sort first with no profiles of its own.
    const { agent } = await seededAgentProfile(apiClient, seedData.agentProfileId);

    await testPage.goto("/settings/agents");

    await expect
      .poll(
        async () =>
          testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
        { timeout: 15_000 },
      )
      .toBe(true);

    const card = testPage.getByTestId(`agent-group-${agent.name}`);
    const newProfile = card
      .getByTestId(`agent-profiles-${agent.name}`)
      .getByTestId(`new-profile-${agent.name}`);
    await expect(newProfile).toBeVisible({ timeout: 15_000 });
    await expect
      .poll(
        async () => {
          const box = await newProfile.boundingBox();
          return box ? Math.min(box.width, box.height) : null;
        },
        { timeout: 10_000 },
      )
      .toBeGreaterThanOrEqual(44);

    const menuTrigger = testPage.getByTestId("agents-page-menu-trigger");
    await expect(menuTrigger).toBeVisible();
    await expect
      .poll(
        async () => {
          const box = await menuTrigger.boundingBox();
          return box ? Math.min(box.width, box.height) : null;
        },
        { timeout: 10_000 },
      )
      .toBeGreaterThanOrEqual(44);
    await expect
      .poll(
        async () => {
          const box = await testPage.getByTestId("install-agents-button").boundingBox();
          return box ? box.height : null;
        },
        { timeout: 10_000 },
      )
      .toBeGreaterThanOrEqual(44);

    const menu = await openAgentsPageMenu(testPage, { touch: true });
    for (const testId of [
      "runtime-updates-button",
      "agent-options-trigger",
      "open-host-shell",
      "rescan-agents-button",
      "new-agent-button",
    ]) {
      const control = menu.getByTestId(testId);
      await expect(control).toBeVisible();
      await expect
        .poll(
          async () => {
            const box = await control.boundingBox();
            return box ? box.height : null;
          },
          { timeout: 10_000 },
        )
        .toBeGreaterThanOrEqual(44);
    }
    await testPage.keyboard.press("Escape");
    await expect(menu).toHaveCount(0);

    await newProfile.tap();
    await expect(testPage).toHaveURL(
      new RegExp(`/settings/agents/${encodeURIComponent(agent.name)}\\?mode=create$`),
    );
  });

  test("wraps the saved fallback summary without horizontal overflow", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { agent, profile: seedProfile } = await seededAgentProfile(
      apiClient,
      seedData.agentProfileId,
    );

    const fallbackModel = `saved-explicit-model-${"x".repeat(128)}`;
    const profileName = "Mobile fallback summary";
    let profileId: string | undefined;

    try {
      await testPage.goto("/settings/agents");
      const seededRow = testPage
        .getByTestId("agent-profile-row")
        .filter({ hasText: seedProfile.name });
      await expect(seededRow).toBeVisible({ timeout: 15_000 });

      const profile = await apiClient.createAgentProfile(agent.id, profileName, {
        model: seedProfile.model,
        fallback_model: fallbackModel,
      });
      profileId = profile.id;
      await testPage.reload();

      const row = testPage.getByTestId("agent-profile-row").filter({ hasText: profile.name });
      await expect(row).toBeVisible({ timeout: 15_000 });
      await expect
        .poll(
          async () =>
            testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
          { timeout: 15_000 },
        )
        .toBe(true);
      const summary = row.getByTestId("agent-profile-summary");
      await expect(summary).toHaveText(`${profile.model}, fallback: ${fallbackModel}`);
      await expect(summary).toBeVisible();
      await expect(async () => {
        const geometry = await summary.evaluate((element) => {
          const owner = element.closest('[data-testid="agent-profile-row"]');
          if (!owner) throw new Error("Fallback summary has no profile row");
          return {
            summary: element.getBoundingClientRect().toJSON(),
            row: owner.getBoundingClientRect().toJSON(),
            scrollWidth: element.scrollWidth,
            clientWidth: element.clientWidth,
            scrollHeight: element.scrollHeight,
            clientHeight: element.clientHeight,
          };
        });
        // Clipped text overflows its box, so the summary must not truncate.
        expect(geometry.scrollWidth).toBeLessThanOrEqual(geometry.clientWidth);
        expect(geometry.scrollHeight).toBeLessThanOrEqual(geometry.clientHeight);
        expect(geometry.summary.width).toBeGreaterThan(0);
        expect(geometry.summary.height).toBeGreaterThan(0);
        expect(geometry.summary.x).toBeGreaterThanOrEqual(geometry.row.x - 1);
        expect(geometry.summary.x + geometry.summary.width).toBeLessThanOrEqual(
          geometry.row.x + geometry.row.width + 1,
        );
        expect(geometry.summary.y).toBeGreaterThanOrEqual(geometry.row.y - 1);
        expect(geometry.summary.y + geometry.summary.height).toBeLessThanOrEqual(
          geometry.row.y + geometry.row.height + 1,
        );
      }).toPass({ timeout: 5_000 });
    } finally {
      if (profileId) {
        await apiClient.deleteAgentProfile(profileId, true);
      }
    }
  });
});

test("keeps the saved profile header within 32px of its form", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const { agent, profile } = await seededAgentProfile(apiClient, seedData.agentProfileId);
  await testPage.goto(`/settings/agents/${encodeURIComponent(agent.name)}/profiles/${profile.id}`);
  const heading = testPage.getByRole("heading", { level: 2 }).first();
  await expect(heading).toBeVisible();
  const header = heading.locator("../..");
  const form = testPage.locator("fieldset").first();
  await expect(form).toBeVisible();
  const headerBox = await header.boundingBox();
  const formBox = await form.boundingBox();
  expect(headerBox).not.toBeNull();
  expect(formBox).not.toBeNull();
  const gap = formBox!.y - headerBox!.y - headerBox!.height;
  expect(gap).toBeGreaterThanOrEqual(0);
  expect(gap).toBeLessThanOrEqual(32);
  await testPage.screenshot({
    path: test.info().outputPath("saved-profile-spacing.png"),
    fullPage: true,
  });
});

test("opens a launch row and the heading menu on a phone", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  const { agent, profile } = await seededAgentProfile(apiClient, seedData.agentProfileId);
  await testPage.goto(`/settings/agents/${encodeURIComponent(agent.name)}/profiles/${profile.id}`);
  await openProfileRow(testPage, "profile-env-vars-row", { touch: true });
  await assertNoDocumentHorizontalOverflow(testPage, "open profile row");

  const menu = testPage.getByTestId("profile-actions-menu");
  const box = await menu.boundingBox();
  expect(Math.min(box!.width, box!.height)).toBeGreaterThanOrEqual(44);
  await menu.tap();
  await expect(testPage.getByTestId("duplicate-profile-header")).toBeVisible();
  await expect(testPage.getByTestId("profile-delete-trigger")).toBeVisible();

  await testPage.getByTestId("duplicate-profile-header").tap();
  const dialog = testPage.getByTestId("profile-duplicate-dialog");
  await expect(dialog.getByTestId("profile-duplicate-confirm")).toBeVisible();
  await assertNoDocumentHorizontalOverflow(testPage, "duplicate dialog");
});
