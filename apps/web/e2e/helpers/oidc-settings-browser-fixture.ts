import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import oidcConfigSchema from "../fixtures/oidc-config-schema.json";

export const OIDC_SETTINGS_PLUGIN_ID = "kandev-plugin-oidc";
export const OIDC_SETTINGS_PLUGIN_PATH = `/settings/plugins/${OIDC_SETTINGS_PLUGIN_ID}`;

// The Go OIDC archive test compares this schema to the verified package manifest.
const OIDC_CONFIG_SCHEMA = oidcConfigSchema;

type PluginConfig = Record<string, string | boolean>;
type SsoBinding = {
  id: string;
  plugin_id: string;
  provider_id: string;
  issuer: string;
  authorization_endpoint: string;
  canonical_origin: string;
  callback_url: string;
  client_id: string;
  group_claim: string;
  default_role: string;
  admission_domains: string[];
  admission_groups: string[];
  role_rules: unknown[];
  required_groups: string[];
  required_groups_sha256: string;
  trust_unverified_email: boolean;
  sync_role: boolean;
  org_id: string;
  scope_kind: string;
  package_digest: string;
  revision: number;
  enabled: boolean;
  suspended: boolean;
  config_sha256: string;
  approved_digest: string;
  coverage_sha256: string;
  coverage_approved: boolean;
  status: string;
  recovery_ready: boolean;
  pending_write: boolean;
};

type HeldPatch = {
  body: { config?: PluginConfig };
  release: () => void;
};

type PatchResponse = { status: number; error: string };

function oidcPluginRecord() {
  return {
    installation_id: "oidc-browser-installation",
    id: OIDC_SETTINGS_PLUGIN_ID,
    api_version: 2,
    version: "0.1.0",
    display_name: "OpenID Connect",
    description: "Sign in to Kandev through an OpenID Connect provider.",
    author: "kdlbs",
    categories: ["connector"],
    capabilities: {},
    config_schema: OIDC_CONFIG_SCHEMA,
    status: "registered",
    install_path: "/test-fixture/oidc/0.1.0",
    installed_at: "2026-12-25T00:00:00Z",
    restart_count: 0,
  };
}

function suspendedBinding(): SsoBinding {
  return {
    id: "oidc-browser-binding",
    plugin_id: OIDC_SETTINGS_PLUGIN_ID,
    provider_id: "browser-oidc",
    issuer: "https://id.example.invalid",
    authorization_endpoint: "https://id.example.invalid/authorize",
    canonical_origin: "https://id.example.invalid",
    callback_url: "https://kandev.example.invalid/api/v1/sso/callback",
    client_id: "browser-client",
    group_claim: "groups",
    default_role: "viewer",
    admission_domains: ["example.invalid"],
    admission_groups: ["team-members"],
    role_rules: [],
    required_groups: ["team-members"],
    required_groups_sha256: "1".repeat(64),
    trust_unverified_email: false,
    sync_role: true,
    org_id: "browser-org",
    scope_kind: "organization",
    package_digest: "sha256:" + "2".repeat(64),
    revision: 3,
    enabled: true,
    suspended: true,
    config_sha256: "3".repeat(64),
    approved_digest: "4".repeat(64),
    coverage_sha256: "5".repeat(64),
    coverage_approved: false,
    status: "suspended",
    recovery_ready: true,
    pending_write: false,
  };
}

function overrideBootAuthState(page: Page, auth: Record<string, unknown>): Promise<void> {
  return page.addInitScript(
    ({ authState }) => {
      let payload: Record<string, unknown> | undefined;
      Object.defineProperty(window, "__KANDEV_BOOT_PAYLOAD__", {
        configurable: true,
        get: () => payload,
        set: (value: unknown) => {
          if (value && typeof value === "object" && !Array.isArray(value)) {
            const next = value as Record<string, unknown>;
            const state =
              next.initialState && typeof next.initialState === "object"
                ? (next.initialState as Record<string, unknown>)
                : {};
            state.auth = authState;
            next.initialState = state;
            payload = next;
          }
        },
      });
    },
    { authState: auth },
  );
}

