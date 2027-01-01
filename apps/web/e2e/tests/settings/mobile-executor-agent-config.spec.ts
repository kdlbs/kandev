import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  expectNoHorizontalOverflow,
  expectTouchTarget,
  exposeAvailableConfigBundle,
  MOCK_CODEX_CONFIG_BUNDLE_ID,
  portableConfigInfo,
  portableConfigSection,
  selectPortableConfigBundle,
} from "./executor-agent-config-helpers";
import {
  interceptLLMProxyCatalog,
  waitForLLMProxyCatalogAdapter,
} from "../../helpers/llm-proxy-catalog";

test.describe("portable agent configuration settings on mobile", () => {
  test("uses a bottom drawer and keeps bundle controls reachable", async ({
    apiClient,
    backend,
    testPage,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
    const configDir = path.join(backend.tmpDir, ".mock-agent");
    fs.mkdirSync(configDir, { recursive: true });
    fs.writeFileSync(path.join(configDir, "settings.json"), '{"source":"settings"}\n');
    const catalog = await apiClient.listAgentConfigBundles();
    expect(catalog.bundles.some((bundle) => bundle.id === MOCK_CODEX_CONFIG_BUNDLE_ID)).toBe(true);
    await exposeAvailableConfigBundle(testPage, catalog.bundles, MOCK_CODEX_CONFIG_BUNDLE_ID);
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
      await testPage.getByRole("tab", { name: "Credentials" }).tap();
      await testPage.getByTestId("profile-add-agent").tap();
      await testPage.getByRole("option", { name: /Mock Codex/ }).tap();
      const agentTrigger = testPage.getByRole("button", { name: /Mock Codex/ });
      await expect(agentTrigger).toBeVisible();

      const section = portableConfigSection(testPage, "codex-acp");
      await expect(section).toBeVisible();

      const info = portableConfigInfo(testPage, "codex-acp");
      await expectTouchTarget(info);
      await info.tap();
      const drawer = testPage.getByRole("dialog");
      await expect(drawer).toBeVisible();
      await expect(drawer).toContainText("Warm resumes keep the existing environment.");
      await testPage.keyboard.press("Escape");
      await expect(drawer).toBeHidden();

      const row = section.getByTestId(`portable-config-bundle-${MOCK_CODEX_CONFIG_BUNDLE_ID}`);
      await expectTouchTarget(row);
      await selectPortableConfigBundle(testPage, MOCK_CODEX_CONFIG_BUNDLE_ID, "codex-acp");
      await expectNoHorizontalOverflow(testPage);
    } finally {
      await apiClient.deleteExecutor(executor.id).catch(() => {});
      await backend.restart();
    }
  });
});

test.describe("remote credentials authentication mode on mobile", () => {
  test("selects and persists executor sign-in through the one-row segmented radios", async ({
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
      await testPage.getByRole("tab", { name: "Credentials" }).tap();
      await testPage.getByTestId("profile-add-agent").tap();
      await testPage.getByRole("option", { name: /Mock Codex/ }).tap();
      await expect(testPage.getByRole("radiogroup", { name: "Sign-in method" })).toBeVisible();
      const group = testPage.getByRole("radiogroup", { name: "Sign-in method" });
      const managed = group.getByRole("radio", { name: "Kandev managed" });
      const executorChoice = group.getByRole("radio", { name: "Already on host" });
      await expectTouchTarget(managed);
      await expectTouchTarget(executorChoice);
      const groupBox = await group.boundingBox();
      const managedBox = await managed.boundingBox();
      const executorBox = await executorChoice.boundingBox();
      expect(groupBox).not.toBeNull();
      expect(managedBox).not.toBeNull();
      expect(executorBox).not.toBeNull();
      expect(Math.abs(executorBox!.y - managedBox!.y)).toBeLessThanOrEqual(1);
      expect(executorBox!.x).toBeGreaterThan(managedBox!.x);
      for (const box of [managedBox!, executorBox!]) {
        expect(box.x).toBeGreaterThanOrEqual(groupBox!.x - 1);
        expect(box.x + box.width).toBeLessThanOrEqual(groupBox!.x + groupBox!.width + 1);
      }
      await expectNoHorizontalOverflow(testPage);

      const agentTrigger = testPage.getByRole("button", { name: /Mock Codex/ });
      await expect(agentTrigger).toBeVisible();
      const fileAuth = testPage.getByRole("checkbox", { name: "Copy auth files" }).first();
      const secretAuth = testPage.getByRole("checkbox", { name: "Provide secret" }).first();
      await expect(fileAuth).toBeVisible();
      await expect(secretAuth).toBeVisible();

      await executorChoice.tap();
      await expect(executorChoice).toHaveAttribute("aria-checked", "true");
      await expect(
        testPage.getByRole("status").filter({ hasText: "Kandev reuses existing logins" }),
      ).toBeVisible();
      await expect(fileAuth).toHaveCount(0);
      await expect(secretAuth).toHaveCount(0);
      await expect(testPage.getByText("Commit identity")).toBeVisible();

      const floatingSave = testPage.getByTestId("settings-floating-save");
      await floatingSave.getByRole("button", { name: "Save changes" }).tap();
      await expect
        .poll(async () => (await apiClient.getExecutorProfile(executor.id, profile.id)).config)
        .toMatchObject({ auth_mode: "executor" });
      await testPage.reload();
      await testPage.getByRole("tab", { name: "Credentials" }).tap();
      await expect(testPage.getByRole("radio", { name: "Already on host" })).toHaveAttribute(
        "aria-checked",
        "true",
      );
    } finally {
      if (executorId) await apiClient.deleteExecutor(executorId).catch(() => {});
      await backend.restart();
    }
  });
});

