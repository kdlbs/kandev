import { expect, test } from "../../fixtures/test-base";
import { KanbanPage } from "../../pages/kanban-page";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  createModelVariationProfile,
  createMismatchedProfile,
  MODEL_VARIATION_BASE,
  UNIQUE_MODEL_VARIATION,
  UNADVERTISED_MODEL,
} from "../session/model-mismatch-warning-helpers";
import { chooseUnavailableModel } from "../../helpers/agent-profile-page";

test.describe("executor-authoritative model selection on mobile", () => {
  test("saves exact mode and restores dormant fallback settings by touch", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(60_000);
    const { agents } = await apiClient.listAgents();
    const agent = agents.find((item) => item.name === "mock-agent") ?? agents[0];
    if (!agent) throw new Error("The E2E fixture must provide an agent");
    const profile = await apiClient.createAgentProfile(agent.id, "Mobile exact model settings", {
      model: "mock-fast",
      fallback_model: "mock-smart",
      auto_fallback: false,
    });

    try {
      await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);
      const choice = testPage.getByTestId("profile-unavailable-choice");
      await expect(choice).toContainText("Use another model", { timeout: 15_000 });
      await chooseUnavailableModel(testPage, "Stop with an error", { touch: true });
      await expect(testPage.getByTestId("profile-fallback-model-field")).toHaveCount(0);
      await assertNoDocumentHorizontalOverflow(testPage, "unavailable model choice");

      const saveButton = testPage.getByRole("button", { name: /^Save( changes)?$/i }).first();
      await saveButton.tap();
      await expect(testPage.getByText(/unsaved changes/i)).toHaveCount(0, { timeout: 15_000 });
      await expect
        .poll(() => apiClient.getAgentProfile(profile.id))
        .toMatchObject({
          requireExactModel: true,
          fallbackModel: "mock-smart",
        });

      await testPage.reload();
      await expect(choice).toContainText("Stop with an error", { timeout: 15_000 });
      await chooseUnavailableModel(testPage, "Use another model", { touch: true });
      await expect(testPage.getByTestId("profile-fallback-model-field")).toContainText(
        "Mock Smart",
      );
      await testPage
        .getByRole("button", { name: /^Save( changes)?$/i })
        .first()
        .tap();
      await expect(testPage.getByText(/unsaved changes/i)).toHaveCount(0, { timeout: 15_000 });
      await expect
        .poll(() => apiClient.getAgentProfile(profile.id))
        .toMatchObject({
          requireExactModel: false,
          fallbackModel: "mock-smart",
        });
      await expect(
        testPage.evaluate(
          () => document.documentElement.scrollWidth <= document.documentElement.clientWidth,
        ),
      ).resolves.toBe(true);
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true).catch(() => {});
    }
  });

  test("keeps the host-mismatched profile reachable by touch", async ({ testPage, apiClient }) => {
    const profile = await createMismatchedProfile(apiClient, "Mobile host mismatch profile");
    try {
      const { agents } = await apiClient.listAgents();
      const agent = agents.find((item) => item.name === "mock-agent");
      if (!agent) throw new Error("The E2E fixture must provide a mock agent");
      await expect
        .poll(async () => {
          const { agents: available } = await apiClient.listAvailableAgents();
          return available.find((item) => item.name === agent.name)?.model_config.status;
        })
        .toBe("ok");
      await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);
      const modelSelector = testPage.getByRole("button", { name: "Profile start model settings" });
      await expect(modelSelector).toBeVisible({ timeout: 15_000 });
      await expect(modelSelector).toContainText(UNADVERTISED_MODEL);
      await assertNoDocumentHorizontalOverflow(testPage, "mobile profile start model unavailable");

      const kanban = new KanbanPage(testPage);
      await kanban.goto();
      await testPage.reload({ waitUntil: "networkidle" });
      await testPage.getByRole("button", { name: "Add task" }).tap();

      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      const selector = dialog.getByTestId("agent-profile-selector");
      await expect(selector).toBeVisible();
      await selector.tap();

      const option = testPage
        .getByRole("listbox")
        .getByRole("option", { name: profile.name, exact: false });
      await expect(option).toBeVisible();
      await expect(option).toBeEnabled();
      const warning = option.getByTestId("agent-profile-model-probe-warning");
      await expect(warning).toBeVisible();
      const warningText = `The host probe did not advertise ${UNADVERTISED_MODEL}. The selected executor will decide the model at launch.`;
      await expect(dialog).not.toContainText(warningText);
      await warning.tap();
      await expect(
        testPage
          .locator('[data-slot="drawer-content"][data-state="open"]')
          .filter({ hasText: warningText }),
      ).toBeVisible();
      await expect(
        testPage
          .locator('[data-slot="drawer-content"][data-state="open"]')
          .filter({ hasText: warningText }),
      ).toHaveCSS("transform", "none");
      expect(
        await testPage
          .locator('[data-slot="drawer-content"][data-state="open"]')
          .filter({ hasText: warningText })
          .evaluate((element) => getComputedStyle(element).zIndex),
      ).toBe("80");
      await assertNoDocumentHorizontalOverflow(testPage, "mobile model mismatch selector");
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true).catch(() => {});
    }
  });

  test("does not infer one host-advertised variation by touch without overflow", async ({
    testPage,
    apiClient,
  }) => {
    const profile = await createModelVariationProfile(
      apiClient,
      "Mobile no inferred host variation profile",
      "unique",
    );
    try {
      const kanban = new KanbanPage(testPage);
      await kanban.goto();
      await testPage.reload({ waitUntil: "networkidle" });
      await testPage.getByRole("button", { name: "Add task" }).tap();

      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      const selector = dialog.getByTestId("agent-profile-selector");
      await selector.tap();

      const option = testPage
        .getByRole("listbox")
        .getByRole("option", { name: profile.name, exact: false });
      await expect(option).toBeVisible();
      await expect(option).toBeEnabled();
      const warning = option.getByTestId("agent-profile-model-probe-warning");
      await expect(warning).toBeVisible();
      const warningText = `The host probe did not advertise ${MODEL_VARIATION_BASE}. The selected executor will decide the model at launch.`;
      await expect(warning).not.toHaveAccessibleName(UNIQUE_MODEL_VARIATION);
      await warning.tap();
      await expect(
        testPage
          .locator('[data-slot="drawer-content"][data-state="open"]')
          .filter({ hasText: warningText }),
      ).toBeVisible();
      await assertNoDocumentHorizontalOverflow(testPage, "mobile no inferred variation advisory");
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true).catch(() => {});
    }
  });
});