export async function installOidcSettingsBrowserFixture(page: Page, prepared = true) {
  const state = {
    config: {} as PluginConfig,
    binding: suspendedBinding(),
    nextPatchError: null as PatchResponse | null,
    onHeldPatch: null as ((held: HeldPatch) => void) | null,
    patchRequests: 0,
    reapprovalCount: 0,
    linkedAccountReads: 0,
    providerStartRequests: 0,
  };

  await overrideBootAuthState(page, {
    mode: "enabled",
    authenticated: true,
    user: {
      id: "oidc-browser-admin",
      email: "admin@example.invalid",
      display_name: "OIDC Browser Admin",
      role: "admin",
      status: "active",
    },
    sso: { admin: prepared, mode: "legacy" },
  });
  await page.route("**/api/plugins**", async (route) => {
    const request = route.request();
    const url = new URL(request.url());
    const path = url.pathname;
    if (path === "/api/plugins" && request.method() === "GET") {
      await route.fulfill({ json: { plugins: [oidcPluginRecord()] } });
      return;
    }
    if (path === `/api/plugins/${OIDC_SETTINGS_PLUGIN_ID}/config` && request.method() === "GET") {
      const config = { ...state.config };
      if (typeof config.client_secret === "string" && config.client_secret.length > 0) {
        config.client_secret = "********";
      }
      await route.fulfill({ json: { config } });
      return;
    }
    if (path === `/api/plugins/${OIDC_SETTINGS_PLUGIN_ID}/capability-approvals`) {
      const workspaceId = url.searchParams.get("workspace_id") ?? "browser-workspace";
      await route.fulfill({
        json: {
          installation_id: "oidc-browser-installation",
          workspace_id: workspaceId,
          manifest_digest: "sha256:" + "6".repeat(64),
          declared_capability_ids: [],
          approval: null,
          audit_events: [],
          requires_review: false,
        },
      });
      return;
    }
    if (path === `/api/plugins/${OIDC_SETTINGS_PLUGIN_ID}` && request.method() === "PATCH") {
      state.patchRequests += 1;
      const body = request.postDataJSON() as { config?: PluginConfig };
      const fail = state.nextPatchError;
      state.nextPatchError = null;
      if (fail) {
        await route.fulfill({ status: fail.status, json: { error: fail.error } });
        return;
      }
      if (state.onHeldPatch) {
        const signal = state.onHeldPatch;
        state.onHeldPatch = null;
        await new Promise<void>((resume) => {
          signal({ body, release: resume });
        });
      }
      state.config = { ...(body.config ?? {}) };
      await route.fulfill({ json: { updated: true } });
      return;
    }
    await route.fulfill({ status: 404, json: { error: "not found" } });
  });

  await page.route("**/api/v1/auth/me", async (route) => {
    await route.fulfill({
      json: {
        mode: "enabled",
        authenticated: true,
        user: {
          id: "oidc-browser-admin",
          email: "admin@example.invalid",
          display_name: "OIDC Browser Admin",
          role: "admin",
          status: "active",
        },
        sso: { admin: prepared, mode: "legacy" },
      },
    });
  });
  await page.route("**/api/v1/sso/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path === "/api/v1/sso/admin/bindings" && request.method() === "GET") {
      await route.fulfill({ json: { bindings: [state.binding] } });
      return;
    }
    if (path.endsWith("/links") && request.method() === "GET") {
      state.linkedAccountReads += 1;
      await route.fulfill({ json: { links: [] } });
      return;
    }
    if (path.endsWith("/reapprove") && request.method() === "POST") {
      state.reapprovalCount += 1;
      state.binding = {
        ...state.binding,
        status: "active",
        suspended: false,
        coverage_approved: true,
        approved_digest: state.binding.required_groups_sha256,
        coverage_sha256: state.binding.required_groups_sha256,
      };
      await route.fulfill({ json: { binding: state.binding } });
      return;
    }
    if (path.includes("/start") || path.includes("/callback")) {
      state.providerStartRequests += 1;
    }
    await route.fulfill({ status: 404, json: { error: "not found" } });
  });
  await page.route("**/api/v1/units**", async (route) => {
    await route.fulfill({ json: { units: [], total: 0 } });
  });

  return {
    failNextPatch(status: number, error: string) {
      state.nextPatchError = { status, error };
    },
    holdNextPatch() {
      let resolveHeld!: (held: HeldPatch) => void;
      const arrived = new Promise<HeldPatch>((resolve) => {
        resolveHeld = resolve;
      });
      state.onHeldPatch = resolveHeld;
      return arrived;
    },
    state,
  };
}

