import { test, expect } from "../../fixtures/test-base";
import { installRuntimeUpdateFixture } from "./agent-runtime-update-helpers";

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
  // @covers AC-AGENTS-CODEX-SETTINGS-001.2
  test("shows the CLI version, the discovery note, and persists a typed custom model", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);

    await testPage.goto("/settings/agents");
    await testPage.getByTestId("agent-diagnostics-mock-agent").locator("summary").click();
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
  test("shows the managed Codex ACP bridge version and package diagnostics", async ({
    testPage,
    prCapture,
  }) => {
    await installRuntimeUpdateFixture(testPage, {
      agentName: "codex-acp",
      displayName: "Codex",
      packageName: "@agentclientprotocol/codex-acp",
      currentVersion: "2.14.0",
      defaultVersion: "2.14.0",
      latestVersion: "2.14.0",
    });
    await testPage.goto("/settings/agents");

    const card = testPage.getByTestId("agent-group-codex-acp");
    const summary = card.getByTestId("session-runtime-codex-acp");
    await expect(summary).toContainText("ACP bridge · 2.14.0");
    await expect(summary).toContainText("Managed by Kandev");
    await expect(summary).not.toContainText("@agentclientprotocol/codex-acp");

    const diagnostics = card.getByTestId("agent-diagnostics-codex-acp");
    await expect(diagnostics).not.toHaveAttribute("open");
    await expect(diagnostics).toContainText("Package: @agentclientprotocol/codex-acp");
    await diagnostics.locator("summary").click();
    await expect(diagnostics).toHaveAttribute("open");
    await expect(diagnostics).toContainText("Package: @agentclientprotocol/codex-acp");
    await prCapture.screenshot("desktop-codex-bridge-diagnostics", {
      caption: "Managed Codex ACP bridge with its package in Diagnostics",
    });
  });
});
