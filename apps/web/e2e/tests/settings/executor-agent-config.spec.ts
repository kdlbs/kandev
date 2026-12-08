import fs from "node:fs";
import path from "node:path";
import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  MOCK_CODEX_CONFIG_BUNDLE_ID,
  portableConfigInfo,
  portableConfigSection,
  selectedBundleIds,
  selectPortableConfigBundle,
} from "./executor-agent-config-helpers";

const MODE_GROUP = "Authentication mode";
const MANAGED_MODE = "Kandev managed";
const EXECUTOR_MODE = "Use remote host credentials";

test.describe("portable agent configuration settings", () => {
  test("saves configuration independently from authentication and reloads it", async ({
    apiClient,
    backend,
    testPage,
  }) => {
    // The baseline E2E agent has no credentials by design. Add the mock Codex
    // alias for this settings-only scenario so the auth checkbox remains a real,
    // independently selectable control without requiring provider secrets.
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
    const configDir = path.join(backend.tmpDir, ".mock-agent");
    fs.mkdirSync(configDir, { recursive: true });
    fs.writeFileSync(path.join(configDir, "settings.json"), '{"source":"settings"}\n');
    const catalog = await apiClient.listAgentConfigBundles();
    expect(
      catalog.bundles.some(
        (bundle) => bundle.id === MOCK_CODEX_CONFIG_BUNDLE_ID && bundle.agent_id === "codex-acp",
      ),
    ).toBe(true);

    const executor = await apiClient.createExecutor("E2E portable config executor", "local_docker");
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: "E2E portable config profile",
      config: {},
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    });

    try {
      await testPage.goto(`/settings/executors/${profile.id}`);

      const agentTrigger = testPage.getByRole("button", { name: /Mock Codex/ });
      await expect(agentTrigger).toBeVisible();
      await agentTrigger.click();

      const section = portableConfigSection(testPage, "codex-acp");
      await expect(section).toBeVisible();
      const info = portableConfigInfo(testPage, "codex-acp");
      await expect(info).toBeVisible();
      await info.hover();
      await expect(testPage.getByRole("tooltip")).toContainText("without changes");

      await selectPortableConfigBundle(testPage, MOCK_CODEX_CONFIG_BUNDLE_ID, "codex-acp");
      await expect(
        section
          .getByTestId(`portable-config-bundle-${MOCK_CODEX_CONFIG_BUNDLE_ID}`)
          .getByRole("checkbox"),
      ).toBeChecked();

      await expect(agentTrigger).toHaveAttribute("aria-expanded", "true");
      const authChoice = testPage.getByRole("checkbox", { name: "Copy auth files" }).first();
      await expect(authChoice).toBeVisible();
      await authChoice.click();
      await expect(authChoice).toBeChecked();

      const saveButton = testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" });
      await expect(saveButton).toBeEnabled();
      await saveButton.click();
      await expect(
        testPage.getByTestId("toast-message").getByText("Profile saved", { exact: true }),
      ).toBeVisible();

      const saved = await apiClient.getExecutorProfile(executor.id, profile.id);
      expect(selectedBundleIds(saved.config)).toEqual([MOCK_CODEX_CONFIG_BUNDLE_ID]);
      expect(JSON.parse(saved.config?.remote_credentials ?? "[]").length).toBeGreaterThan(0);

      await testPage.reload();
      await testPage.getByRole("button", { name: /Mock Codex/ }).click();
      await expect(section).toBeVisible();
      await expect(
        section
          .getByTestId(`portable-config-bundle-${MOCK_CODEX_CONFIG_BUNDLE_ID}`)
          .getByRole("checkbox"),
      ).toBeChecked();
    } finally {
      await apiClient.deleteExecutor(executor.id).catch(() => {});
      await backend.restart();
    }
  });
});