async function captureState(page: Page, testInfo: TestInfo, name: string, anchor: string) {
  const layout = testInfo.project.name === "mobile-chrome" ? "phone" : "desktop";
  await page.getByTestId(anchor).scrollIntoViewIfNeeded();
  await page.screenshot({
    path: testInfo.outputPath(`${layout}-${name}`),
    animations: "disabled",
    scale: "css",
  });
}

async function checkFormControls(page: Page) {
  const form = page.getByTestId("plugin-settings-card");
  const expectedOrder = [
    "issuer",
    "client_id",
    "client_secret",
    "extra_scopes",
    "group_source",
    "group_coverage_confirmed",
  ];
  const actualOrder = await form
    .locator('[data-testid^="plugin-config-field-"]')
    .evaluateAll((fields) =>
      fields.map((field) => field.getAttribute("data-testid")?.replace("plugin-config-field-", "")),
    );
  expect(actualOrder).toEqual(expectedOrder);

  const issuer = form.getByLabel("Issuer URL");
  const clientId = form.getByLabel("Client ID");
  const secret = form.getByLabel("Client secret");
  const scopes = form.getByLabel("Extra scopes");
  const source = form.getByRole("combobox", { name: "Group source" });
  const confirmation = form.getByRole("switch", { name: "Confirm group coverage" });
  for (const control of [issuer, clientId, secret, scopes, source, confirmation]) {
    await control.scrollIntoViewIfNeeded();
    const box = await control.boundingBox();
    const viewport = page.viewportSize();
    expect(box, "settings control should have a rendered hit target").not.toBeNull();
    expect(box!.x).toBeGreaterThanOrEqual(0);
    expect(box!.y).toBeGreaterThanOrEqual(0);
    expect(box!.x + box!.width).toBeLessThanOrEqual(viewport!.width);
    expect(box!.y + box!.height).toBeLessThanOrEqual(viewport!.height);
    const hit = await control.evaluate((element) => {
      const rect = element.getBoundingClientRect();
      const target = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
      return target === element || element.contains(target);
    });
    expect(hit, "control center should receive pointer input").toBe(true);
  }

  await issuer.focus();
  await page.keyboard.press("Tab");
  await expect(clientId).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(secret).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(scopes).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(source).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(confirmation).toBeFocused();

  await source.click();
  await expect(page.getByRole("option")).toHaveText(["id_token", "userinfo"]);
  await expect(page.getByRole("option", { name: "forged", exact: true })).toHaveCount(0);
  await page.keyboard.press("Escape");
}

async function checkBeforePreparation(page: Page) {
  const ordinaryPage = await page.context().newPage();
  try {
    await installOidcSettingsBrowserFixture(ordinaryPage, false);
    await ordinaryPage.goto("/settings/sso");
    await expect(ordinaryPage.getByTestId("sso-access-denied")).toBeVisible();
    await expect(ordinaryPage.getByTestId("sso-create-draft-toggle")).toHaveCount(0);
  } finally {
    await ordinaryPage.close();
  }
}

