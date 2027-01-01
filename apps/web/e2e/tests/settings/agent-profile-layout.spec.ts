import { test, expect } from "../../fixtures/test-base";
import { openAgentsPageMenu } from "../../helpers/agents-settings-menus";
import { seededAgentProfile } from "../../helpers/seeded-agent-profile";

test.describe("Agent settings profile layout", () => {
  test("keeps profile creation as the quiet last line of the profile list", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    // Select the seeded profile's owner by identity: list order changes with
    // discovery, and a virtual family such as Dynamic can sort first with no
    // profiles of its own.
    const { agent } = await seededAgentProfile(apiClient, seedData.agentProfileId);

    await testPage.goto("/settings/agents");

    const card = testPage.getByTestId(`agent-group-${agent.name}`);
    const header = card.getByTestId(`agent-card-header-${agent.name}`);
    const newProfile = card
      .getByTestId(`agent-profiles-${agent.name}`)
      .getByTestId(`new-profile-${agent.name}`);
    await expect(newProfile).toBeVisible({ timeout: 15_000 });
    await expect(newProfile).toHaveAttribute(
      "href",
      `/settings/agents/${encodeURIComponent(agent.name)}?mode=create`,
    );
    await expect(header.getByTestId(`new-profile-${agent.name}`)).toHaveCount(0);
    await expect(card.getByTestId(`profile-count-${agent.name}`)).toHaveText(/^\d+ profiles?$/);

    await newProfile.click();
    await expect(testPage).toHaveURL(
      new RegExp(`/settings/agents/${encodeURIComponent(agent.name)}\\?mode=create$`),
    );
  });

  test("moves keyboard focus into a newly added profile", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { agent } = await seededAgentProfile(apiClient, seedData.agentProfileId);
    await testPage.goto(`/settings/agents/${encodeURIComponent(agent.name)}?mode=create`);

    const addProfile = testPage.getByRole("button", { name: "Add profile" }).last();
    await expect(addProfile).toBeVisible({ timeout: 15_000 });
    await addProfile.focus();
    await addProfile.press("Enter");

    const nameFields = testPage.getByTestId("profile-name-input");
    await expect(nameFields.last()).toBeFocused();
  });

  test("keeps Install agents and one page actions menu in the header", async ({ testPage }) => {
    await testPage.goto("/settings/agents");

    const trigger = testPage.getByTestId("agents-page-menu-trigger");
    await expect(trigger).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByTestId("install-agents-button")).toBeVisible();
    const menu = await openAgentsPageMenu(testPage);
    await expect(
      menu
        .getByRole("menuitem")
        .evaluateAll((elements) => elements.map((element) => element.getAttribute("data-testid"))),
    ).resolves.toEqual([
      "runtime-updates-button",
      "agent-options-trigger",
      "open-host-shell",
      "rescan-agents-button",
      "new-agent-button",
    ]);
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
