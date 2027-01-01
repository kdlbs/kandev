import { expect, type BrowserContext } from "@playwright/test";
import { backendFixture as test } from "../../fixtures/backend";
import { acceptInvite, createInviteToken, login } from "../../helpers/auth";
import { loadInterimSettingsInterlockToken } from "../../helpers/interim-settings-interlock";
import {
  readAccountBlockCircuitState,
  readAdminAgents,
  releaseDirect,
  seedHeldTask,
  setupAccountHoldFixture,
  type AccountHoldFixture,
} from "./account-hold-helpers";

const ADMIN = {
  email: "account-hold-admin@e2e.dev",
  password: "holdadminpass123",
  displayName: "Hold Admin",
};
const MEMBER = {
  email: "account-hold-member@e2e.dev",
  password: "holdmemberpass123",
  displayName: "Hold Member",
};
const DATABASE = "kandev-auth-account-hold.db";

let fixture: AccountHoldFixture;
let member: BrowserContext;
let adminTaskId: string;
let memberTaskId: string;

test.describe.serial("account hold recovery", () => {
  test.beforeAll(async ({ backend, browser }) => {
    fixture = await setupAccountHoldFixture(backend, browser, {
      databaseName: DATABASE,
      admin: ADMIN,
      profilePrefix: "Account hold",
    });
    const invite = await createInviteToken(fixture.admin, backend.baseUrl, {
      email: MEMBER.email,
      role: "member",
    });
    member = await browser.newContext({ baseURL: backend.frontendUrl });
    await acceptInvite(member, backend.baseUrl, invite, MEMBER);
    await login(member, backend.baseUrl, MEMBER);
    const meRes = await member.request.get(`${backend.baseUrl}/api/v1/auth/me`);
    expect(meRes.ok(), await meRes.text()).toBe(true);
    const memberId = ((await meRes.json()) as { user: { id: string } }).user.id;
    const added = await fixture.admin.request.put(
      `${backend.baseUrl}/api/v1/workspaces/${fixture.workspaceId}/members/${memberId}`,
      { data: { role: "collaborator" } },
    );
    expect(added.ok(), await added.text()).toBe(true);

    adminTaskId = (await seedHeldTask(fixture, backend, fixture.heldProfiles[0].id, "Admin notice"))
      .taskId;
    memberTaskId = (
      await seedHeldTask(fixture, backend, fixture.heldProfiles[0].id, "Member notice")
    ).taskId;
  });

  test.afterAll(async ({ backend }) => {
    await member?.close();
    await fixture?.admin.close();
    await backend.restart();
  });

  test("lists held profiles, links the chat notice to settings, and cancels without writing", async () => {
    const page = await fixture.admin.newPage();
    await page.goto("/settings/agents");
    const card = page.getByTestId("held-profiles-card");
    await expect(card).toBeVisible({ timeout: 15_000 });
    for (const profile of fixture.heldProfiles) {
      await expect(card.getByTestId(`held-profile-${profile.id}`)).toContainText(profile.name);
    }
    await expect(card.getByTestId(`held-profile-${fixture.siblingProfile.id}`)).toHaveCount(0);

    await page.goto(`/t/${adminTaskId}`);
    const notice = page.getByTestId("provider-wait-notice");
    await expect(notice).toBeVisible({ timeout: 30_000 });
    await expect(notice).toContainText("Claude account needs attention");
    await expect(notice).toContainText("Messages you send will wait until the account hold");
    await expect(notice.getByRole("button", { name: "Try now" })).toHaveCount(0);
    const link = notice.getByRole("link", { name: "View held profiles" });
    await expect(link).toHaveAttribute("href", "/settings/agents");
    await link.click();
    await expect(page).toHaveURL(/\/settings\/agents$/);
    await expect(card).toBeVisible({ timeout: 15_000 });

    const releases: string[] = [];
    page.on("request", (request) => {
      if (request.method() === "POST" && request.url().includes("/account-block/release")) {
        releases.push(new URL(request.url()).pathname);
      }
    });
    const heldA = fixture.heldProfiles[0];
    await card.getByTestId(`release-hold-${heldA.id}`).click();
    const dialog = page.getByTestId("release-hold-confirmation");
    await expect(dialog).toBeVisible();
    await expect(dialog).toContainText("Release account hold?");
    await expect(dialog).toContainText(heldA.name);
    await expect(dialog).toContainText("does not send or resume messages automatically");
    await dialog.getByRole("button", { name: "Cancel", exact: true }).click();
    await expect(dialog).toHaveCount(0);
    expect(releases).toEqual([]);
    await page.close();
  });

  test("keeps other-viewer guidance and denies member discovery and release writes", async ({
    backend,
  }) => {
    const agents = await member.request.get(`${backend.baseUrl}/api/v1/agents`);
    expect(agents.ok(), await agents.text()).toBe(true);
    expect(await agents.text()).not.toContain("account_block_held");
    const interlock = await loadInterimSettingsInterlockToken(backend.baseUrl);
    const denied = await releaseDirect(
      member,
      backend.baseUrl,
      fixture.heldProfiles[0].id,
      interlock,
    );
    expect(denied.status(), await denied.text()).toBe(403);
    expect(await denied.text()).toContain("org.config.manage");

    const page = await member.newPage();
    await page.goto("/settings/agents");
    await expect(page.getByTestId("held-profiles-card")).toHaveCount(0);
    await expect(page.getByRole("button", { name: "Release hold", exact: true })).toHaveCount(0);

    await page.goto(`/t/${memberTaskId}`);
    const notice = page.getByTestId("provider-wait-notice");
    await expect(notice).toBeVisible({ timeout: 30_000 });
    await expect(notice).toContainText("account needs attention");
    await expect(notice).toContainText(
      "Ask someone with settings configuration access to release this hold.",
    );
    await expect(notice.getByRole("link", { name: "View held profiles" })).toHaveCount(0);
    await expect(notice.getByRole("button", { name: "Try now" })).toHaveCount(0);
    await page.close();
  });

  test("releases only the selected hold after confirmation and persists across reload and restart", async ({
    backend,
  }) => {
    const [heldA, heldB, heldC] = fixture.heldProfiles;
    const page = await fixture.admin.newPage();
    const writes: string[] = [];
    page.on("request", (request) => {
      if (request.method() === "GET") return;
      const path = new URL(request.url()).pathname;
      // The sidebar reads its task page through POST.
      if (path.endsWith("/sidebar/query")) return;
      if (path.startsWith("/api/v1/")) writes.push(`${request.method()} ${path}`);
    });
    await page.goto("/settings/agents");
    const card = page.getByTestId("held-profiles-card");
    await expect(card.getByTestId(`held-profile-${heldA.id}`)).toBeVisible({ timeout: 15_000 });

    await card.getByTestId(`release-hold-${heldA.id}`).click();
    const dialog = page.getByTestId("release-hold-confirmation");
    const released = page.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname ===
          `/api/v1/agent-profiles/${heldA.id}/account-block/release`,
    );
    await dialog.getByRole("button", { name: "Confirm release", exact: true }).click();
    const response = await released;
    expect(response.status(), await response.text()).toBe(200);
    expect(await response.json()).toEqual({ released: true });
    await expect(dialog).toHaveCount(0);
    await expect(card.getByTestId(`held-profile-${heldA.id}`)).toHaveCount(0);
    await expect(card.getByTestId(`held-profile-${heldB.id}`)).toBeVisible();
    await expect(card.getByTestId(`held-profile-${heldC.id}`)).toBeVisible();
    await expect(card.getByText("Released", { exact: true })).toBeVisible();
    expect(writes).toEqual([`POST /api/v1/agent-profiles/${heldA.id}/account-block/release`]);
    expect(readAccountBlockCircuitState(fixture.databasePath, heldA.id)).toBe("closed");
    expect(readAccountBlockCircuitState(fixture.databasePath, heldB.id)).toBe("open");
    expect(readAccountBlockCircuitState(fixture.databasePath, heldC.id)).toBe("open");

    await page.reload();
    await expect(card.getByTestId(`held-profile-${heldB.id}`)).toBeVisible({ timeout: 15_000 });
    await expect(card.getByTestId(`held-profile-${heldC.id}`)).toBeVisible();
    await expect(card.getByTestId(`held-profile-${heldA.id}`)).toHaveCount(0);

    await backend.restart({
      KANDEV_FEATURES_AUTH: "true",
      KANDEV_DATABASE_PATH: fixture.databasePath,
    });
    await login(fixture.admin, backend.baseUrl, ADMIN);
    const agents = await readAdminAgents(fixture, backend.baseUrl);
    const states = Object.fromEntries(
      agents.agents.flatMap((agent) =>
        agent.profiles.map((profile) => [profile.id, profile.account_block_held]),
      ),
    );
    expect(states[heldA.id]).toBe(false);
    expect(states[heldB.id]).toBe(true);
    expect(states[heldC.id]).toBe(true);
    expect(states[fixture.siblingProfile.id]).toBe(false);
    await page.goto("/settings/agents");
    await expect(card.getByTestId(`held-profile-${heldB.id}`)).toBeVisible({ timeout: 15_000 });
    await expect(card.getByTestId(`held-profile-${heldC.id}`)).toBeVisible();
    await expect(card.getByTestId(`held-profile-${heldA.id}`)).toHaveCount(0);
    await page.close();
  });

  test("retains a hold on failed release and retries successfully after refresh", async () => {
    const heldB = fixture.heldProfiles[1];
    const page = await fixture.admin.newPage();
    await page.goto("/settings/agents");
    const card = page.getByTestId("held-profiles-card");
    const row = card.getByTestId(`held-profile-${heldB.id}`);
    await expect(row).toBeVisible({ timeout: 15_000 });

    await page.route(`**/api/v1/agent-profiles/${heldB.id}/account-block/release`, (route) =>
      route.fulfill({ status: 500, json: { error: "storage unavailable" } }),
    );
    await row.getByTestId(`release-hold-${heldB.id}`).click();
    await page
      .getByTestId("release-hold-confirmation")
      .getByRole("button", { name: "Confirm release", exact: true })
      .click();
    await expect(row).toContainText("Failed to release hold. Check the profile status and retry.");
    await expect(row).toBeVisible();
    expect(readAccountBlockCircuitState(fixture.databasePath, heldB.id)).toBe("open");
    await page.unroute(`**/api/v1/agent-profiles/${heldB.id}/account-block/release`);

    await row.getByTestId(`release-hold-${heldB.id}`).click();
    const released = page.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname ===
          `/api/v1/agent-profiles/${heldB.id}/account-block/release`,
    );
    await page
      .getByTestId("release-hold-confirmation")
      .getByRole("button", { name: "Confirm release", exact: true })
      .click();
    expect((await released).status()).toBe(200);
    await expect(card.getByTestId(`held-profile-${heldB.id}`)).toHaveCount(0);
    expect(readAccountBlockCircuitState(fixture.databasePath, heldB.id)).toBe("closed");
    await page.close();
  });

  test("a second configurator sees already clear after a stale release", async ({
    browser,
    backend,
  }) => {
    const heldC = fixture.heldProfiles[2];
    const second: BrowserContext = await browser.newContext({
      baseURL: backend.frontendUrl,
    });
    await login(second, backend.baseUrl, ADMIN);
    const firstPage = await fixture.admin.newPage();
    const secondPage = await second.newPage();
    try {
      await firstPage.goto("/settings/agents");
      await secondPage.goto("/settings/agents");
      const firstCard = firstPage.getByTestId("held-profiles-card");
      const secondCard = secondPage.getByTestId("held-profiles-card");
      await expect(firstCard.getByTestId(`held-profile-${heldC.id}`)).toBeVisible({
        timeout: 15_000,
      });
      await expect(secondCard.getByTestId(`held-profile-${heldC.id}`)).toBeVisible({
        timeout: 15_000,
      });

      await firstCard.getByTestId(`release-hold-${heldC.id}`).click();
      const firstResponse = firstPage.waitForResponse(
        (response) =>
          response.request().method() === "POST" &&
          new URL(response.url()).pathname ===
            `/api/v1/agent-profiles/${heldC.id}/account-block/release`,
      );
      await firstPage
        .getByTestId("release-hold-confirmation")
        .getByRole("button", { name: "Confirm release", exact: true })
        .click();
      expect(await (await firstResponse).json()).toEqual({ released: true });
      await expect(firstCard.getByTestId(`held-profile-${heldC.id}`)).toHaveCount(0);

      await secondCard.getByTestId(`release-hold-${heldC.id}`).click();
      const staleResponse = secondPage.waitForResponse(
        (response) =>
          response.request().method() === "POST" &&
          new URL(response.url()).pathname ===
            `/api/v1/agent-profiles/${heldC.id}/account-block/release`,
      );
      await secondPage
        .getByTestId("release-hold-confirmation")
        .getByRole("button", { name: "Confirm release", exact: true })
        .click();
      expect(await (await staleResponse).json()).toEqual({ released: false });
      await expect(secondCard.getByTestId(`held-profile-${heldC.id}`)).toHaveCount(0);
      await expect(secondCard.getByText("Already clear", { exact: true })).toBeVisible();
      await expect(secondPage.getByText("Released", { exact: true })).toHaveCount(0);
    } finally {
      await firstPage.close();
      await secondPage.close();
      await second.close();
    }
  });
});
