import fs from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  interceptLLMProxyCatalog,
  waitForLLMProxyCatalogAdapter,
} from "../../helpers/llm-proxy-catalog";
import {
  MOCK_CODEX_CONFIG_BUNDLE_ID,
  exposeAvailableConfigBundle,
  portableConfigInfo,
  portableConfigSection,
  selectedBundleIds,
  selectPortableConfigBundle,
} from "./executor-agent-config-helpers";

const MODE_GROUP = "Authentication mode";
const EDIT_MODE_GROUP = "Sign-in method";
const MANAGED_MODE = "Kandev managed";
const EXECUTOR_MODE = "Use remote host credentials";
const EDIT_EXECUTOR_MODE = "Already on host";

async function openCredentialsTab(page: Page) {
  await page.getByRole("tab", { name: "Credentials" }).click();
}

async function addMockCodexAgent(page: Page) {
  await page.getByTestId("profile-add-agent").click();
  await page.getByRole("option", { name: /Mock Codex/ }).click();
}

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
    await exposeAvailableConfigBundle(testPage, catalog.bundles, MOCK_CODEX_CONFIG_BUNDLE_ID);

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
      await openCredentialsTab(testPage);
      await addMockCodexAgent(testPage);

      const agentTrigger = testPage.getByRole("button", { name: /Mock Codex/ });
      await expect(agentTrigger).toBeVisible();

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
      await openCredentialsTab(testPage);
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
      await openCredentialsTab(testPage);
      const group = testPage.getByRole("radiogroup", { name: EDIT_MODE_GROUP });
      await expect(group).toBeVisible();
      await expect(testPage.getByRole("radio", { name: MANAGED_MODE })).toHaveAttribute(
        "aria-checked",
        "false",
      );
      await expect(testPage.getByRole("radio", { name: EDIT_EXECUTOR_MODE })).toHaveAttribute(
        "aria-checked",
        "false",
      );

      await expect(testPage.getByRole("radio", { name: EDIT_EXECUTOR_MODE })).toBeEnabled();
      await testPage.getByRole("radio", { name: EDIT_EXECUTOR_MODE }).press("Space");
      await expect(testPage.getByRole("radio", { name: EDIT_EXECUTOR_MODE })).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(
        testPage.getByRole("status").filter({ hasText: "Kandev reuses existing logins" }),
      ).toBeVisible();

      const floatingSave = testPage.getByTestId("settings-floating-save");
      await floatingSave.getByRole("button", { name: "Reset" }).click();
      await expect(testPage.getByRole("radio", { name: EDIT_EXECUTOR_MODE })).toHaveAttribute(
        "aria-checked",
        "false",
      );
      await expect(
        testPage.getByRole("status").filter({ hasText: "Kandev managed is the default" }),
      ).toBeVisible();

      await testPage.getByRole("tab", { name: "General" }).click();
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
      await openCredentialsTab(testPage);
      await addMockCodexAgent(testPage);
      await expect(testPage.getByRole("radiogroup", { name: EDIT_MODE_GROUP })).toBeVisible();
      const fileAuth = testPage.getByRole("checkbox", { name: "Copy auth files" }).first();
      const secretAuth = testPage.getByRole("checkbox", { name: "Provide secret" }).first();
      await expect(fileAuth).toBeVisible();
      await expect(secretAuth).toBeVisible();

      await testPage.getByRole("radio", { name: EDIT_EXECUTOR_MODE }).check();
      await expect(
        testPage.getByRole("status").filter({ hasText: "Kandev reuses existing logins" }),
      ).toBeVisible();
      await expect(testPage.getByText("Commit identity")).toBeVisible();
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
      await openCredentialsTab(testPage);
      await expect(testPage.getByRole("radio", { name: EDIT_EXECUTOR_MODE })).toHaveAttribute(
        "aria-checked",
        "true",
      );
      await expect(testPage.getByText("Commit identity")).toBeVisible();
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
    await testPage.route("**/api/v1/ssh/managed/identities", (route) =>
      route.fulfill({
        json: [
          {
            id: "public-fixture",
            label: "Fixture identity",
            kind: "managed",
            public_key: "",
            fingerprint: "public-pin",
            generation: "fixture",
            version: 1,
          },
        ],
      }),
    );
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
      await testPage.getByLabel("Shared connection", { exact: true }).click();
      await testPage.getByRole("option", { name: new RegExp(destination.name) }).click();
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