test.describe("LLM proxy binding creation on mobile", () => {
  test("creates a profile with a handle-ready binding through the drawer", async ({
    apiClient,
    backend,
    testPage,
  }) => {
    let profileId: string | null = null;
    try {
      await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
      const secret = await apiClient.createSecret("E2E mobile create proxy", "mobile-value");
      await testPage.route("**/api/v1/docker/build", async (route) => {
        await route.fulfill({
          status: 200,
          contentType: "application/x-ndjson",
          body: JSON.stringify({ stream: "Successfully built\n" }) + "\n",
        });
      });
      await waitForLLMProxyCatalogAdapter(testPage, "codex-acp");
      await interceptLLMProxyCatalog(testPage, { agentId: "codex-acp", qualified: true });
      await testPage.goto("/settings/executors/new/local_docker");
      await testPage.getByRole("button", { name: "Use defaults" }).tap();
      await testPage.getByRole("button", { name: "Build Image" }).tap();
      await expect(testPage.getByText("Success", { exact: true })).toBeVisible();
      await testPage.getByRole("radio", { name: "Kandev managed" }).tap();
      await testPage.getByRole("button", { name: /Mock Codex/ }).tap();
      const configure = testPage.getByRole("button", { name: "Configure LLM proxy" });
      await expectTouchTarget(configure);
      await configure.tap();

      const editor = testPage.getByTestId("llm-proxy-binding-editor");
      await expect(editor).toBeVisible();
      await expect(editor).toHaveAttribute("data-slot", "drawer-content");
      await editor.getByRole("combobox", { name: "Workspace" }).tap();
      await testPage.getByRole("option", { name: "Global" }).tap();
      await editor.getByRole("combobox", { name: "Secret" }).tap();
      await testPage.getByRole("option", { name: secret.name }).tap();
      const apply = editor.getByRole("button", { name: "Apply" });
      await expectTouchTarget(apply);
      await apply.tap();

      const created = waitForHttp(testPage, "POST", /^\/api\/v1\/executors\/[^/]+\/profiles$/);
      const save = testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" });
      await expectTouchTarget(save);
      await save.tap();
      const payload = (await created).request().postDataJSON();
      expect(JSON.parse(payload.config.llm_proxy_bindings)["codex-acp"]).toMatchObject({
        mode: "a1_static",
        credentials: [{ route_id: "/openai", secret_id: secret.id }],
      });
      const response = await created;
      expect(response.ok()).toBe(true);
      const createdProfile = await response.json();
      expect(createdProfile.id).toBeTruthy();
      profileId = createdProfile.id;
      const persisted = await apiClient.getExecutorProfile(
        createdProfile.executor_id,
        createdProfile.id,
      );
      expect(
        JSON.parse(persisted.config.llm_proxy_bindings)["codex-acp"].credentials[0],
      ).toMatchObject({
        route_id: "/openai",
        secret_id: secret.id,
      });
      await expectNoHorizontalOverflow(testPage);
    } finally {
      if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => {});
      await backend.restart();
    }
  });
});
