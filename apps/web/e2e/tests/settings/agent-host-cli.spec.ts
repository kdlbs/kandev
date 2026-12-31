import { test, expect } from "../../fixtures/test-base";
import { openAgentRuntimeDetails } from "../../helpers/agents-settings-menus";
import { installCodexIdentityFixture } from "./agent-runtime-identity-helpers";

/**
 * Host CLI model discovery and version display (REQ-AGENTS-HOST-CLI-001,
 * REQ-AGENTS-HOST-CLI-002, REQ-AGENTS-HOST-CLI-004).
 *
 * The mock agent declares a host CLI (`cmd/mock-agent/host_cli.go`) so this
 * exercises the same `--version` and `codex app-server`-shaped `model/list`
 * exchange a real Claude Code or Codex CLI install would answer, without
 * depending on either being installed on the runner.
 */
test.describe("Agent host CLI version and model discovery", () => {
  // @covers AC-AGENTS-HOST-CLI-001.1, AC-AGENTS-CODEX-SETTINGS-001.2
  test("shows the CLI version, the discovery note, and persists a typed custom model", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);

    await testPage.goto("/settings/agents");
    await openAgentRuntimeDetails(testPage, "mock-agent");
    const versionLine = testPage.getByTestId("cli-version-mock-agent");
    await expect(versionLine).toBeVisible({ timeout: 15_000 });
    await expect(versionLine).toContainText("9.9.9");

    const { agents } = await apiClient.listAgents();
    const agent = agents.find((a) => a.name === "mock-agent") ?? agents[0];
    const profile = await apiClient.createAgentProfile(agent.id, "Host CLI discovery test", {
      model: "mock-fast",
    });

    try {
      await testPage.goto(`/settings/agents/${agent.name}/profiles/${profile.id}`);

      const trigger = testPage.getByRole("button", { name: "Profile start model settings" });
      await expect(trigger).toBeVisible({ timeout: 15_000 });

      // A manual refresh forces synchronous discovery so the note below does
      // not race the background warmup.
      await testPage.getByTestId("profile-refresh-capabilities").click();

      const note = testPage.getByTestId("model-discovery-note");
      await expect(note).toBeVisible({ timeout: 15_000 });
      await expect(note).toContainText("9.9.9");

      await trigger.click();
      await expect(
        testPage.getByRole("option").filter({ hasText: "Host CLI" }).first(),
      ).toBeVisible();
      const customModelId = "claude-opus-5-5";
      await testPage.getByPlaceholder("Filter models...").fill(customModelId);
      const customRow = testPage.getByTestId("model-config-custom-row");
      await expect(customRow).toBeVisible();
      await expect(customRow).toContainText(customModelId);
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
      const reloadedTrigger = testPage.getByRole("button", {
        name: "Profile start model settings",
      });
      await expect(reloadedTrigger).toBeVisible({ timeout: 15_000 });
      await expect(reloadedTrigger).toContainText(customModelId);
    } finally {
      await apiClient.deleteAgentProfile(profile.id, true);
    }
  });

  // @covers AC-AGENTS-CODEX-SETTINGS-001.1
  test("shows the managed Codex ACP bridge and package in runtime details", async ({
    testPage,
    prCapture,
  }) => {
    await installCodexIdentityFixture(testPage);
    await testPage.emulateMedia({ colorScheme: "dark" });
    await testPage.goto("/settings/agents");

    const card = testPage.getByTestId("agent-group-codex-acp");
    await expect(card.getByTestId("agent-runtime-info-codex-acp")).toBeVisible();
    await expect(card.getByTestId("session-runtime-codex-acp")).toHaveCount(0);
    await prCapture.screenshot("desktop-codex-compact-card", {
      caption: "Compact Codex card with runtime details closed",
    });
    await openAgentRuntimeDetails(testPage, "codex-acp");

    const details = testPage.getByRole("dialog", { name: "Codex runtime details" });
    await expect(details).toContainText("ACP bridge · 2.14.0");
    await expect(details).toContainText("Managed by Kandev");
    await expect(details.getByTestId("session-runtime-package-codex-acp")).toHaveText(
      "@agentclientprotocol/codex-acp",
    );
    await expect(details.getByTestId("cli-version-codex-acp")).toHaveText("0.177.1");
    await prCapture.screenshot("desktop-codex-runtime-details", {
      caption: "Managed Codex ACP bridge in the desktop runtime details popover",
    });
  });
});