test.describe("remote credentials authentication mode", () => {
  test("keeps a legacy profile automatic on an unrelated save", async ({ apiClient, testPage }) => {
    const executor = await apiClient.createExecutor("E2E auth mode legacy", "local_docker");
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: "E2E auth mode legacy profile",
      config: {},
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    });

    try {
      await testPage.goto(`/settings/executors/${profile.id}`);
      const group = testPage.getByRole("radiogroup", { name: MODE_GROUP });
      await expect(group).toBeVisible();
      await expect(testPage.getByRole("radio", { name: MANAGED_MODE })).toHaveAttribute(
        "aria-checked",
        "false",
      );
      await expect(testPage.getByRole("radio", { name: EXECUTOR_MODE })).toHaveAttribute(
        "aria-checked",
        "false",
      );

      await expect(testPage.getByRole("radio", { name: EXECUTOR_MODE })).toBeEnabled();
      await testPage.getByRole("radio", { name: EXECUTOR_MODE }).press("Space");
      await expect(testPage.getByRole("radio", { name: EXECUTOR_MODE })).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(
        testPage.getByRole("status").filter({ hasText: "Kandev reuses existing logins" }),
      ).toBeVisible();

      const floatingSave = testPage.getByTestId("settings-floating-save");
      await floatingSave.getByRole("button", { name: "Reset" }).click();
      await expect(testPage.getByRole("radio", { name: EXECUTOR_MODE })).toHaveAttribute(
        "aria-checked",
        "false",
      );
      await expect(
        testPage.getByRole("status").filter({ hasText: "Kandev managed is the default" }),
      ).toBeVisible();

      await testPage.locator("#profile-name").fill("E2E auth mode legacy renamed");
      const saveResponse = waitForHttp(
        testPage,
        "PATCH",
        /^\/api\/v1\/executors\/[^/]+\/profiles\/[^/]+$/,
        { predicate: (response) => response.ok() },
      );
      await floatingSave.getByRole("button", { name: "Save changes" }).click();
      const request = (await saveResponse).request();
      expect(request.postDataJSON().config).not.toHaveProperty("auth_mode");
      await expect
        .poll(
          async () =>
            (await apiClient.getExecutorProfile(executor.id, profile.id)).config?.auth_mode,
        )
        .toBeUndefined();
    } finally {
      await apiClient.deleteExecutor(executor.id).catch(() => {});
    }
  });

  test("saves, reloads, and hides managed credential controls in executor mode", async ({
    apiClient,
    backend,
    testPage,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
    const executor = await apiClient.createExecutor("E2E auth mode explicit", "local_docker");
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: "E2E auth mode explicit profile",
      config: {},
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    });

    try {
      await testPage.goto(`/settings/executors/${profile.id}`);
      await expect(testPage.getByRole("radiogroup", { name: MODE_GROUP })).toBeVisible();
      await testPage.getByRole("button", { name: /Mock Codex/ }).click();
      const fileAuth = testPage.getByRole("checkbox", { name: "Copy auth files" }).first();
      const secretAuth = testPage.getByRole("checkbox", { name: "Provide secret" }).first();
      await expect(fileAuth).toBeVisible();
      await expect(secretAuth).toBeVisible();

      await testPage.getByRole("radio", { name: EXECUTOR_MODE }).check();
      await expect(
        testPage.getByRole("status").filter({ hasText: "Kandev reuses existing logins" }),
      ).toBeVisible();
      await expect(testPage.getByText("Git Identity")).toBeVisible();
      await expect(fileAuth).toHaveCount(0);
      await expect(secretAuth).toHaveCount(0);

      const floatingSave = testPage.getByTestId("settings-floating-save");
      const saveResponse = waitForHttp(
        testPage,
        "PATCH",
        /^\/api\/v1\/executors\/[^/]+\/profiles\/[^/]+$/,
        { predicate: (response) => response.ok() },
      );
      await floatingSave.getByRole("button", { name: "Save changes" }).click();
      const request = (await saveResponse).request();
      expect(request.postDataJSON().config.auth_mode).toBe("executor");
      await expect
        .poll(async () => (await apiClient.getExecutorProfile(executor.id, profile.id)).config)
        .toMatchObject({ auth_mode: "executor" });

      await testPage.reload();
      await expect(testPage.getByRole("radio", { name: EXECUTOR_MODE })).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(testPage.getByText("Git Identity")).toBeVisible();
      await testPage.getByRole("button", { name: /Mock Codex/ }).click();
      await expect(testPage.getByRole("checkbox", { name: "Copy auth files" })).toHaveCount(0);
      await expect(testPage.getByRole("checkbox", { name: "Provide secret" })).toHaveCount(0);
    } finally {
      await apiClient.deleteExecutor(executor.id).catch(() => {});
      await backend.restart();
    }
  });
});

test.describe("remote profile create defaults", () => {
  test("keeps mode labels inside the group at the phone and desktop breakpoints", async ({
    testPage,
  }) => {
    await testPage.goto("/settings/executors/new/ssh");
    const group = testPage.getByRole("radiogroup", { name: MODE_GROUP });
    const managed = testPage.locator("label").filter({ hasText: MANAGED_MODE });
    const executor = testPage.locator("label").filter({ hasText: EXECUTOR_MODE });
    await expect(group).toBeVisible();

    await testPage.setViewportSize({ width: 767, height: 900 });
    const stackedGroup = await group.boundingBox();
    const stackedManaged = await managed.boundingBox();
    const stackedExecutor = await executor.boundingBox();
    expect(stackedGroup).not.toBeNull();
    expect(stackedManaged).not.toBeNull();
    expect(stackedExecutor).not.toBeNull();
    expect(stackedManaged!.y).toBeLessThan(stackedExecutor!.y);
    for (const box of [stackedManaged!, stackedExecutor!]) {
      expect(box.x).toBeGreaterThanOrEqual(stackedGroup!.x - 1);
      expect(box.x + box.width).toBeLessThanOrEqual(stackedGroup!.x + stackedGroup!.width + 1);
    }

    await testPage.setViewportSize({ width: 768, height: 900 });
    const inlineManaged = await managed.boundingBox();
    const inlineExecutor = await executor.boundingBox();
    expect(inlineManaged).not.toBeNull();
    expect(inlineExecutor).not.toBeNull();
    expect(Math.abs(inlineManaged!.y - inlineExecutor!.y)).toBeLessThanOrEqual(1);
    expect(inlineManaged!.x).toBeLessThan(inlineExecutor!.x);
  });

  test("starts SSH in executor mode and the other remote types in managed mode", async ({
    testPage,
  }) => {
    const cases = [
      { type: "ssh", mode: EXECUTOR_MODE },
      { type: "remote_docker", mode: MANAGED_MODE },
      { type: "k8s", mode: MANAGED_MODE },
      { type: "local_docker", mode: MANAGED_MODE },
      { type: "sprites", mode: MANAGED_MODE },
    ];
    for (const entry of cases) {
      await testPage.goto(`/settings/executors/new/${entry.type}`);
      await expect(testPage.getByRole("radiogroup", { name: MODE_GROUP })).toBeVisible();
      await expect(testPage.getByRole("radio", { name: entry.mode })).toHaveAttribute(
        "aria-checked",
        "true",
      );
    }
  });
});