test.describe("LLM proxy bindings", () => {
  test("saves a qualified ordinary binding and clears it on mode switch", async ({
    apiClient,
    backend,
    testPage,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
    const secret = await apiClient.createSecret("E2E LLM proxy key", "e2e-upstream-value");
    const executor = await apiClient.createExecutor("E2E LLM proxy executor", "local_docker");
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: "E2E LLM proxy profile",
      config: {},
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    });
    await waitForLLMProxyCatalogAdapter(testPage, "codex-acp");
    await interceptLLMProxyCatalog(testPage, { agentId: "codex-acp", qualified: true });

    try {
      await testPage.goto(`/settings/executors/${profile.id}`);
      await openCredentialsTab(testPage);
      await addMockCodexAgent(testPage);
      await testPage.getByRole("radio", { name: MANAGED_MODE }).check();
      await testPage.getByRole("button", { name: "Configure LLM proxy" }).click();

      const editor = testPage.getByTestId("llm-proxy-binding-editor");
      await expect(editor).toBeVisible();
      await editor.getByRole("combobox", { name: "Workspace" }).click();
      await testPage.getByRole("option", { name: "Global" }).click();
      await editor.getByRole("combobox", { name: "Secret" }).click();
      await testPage.getByRole("option", { name: secret.name }).click();
      await editor.getByRole("button", { name: "Apply" }).click();

      const floatingSave = testPage.getByTestId("settings-floating-save");
      const saveResponse = waitForHttp(
        testPage,
        "PATCH",
        /^\/api\/v1\/executors\/[^/]+\/profiles\/[^/]+$/,
        { predicate: (response) => response.ok() },
      );
      await floatingSave.getByRole("button", { name: "Save changes" }).click();
      const payload = (await saveResponse).request().postDataJSON();
      expect(payload.config.auth_mode).toBe("managed");
      const bindings = JSON.parse(payload.config.llm_proxy_bindings);
      expect(bindings["codex-acp"]).toEqual({
        mode: "a1_static",
        credentials: [
          {
            route_id: "/openai",
            auth_kind: "authorization_bearer",
            secret_id: secret.id,
          },
        ],
      });

      await testPage.reload();
      await openCredentialsTab(testPage);
      await testPage.getByRole("button", { name: /Mock Codex/ }).click();
      await expect(
        testPage.getByTestId("llm-proxy-row-codex-acp").getByText("Configured", { exact: true }),
      ).toBeVisible();

      await testPage.getByRole("radio", { name: EDIT_EXECUTOR_MODE }).press("Space");
      await expect(testPage.getByTestId("llm-proxy-conflict-confirmation")).toBeVisible();
      await testPage.getByTestId("llm-proxy-conflict-confirm").click();
      const clearResponse = waitForHttp(
        testPage,
        "PATCH",
        /^\/api\/v1\/executors\/[^/]+\/profiles\/[^/]+$/,
        { predicate: (response) => response.ok() },
      );
      await floatingSave.getByRole("button", { name: "Save changes" }).click();
      const clearPayload = (await clearResponse).request().postDataJSON();
      expect(clearPayload.config.auth_mode).toBe("executor");
      expect(clearPayload.config.llm_proxy_bindings).toBe("{}");
    } finally {
      await apiClient.deleteExecutor(executor.id).catch(() => {});
      await backend.restart();
    }
  });

  test("creates a local Docker profile with a qualified binding", async ({
    apiClient,
    backend,
    testPage,
  }) => {
    let profileId: string | null = null;

    try {
      await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
      const secret = await apiClient.createSecret("E2E create proxy key", "create-upstream-value");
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
      await expect(testPage.locator("#profile-name")).toHaveValue("Docker");
      await testPage.getByRole("button", { name: "Use defaults" }).click();
      await testPage.getByRole("button", { name: "Build Image" }).click();
      await expect(testPage.getByText("Success", { exact: true })).toBeVisible();

      await testPage.getByRole("radio", { name: MANAGED_MODE }).check();
      await testPage.getByRole("button", { name: /Mock Codex/ }).click();
      await testPage.getByRole("button", { name: "Configure LLM proxy" }).click();
      const editor = testPage.getByTestId("llm-proxy-binding-editor");
      await editor.getByRole("combobox", { name: "Workspace" }).click();
      await testPage.getByRole("option", { name: "Global" }).click();
      await editor.getByRole("combobox", { name: "Secret" }).click();
      await testPage.getByRole("option", { name: secret.name }).click();
      await editor.getByRole("button", { name: "Apply" }).click();

      const created = waitForHttp(testPage, "POST", /^\/api\/v1\/executors\/[^/]+\/profiles$/);
      await testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" })
        .click();
      const payload = (await created).request().postDataJSON();
      expect(payload.config.auth_mode).toBe("managed");
      const bindings = JSON.parse(payload.config.llm_proxy_bindings);
      expect(bindings["codex-acp"].credentials[0]).toMatchObject({
        route_id: "/openai",
        secret_id: secret.id,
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
      await expect(testPage).toHaveURL(/\/settings\/executors\/[^/]+$/);
    } finally {
      if (profileId) await apiClient.deleteExecutorProfile(profileId).catch(() => {});
      await backend.restart();
    }
  });

  test("offers retry when discovery fails with no saved binding", async ({
    apiClient,
    testPage,
  }) => {
    const executor = await apiClient.createExecutor("E2E proxy discovery failure", "local_docker");
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: "E2E proxy discovery profile",
      config: {},
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    });
    await testPage.route("**/api/v1/llm-proxy/catalog", (route) =>
      route.fulfill({ status: 503, json: { error: "catalog unavailable" } }),
    );
    try {
      await testPage.goto(`/settings/executors/${profile.id}`);
      await openCredentialsTab(testPage);
      await testPage.getByRole("radio", { name: MANAGED_MODE }).check();
      const notice = testPage
        .getByRole("alert")
        .filter({ hasText: /route discovery is unavailable/i });
      await expect(notice).toBeVisible();
      const retry = notice.getByRole("button", { name: "Retry" });
      await expect(retry).toHaveCount(1);
      await expect(retry).toBeVisible();
    } finally {
      await apiClient.deleteExecutor(executor.id).catch(() => {});
    }
  });

  test("keeps Configure unavailable for an unqualified adapter", async ({
    apiClient,
    backend,
    testPage,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
    const executor = await apiClient.createExecutor("E2E LLM proxy unqualified", "local_docker");
    const profile = await apiClient.createExecutorProfile(executor.id, {
      name: "E2E LLM proxy unqualified profile",
      config: {},
      prepare_script: "",
      cleanup_script: "",
      env_vars: [],
    });
    await waitForLLMProxyCatalogAdapter(testPage, "codex-acp");
    await interceptLLMProxyCatalog(testPage, { agentId: "codex-acp", qualified: false });

    try {
      await testPage.goto(`/settings/executors/${profile.id}`);
      await openCredentialsTab(testPage);
      await addMockCodexAgent(testPage);
      await testPage.getByRole("radio", { name: MANAGED_MODE }).check();
      const row = testPage.getByTestId("llm-proxy-row-codex-acp");
      await expect(row).toContainText("unavailable until this agent adapter is qualified");
      await expect(row.getByRole("button", { name: "Configure LLM proxy" })).toHaveCount(0);
      await expect(testPage.getByTestId("settings-floating-save")).toBeVisible();
    } finally {
      await apiClient.deleteExecutor(executor.id).catch(() => {});
      await backend.restart();
    }
  });
});
