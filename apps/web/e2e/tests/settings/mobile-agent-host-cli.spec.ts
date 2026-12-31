import { test, expect } from "../../fixtures/test-base";
import { openAgentRuntimeDetails } from "../../helpers/agents-settings-menus";
import { installCodexIdentityFixture } from "./agent-runtime-identity-helpers";

/**
 * Phone variant of `agent-host-cli.spec.ts`: same discovery note and custom
 * model entry, through the viewport-contained popover the shared selector
 * already uses on narrow viewports.
 */
test.describe("Agent host CLI model discovery on mobile", () => {
  // @covers AC-AGENTS-CODEX-SETTINGS-001.2
  test("shows the discovery note and accepts a typed custom model ID", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);

    const { agents } = await apiClient.listAgents();
    const agent = agents.find((a) => a.name === "mock-agent") ?? agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Mobile host CLI test", {
      model: "mock-fast",
    });

    try {
      await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);

      const trigger = testPage.getByRole("button", { name: "Profile start model settings" });
      await expect(trigger).toBeVisible({ timeout: 15_000 });

      await testPage.getByTestId("profile-refresh-capabilities").click();
      await expect(testPage.getByTestId("model-discovery-note")).toBeVisible({ timeout: 15_000 });

      await trigger.click();
      await expect(
        testPage.getByRole("option").filter({ hasText: "Host CLI" }).first(),
      ).toBeVisible();
      const customModelId = "claude-opus-5-5";
      await testPage.getByPlaceholder("Filter models...").fill(customModelId);
      const customRow = testPage.getByTestId("model-config-custom-row");
      await expect(customRow).toBeVisible();
      await expect
        .poll(async () => (await customRow.boundingBox())?.height ?? 0)
        .toBeGreaterThanOrEqual(44);
      const bounds = await customRow.boundingBox();
      expect(bounds).not.toBeNull();
      expect(bounds!.height).toBeGreaterThanOrEqual(44);
      const viewport = testPage.viewportSize()!;
      expect(bounds!.x).toBeGreaterThanOrEqual(0);
      expect(bounds!.x + bounds!.width).toBeLessThanOrEqual(viewport.width);
      await customRow.click();
      await testPage.keyboard.press("Escape");
      await expect(customRow).toBeHidden();

      const saveButton = testPage.getByRole("button", { name: /^Save( changes)?$/i }).first();
      await expect(saveButton).toBeEnabled({ timeout: 10_000 });
      await saveButton.click();
      await expect(testPage.getByText(/unsaved changes/i)).toBeHidden({ timeout: 15_000 });

      const stored = await apiClient.getAgentProfile(profile.id);
      expect(stored.model).toBe(customModelId);

      await testPage.reload();
      await expect(trigger).toBeVisible({ timeout: 15_000 });
      await expect(trigger).toContainText(customModelId);
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true);
    }
  });

  // @covers AC-AGENTS-CODEX-SETTINGS-001.1
  test("shows the Codex ACP bridge and package in a touch-safe drawer", async ({
    testPage,
    prCapture,
  }) => {
    await installCodexIdentityFixture(testPage);
    await testPage.emulateMedia({ colorScheme: "dark" });
    await testPage.goto("/settings/agents");

    const card = testPage.getByTestId("agent-group-codex-acp");
    await expect(card.getByTestId("agent-runtime-info-codex-acp")).toBeVisible();
    await expect(card.getByTestId("session-runtime-codex-acp")).toHaveCount(0);
    await prCapture.screenshot("mobile-codex-compact-card", {
      caption: "Compact Codex card with runtime details closed on phone",
    });
    await openAgentRuntimeDetails(testPage, "codex-acp", { touch: true });

    const details = testPage.getByRole("dialog", { name: "Codex runtime details" });
    await expect(details).toContainText("ACP bridge · 2.14.0");
    await expect(details).toContainText("Managed by Kandev");
    await expect(details.getByTestId("session-runtime-package-codex-acp")).toHaveText(
      "@agentclientprotocol/codex-acp",
    );
    await expect(details.getByTestId("cli-version-codex-acp")).toHaveText("0.177.1");
    expect(await testPage.evaluate(() => document.documentElement.scrollWidth > innerWidth)).toBe(
      false,
    );
    await prCapture.screenshot("mobile-codex-runtime-details", {
      caption: "Managed Codex ACP bridge in the phone runtime details drawer",
    });
  });
});