test.describe("SSH profile creation auth mode", () => {
  test("retains the parent after a rejected rollback and saves the managed mode on retry", async ({
    backend,
    testPage,
  }) => {
    const name = `E2E SSH auth mode ${Date.now()}`;
    const executorId = "pr-auth-executor";
    const profilePayloads: Array<{ config?: Record<string, string> }> = [];
    let executorCreates = 0;
    let executorUpdates = 0;
    const destination = {
      id: "pr-auth-ssh-route",
      name: "PR auth SSH route",
      host: "fixture.invalid",
      port: 22,
      user: "builder",
      identity_id: "public-fixture",
      fingerprint: "public-pin",
      public_key: "",
      version: 1,
      revision: 1,
      verified_route: "pr-auth-stamp",
    };
    await testPage.route("**/api/v1/ssh/managed/connections", (route) =>
      route.fulfill({ json: [{ destination, stamp: "pr-auth-stamp" }] }),
    );
    await testPage.route("**/api/v1/ssh/test", (route) =>
      route.fulfill({
        json: {
          success: true,
          platform: "linux/amd64",
          git_version: "git version 2.44.0",
          agentctl_action: "needs_upload",
          steps: [],
        },
      }),
    );
    await testPage.route("**/api/v1/executors", async (route) => {
      if (route.request().method() !== "POST") return route.fallback();
      executorCreates += 1;
      return route.fulfill({
        json: {
          id: executorId,
          name,
          type: "ssh",
          status: "active",
          is_system: false,
          config: { ssh_connection_id: destination.id, ssh_connection_stamp: "pr-auth-stamp" },
        },
      });
    });
    await testPage.route(`**/api/v1/executors/${executorId}`, async (route) => {
      if (route.request().method() === "GET") {
        return route.fulfill({
          json: {
            id: executorId,
            name,
            type: "ssh",
            status: "active",
            is_system: false,
            config: { ssh_connection_id: destination.id, ssh_connection_stamp: "pr-auth-stamp" },
          },
        });
      }
      if (route.request().method() === "PATCH") {
        executorUpdates += 1;
        return route.fulfill({ json: { success: true } });
      }
      if (route.request().method() === "DELETE") {
        return route.fulfill({ json: { success: false } });
      }
      return route.fallback();
    });
    await testPage.route(`**/api/v1/executors/${executorId}/profiles`, async (route) => {
      if (route.request().method() !== "POST") return route.fallback();
      profilePayloads.push(route.request().postDataJSON());
      if (profilePayloads.length === 1) {
        return route.fulfill({
          status: 500,
          contentType: "application/json",
          body: JSON.stringify({ error: "profile create failed" }),
        });
      }
      return route.fulfill({
        json: {
          id: "pr-auth-profile",
          executor_id: executorId,
          name,
          config: profilePayloads.at(-1)?.config ?? {},
          prepare_script: "",
          cleanup_script: "",
          created_at: new Date().toISOString(),
          updated_at: new Date().toISOString(),
        },
      });
    });

    const release = await backend.useEnv({ KANDEV_FEATURES_SSH_CONNECTION_MANAGER: "true" });
    try {
      await testPage.goto("/settings/executors/new/ssh");
      await testPage.getByLabel("Name", { exact: true }).fill(name);
      await testPage.getByLabel("Shared connection", { exact: true }).selectOption(destination.id);
      await testPage.getByRole("button", { name: "Test executor", exact: true }).click();
      await expect(
        testPage
          .getByRole("status")
          .filter({ hasText: "SSH login succeeded and the remote platform is supported." }),
      ).toBeVisible();
      await testPage.getByRole("radio", { name: MANAGED_MODE }).check();

      await testPage.getByRole("button", { name: "Save", exact: true }).click();
      await expect.poll(() => profilePayloads.length).toBe(1);

      await testPage.getByRole("button", { name: "Save", exact: true }).click();
      await expect(testPage).toHaveURL(/\/settings\/executors\/pr-auth-profile$/);
      expect(executorCreates).toBe(1);
      expect(executorUpdates).toBe(1);
      expect(profilePayloads.at(-1)?.config?.auth_mode).toBe("managed");
    } finally {
      await release();
    }
  });
});
