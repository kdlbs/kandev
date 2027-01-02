import path from "node:path";
import { devices } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { acceptInvite, createInviteToken, setupAdmin } from "../../helpers/auth";
import { waitForHttp } from "../../helpers/causal-waits";
import {
  captureExecutorLayout,
  createSpritesProfile,
  failedSetupSnapshot,
  routeSprites,
} from "../../helpers/profile-layout";

test("desktop executor list shows status, separate actions and all creation types", async ({
  testPage,
  apiClient,
}) => {
  test.setTimeout(180_000);
  await testPage.setViewportSize({ width: 1440, height: 1000 });
  const localExecutor = await apiClient.createExecutor("E2E List Local", "local");
  const localProfile = await apiClient.createExecutorProfile(
    localExecutor.id,
    "E2E List Local Profile",
  );
  const deleteProfile = await apiClient.createExecutorProfile(
    localExecutor.id,
    "E2E List Delete Profile",
  );
  const remote = await createSpritesProfile(apiClient, "E2E List Failed Sprites");
  try {
    await routeSprites(testPage);
    await testPage.route(
      `**/api/v1/executor-profiles/${remote.profileId}/environment-setup`,
      (route) => route.fulfill({ json: failedSetupSnapshot(remote.profileId) }),
    );
    await testPage.goto("/settings/executors");
    const localRow = testPage.getByTestId(`executor-profile-card-${localProfile.id}`);
    const deleteRow = testPage.getByTestId(`executor-profile-card-${deleteProfile.id}`);
    const remoteRow = testPage.getByTestId(`executor-profile-card-${remote.profileId}`);
    await expect(localRow).toBeVisible();
    await expect(remoteRow).toContainText("Needs attention");
    await expect(remoteRow).toContainText("Sprites.dev");
    await expect(localRow.getByRole("link")).toHaveAttribute(
      "href",
      `/settings/executors/${localProfile.id}`,
    );
    await expect(testPage.getByText("Ready", { exact: true })).toHaveCount(0);
    await captureExecutorLayout(testPage, "order-09-list-desktop.png", true);

    await localRow.getByRole("link").focus();
    await testPage.keyboard.press("Enter");
    await expect(testPage).toHaveURL(`/settings/executors/${localProfile.id}`);
    await expect(testPage.locator("#profile-name")).toHaveValue("E2E List Local Profile");
    await testPage.goto("/settings/executors");

    const deleteRequest = waitForHttp(
      testPage,
      "DELETE",
      new RegExp(`/api/v1/executors/${localExecutor.id}/profiles/${deleteProfile.id}$`),
      { predicate: (response) => response.ok() },
    );
    await deleteRow.getByRole("button", { name: "Delete profile" }).click();
    await testPage.getByRole("alertdialog").getByRole("button", { name: "Delete" }).click();
    expect((await deleteRequest).ok()).toBe(true);
    await expect(deleteRow).toHaveCount(0);
    await expect(testPage).toHaveURL(/\/settings\/executors$/);
    await expect(testPage.getByText("Shared settings", { exact: true })).toBeVisible();
    await expect(
      testPage.getByTestId("settings-scroll-container").getByRole("link", {
        name: "SSH connections",
      }),
    ).toBeVisible();
    await expect(testPage.getByTestId("executor-policy-link")).toBeVisible();

    await testPage.getByTestId("new-profile-menu-trigger").click();
    const types = ["local", "worktree", "local_docker", "sprites", "remote_docker", "ssh", "k8s"];
    for (const type of types) {
      await expect(testPage.getByTestId(`new-profile-type-${type}`)).toBeVisible();
      await expect(testPage.getByTestId(`new-profile-type-${type}`)).not.toBeDisabled();
    }
    await captureExecutorLayout(testPage, "order-09-new-profile-desktop.png", true);
    await testPage.getByTestId("new-profile-type-remote_docker").click();
    await expect(testPage).toHaveURL("/settings/executors/new/remote_docker");
  } finally {
    await apiClient.deleteExecutorProfile(localProfile.id).catch(() => undefined);
    await apiClient.deleteExecutorProfile(deleteProfile.id).catch(() => undefined);
    await apiClient.deleteExecutor(localExecutor.id).catch(() => undefined);
    await remote.cleanup();
  }
});

test("member sees the same creation types with Kubernetes disabled", async ({
  browser,
  backend,
}) => {
  const database = path.join(backend.tmpDir, "executor-list-member.db");
  await backend.restart({ KANDEV_DATABASE_PATH: database });
  await backend.restart({ KANDEV_DATABASE_PATH: database, KANDEV_FEATURES_AUTH: "true" });
  const adminContext = await browser.newContext({ baseURL: backend.frontendUrl });
  const memberContext = await browser.newContext({
    ...devices["Desktop Chrome"],
    baseURL: backend.frontendUrl,
  });
  const admin = {
    email: "executor-list-admin@e2e.dev",
    password: "adminpass123",
    displayName: "Executor List Admin",
  };
  const member = {
    email: "executor-list-member@e2e.dev",
    password: "memberpass123",
    displayName: "Executor List Member",
  };
  try {
    await setupAdmin(adminContext, backend.baseUrl, admin);
    const token = await createInviteToken(adminContext, backend.baseUrl, {
      email: member.email,
      role: "member",
    });
    await acceptInvite(memberContext, backend.baseUrl, token, member);
    const page = await memberContext.newPage();
    await page.addInitScript(
      ({ backendPort }: { backendPort: string }) => {
        localStorage.setItem("kandev.onboarding.completed", "true");
        window.__KANDEV_API_PORT = backendPort;
      },
      { backendPort: String(backend.port) },
    );
    await page.goto("/settings/executors");
    await page.getByTestId("new-profile-menu-trigger").click();
    for (const type of ["local", "worktree", "local_docker", "sprites", "remote_docker", "ssh"]) {
      await expect(page.getByTestId(`new-profile-type-${type}`)).toBeVisible();
      await expect(page.getByTestId(`new-profile-type-${type}`)).not.toBeDisabled();
    }
    await expect(page.getByTestId("new-profile-type-k8s")).toBeDisabled();
  } finally {
    await adminContext.close();
    await memberContext.close();
    await backend.restart();
  }
});
