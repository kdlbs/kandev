import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import {
  expectNoHorizontalOverflow,
  expectTouchTarget,
  PORTABLE_CONFIG_BUNDLE_ID,
  portableConfigInfo,
  portableConfigSection,
  selectPortableConfigBundle,
} from "./executor-agent-config-helpers";

test.describe("portable agent configuration settings on mobile", () => {
  test("uses a bottom drawer and keeps bundle controls reachable", async ({
    apiClient,
    backend,
    testPage,
  }) => {
    const configDir = path.join(backend.tmpDir, ".mock-agent");
    fs.mkdirSync(configDir, { recursive: true });
    fs.writeFileSync(path.join(configDir, "settings.json"), '{"source":"settings"}\n');
    const executor = await apiClient.createExecutor("E2E mobile portable config", "local_docker");
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: "E2E mobile portable config profile",
      config: {},
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    });

    try {
      await testPage.goto(`/settings/executors/${profile.id}`);
      const agentTrigger = testPage.getByRole("button", { name: /Mock Not Configured/ });
      await expect(agentTrigger).toBeVisible();
      await agentTrigger.tap();

      const section = portableConfigSection(testPage);
      await expect(section).toBeVisible();

      const info = portableConfigInfo(testPage);
      await expectTouchTarget(info);
      await info.tap();
      const drawer = testPage.getByRole("dialog");
      await expect(drawer).toBeVisible();
      await expect(drawer).toContainText("Warm resumes keep the existing environment.");
      await testPage.keyboard.press("Escape");
      await expect(drawer).toBeHidden();

      const row = section.getByTestId(`portable-config-bundle-${PORTABLE_CONFIG_BUNDLE_ID}`);
      await expectTouchTarget(row);
      await selectPortableConfigBundle(testPage);
      await expectNoHorizontalOverflow(testPage);
    } finally {
      await apiClient.deleteExecutor(executor.id).catch(() => {});
    }
  });
});

test.describe("remote credentials authentication mode on mobile", () => {
  test("stacks full-width mode cards and saves the executor choice by touch", async ({
    apiClient,
    backend,
    testPage,
  }) => {
    let executorId: string | undefined;
    try {
      await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
      const executor = await apiClient.createExecutor("E2E mobile auth mode", "local_docker");
      executorId = executor.id;
      const profile = await apiClient.createExecutorProfile(executor.id, {
        name: "E2E mobile auth mode profile",
        config: {},
        prepare_script: "",
        cleanup_script: "",
        env_vars: [],
      });
      await testPage.goto(`/settings/executors/${profile.id}`);
      await expect(testPage.getByRole("radiogroup", { name: "Authentication mode" })).toBeVisible();
      const group = testPage.getByRole("radiogroup", { name: "Authentication mode" });
      const managedLabel = testPage.locator("label").filter({ hasText: "Kandev managed" });
      const executorLabel = testPage
        .locator("label")
        .filter({ hasText: "Use remote host credentials" });
      await expectTouchTarget(managedLabel);
      await expectTouchTarget(executorLabel);
      const groupBox = await group.boundingBox();
      const managedBox = await managedLabel.boundingBox();
      const executorBox = await executorLabel.boundingBox();
      expect(groupBox).not.toBeNull();
      expect(managedBox).not.toBeNull();
      expect(executorBox).not.toBeNull();
      expect(executorBox!.y).toBeGreaterThan(managedBox!.y);
      for (const box of [managedBox!, executorBox!]) {
        expect(box.x).toBeGreaterThanOrEqual(groupBox!.x - 1);
        expect(box.x + box.width).toBeLessThanOrEqual(groupBox!.x + groupBox!.width + 1);
        expect(box.width).toBeGreaterThanOrEqual(groupBox!.width - 1);
      }
      await expectNoHorizontalOverflow(testPage);

      const agentTrigger = testPage.getByRole("button", { name: /Mock Codex/ });
      await agentTrigger.tap();
      const fileAuth = testPage.getByRole("checkbox", { name: "Copy auth files" }).first();
      const secretAuth = testPage.getByRole("checkbox", { name: "Provide secret" }).first();
      await expect(fileAuth).toBeVisible();
      await expect(secretAuth).toBeVisible();

      await testPage.getByText("Use remote host credentials", { exact: true }).tap();
      await expect(
        testPage.getByRole("status").filter({ hasText: "Kandev reuses existing logins" }),
      ).toBeVisible();
      await expect(fileAuth).toHaveCount(0);
      await expect(secretAuth).toHaveCount(0);
      await expect(testPage.getByText("Git Identity")).toBeVisible();

      const floatingSave = testPage.getByTestId("settings-floating-save");
      await floatingSave.getByRole("button", { name: "Save changes" }).tap();
      await expect
        .poll(async () => (await apiClient.getExecutorProfile(executor.id, profile.id)).config)
        .toMatchObject({ auth_mode: "executor" });
      await testPage.reload();
      await expect(
        testPage.getByRole("radio", { name: "Use remote host credentials" }),
      ).toHaveAttribute("aria-checked", "true");
    } finally {
      if (executorId) await apiClient.deleteExecutor(executorId).catch(() => {});
      await backend.restart();
    }
  });
});