export async function runOidcSettingsBrowserJourney(page: Page, testInfo: TestInfo) {
  const isPhone = testInfo.project.name === "mobile-chrome";
  const activate = async (target: Locator) => {
    if (isPhone) await target.tap();
    else await target.click();
  };
  await page.setViewportSize(isPhone ? { width: 390, height: 844 } : { width: 1440, height: 900 });
  await checkBeforePreparation(page);
  const fixture = await installOidcSettingsBrowserFixture(page);
  await page.goto(OIDC_SETTINGS_PLUGIN_PATH);

  const settings = page.getByTestId("plugin-settings-card");
  await expect(settings).toBeVisible();
  await expect(settings.getByLabel("Issuer URL")).toHaveValue("");
  await expect(settings.getByRole("combobox", { name: "Group source" })).toBeVisible();
  await captureState(page, testInfo, "empty.png", "plugin-settings-card");
  await checkFormControls(page);

  const issuer = settings.getByLabel("Issuer URL");
  const clientId = settings.getByLabel("Client ID");
  const secret = settings.getByLabel("Client secret");
  const scopes = settings.getByLabel("Extra scopes");
  const source = settings.getByRole("combobox", { name: "Group source" });
  const confirmation = settings.getByRole("switch", { name: "Confirm group coverage" });
  const saveBar = page.getByTestId("settings-floating-save");
  const saveButton = saveBar.getByRole("button").nth(1);

  await issuer.fill("https://id.example.invalid");
  await clientId.fill("browser-client");
  await secret.fill("browser-secret-sentinel");
  await expect(source).toHaveText("Select...");
  await expect(saveBar.getByRole("status")).toContainText("Required: Group source");
  await source.focus();
  await expect(source).toBeFocused();
  await expect(saveButton).toBeDisabled();
  await captureState(page, testInfo, "invalid.png", "plugin-settings-card");

  await activate(source);
  await activate(page.getByRole("option", { name: "id_token", exact: true }));
  await activate(confirmation);
  await expect(confirmation).toHaveAttribute("aria-checked", "true");
  const heldPatch = fixture.holdNextPatch();
  await activate(saveButton);
  const held = await heldPatch;
  expect(held.body.config).toMatchObject({
    issuer: "https://id.example.invalid",
    client_id: "browser-client",
    client_secret: "browser-secret-sentinel",
    group_source: "id_token",
    group_coverage_confirmed: true,
  });
  await expect(saveButton).toBeDisabled();
  await expect(secret).toBeDisabled();
  expect(fixture.state.patchRequests).toBe(1);
  await saveButton.evaluate((button) => (button as HTMLButtonElement).click());
  expect(fixture.state.patchRequests).toBe(1);
  await captureState(page, testInfo, "saving.png", "plugin-settings-card");
  held.release();
  await expect(saveBar).toHaveAttribute("data-status", "saved");
  expect(fixture.state.patchRequests).toBe(1);

  await page.reload();
  await expect(settings.getByLabel("Issuer URL")).toHaveValue("https://id.example.invalid");
  await expect(settings.getByLabel("Client secret")).toHaveValue("********");
  await expect(settings.getByRole("combobox", { name: "Group source" })).toContainText("id_token");
  const maskedConfig = await page.evaluate(async (pluginId) => {
    const response = await fetch(`/api/plugins/${pluginId}/config`, { cache: "no-store" });
    return response.json();
  }, OIDC_SETTINGS_PLUGIN_ID);
  expect(maskedConfig.config.client_secret).toBe("********");
  await captureState(page, testInfo, "saved.png", "plugin-settings-card");

  await scopes.fill("groups offline_access");
  fixture.failNextPatch(400, "simulated settings save rejection");
  await saveButton.click();
  await expect(saveBar).toHaveAttribute("data-status", "error");
  await expect(saveBar.getByRole("status")).toContainText("Couldn't save");
  await expect(issuer).toHaveValue("https://id.example.invalid");
  await expect(clientId).toHaveValue("browser-client");
  await expect(scopes).toHaveValue("groups offline_access");
  await expect(saveBar.getByRole("button", { name: "Retry save" })).toBeVisible();
  const retrySave = saveBar.getByRole("button", { name: "Retry save" });
  await expect(page.locator("[data-sonner-toast]")).toHaveCount(0, { timeout: 10_000 });
  const retryBox = await retrySave.boundingBox();
  const viewport = page.viewportSize();
  expect(retryBox).not.toBeNull();
  expect(retryBox!.x).toBeGreaterThanOrEqual(0);
  expect(retryBox!.y).toBeGreaterThanOrEqual(0);
  expect(retryBox!.x + retryBox!.width).toBeLessThanOrEqual(viewport!.width);
  expect(retryBox!.y + retryBox!.height).toBeLessThanOrEqual(viewport!.height);
  expect(
    await retrySave.evaluate((button) => {
      const rect = button.getBoundingClientRect();
      const target = document.elementFromPoint(rect.x + rect.width / 2, rect.y + rect.height / 2);
      return target === button || button.contains(target);
    }),
  ).toBe(true);
  await scopes.fill("groups");
  await expect(retrySave).toBeEnabled();
  await page.keyboard.press("Tab");
  await expect(source).toBeFocused();
  await page.keyboard.press("Tab");
  await expect(confirmation).toBeFocused();
  for (let tab = 0; tab < 48; tab += 1) {
    if (await retrySave.evaluate((button) => button === document.activeElement)) break;
    await page.keyboard.press("Tab");
  }
  await expect(retrySave).toBeFocused();
  await captureState(page, testInfo, "retry.png", "plugin-settings-card");
  await page.keyboard.press("Enter");
  await expect(saveBar).toHaveAttribute("data-status", "saved");

  await page.goto("/settings/sso");
  await expect(page.getByTestId("sso-settings-page")).toBeVisible();
  await expect(page.getByTestId("sso-create-draft-toggle")).toBeVisible();
  await expect(page.getByTestId("sso-policy-status")).toContainText("Suspended");
  await expect(page.getByTestId("sso-coverage-review")).toBeVisible();
  await expect(page.getByTestId("sso-coverage-confirm")).toBeVisible();
  await expect(page.getByTestId("sso-coverage-password")).toBeVisible();
  await expect(page.getByTestId("sso-coverage-approve")).toBeVisible();
  await expect(page.getByTestId("sso-linked-accounts")).toContainText("No linked accounts.");
  await captureState(page, testInfo, "suspended.png", "sso-coverage-approve");

  if (isPhone) await page.getByTestId("sso-coverage-confirm").tap();
  else await page.getByTestId("sso-coverage-confirm").check();
  await page.getByTestId("sso-coverage-password").fill("browser-local-password");
  await activate(page.getByTestId("sso-coverage-approve"));
  await expect(page.getByTestId("sso-policy-status")).toContainText("Active");
  await expect(page.getByTestId("sso-coverage-review")).toHaveCount(0);
  await expect(page.getByTestId("sso-linked-accounts")).toContainText("No linked accounts.");
  await expect(page.getByTestId("sso-coverage-reapproved-notice")).toContainText(
    "Members must sign in again to restore managed access.",
  );
  await expect.poll(() => fixture.state.reapprovalCount).toBe(1);
  expect(fixture.state.providerStartRequests).toBe(0);
  await captureState(page, testInfo, "reapproved.png", "sso-policy-status");

  const freshSignInPage = await page.context().newPage();
  try {
    await freshSignInPage.setViewportSize(
      isPhone ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    );
    await overrideBootAuthState(freshSignInPage, {
      mode: "enabled",
      authenticated: false,
      user: null,
      ssoProviders: [
        {
          id: "browser-oidc",
          displayName: "OpenID Connect",
          initiateUrl: "/api/v1/sso/oidc-browser-binding/start",
        },
      ],
    });
    await freshSignInPage.goto(new URL("/", page.url()).toString());
    const loginEmail = freshSignInPage.getByTestId("login-email");
    const loginPassword = freshSignInPage.getByTestId("login-password");
    const loginSubmit = freshSignInPage.getByTestId("login-submit");
    await expect(loginEmail).toBeVisible();
    await expect(loginPassword).toBeVisible();
    const providerButton = freshSignInPage.getByTestId("login-sso-browser-oidc");
    await expect(providerButton).toBeVisible();
    await expect(providerButton).toHaveAttribute("href", "/api/v1/sso/oidc-browser-binding/start");
    await loginEmail.focus();
    await freshSignInPage.keyboard.press("Tab");
    await expect(loginPassword).toBeFocused();
    await freshSignInPage.keyboard.press("Tab");
    await expect(loginSubmit).toBeFocused();
    await freshSignInPage.keyboard.press("Tab");
    await expect(providerButton).toBeFocused();
    await captureState(freshSignInPage, testInfo, "fresh-signin.png", "login-sso");
  } finally {
    await freshSignInPage.close();
  }

  const overflow = await page.evaluate(
    () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(1);
  return fixture.state;
}
