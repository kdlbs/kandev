import { expect, test } from "../../fixtures/test-base";
import {
  captureExecutorLayout,
  createSpritesProfile,
  failedSetupSnapshot,
  routeSprites,
} from "../../helpers/profile-layout";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

test("phone executor list keeps rows separate from deletion and opens New profile as a drawer", async ({
  testPage,
  apiClient,
}) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 390, height: 844 });
  const localExecutor = await apiClient.createExecutor("E2E Mobile List Local", "local");
  const localProfile = await apiClient.createExecutorProfile(
    localExecutor.id,
    "E2E Mobile Local Profile",
  );
  const remote = await createSpritesProfile(apiClient, "E2E Mobile Failed Sprites");
  try {
    await routeSprites(testPage);
    await testPage.route(
      `**/api/v1/executor-profiles/${remote.profileId}/environment-setup`,
      (route) => route.fulfill({ json: failedSetupSnapshot(remote.profileId) }),
    );
    await testPage.goto("/settings/executors");
    const localRow = testPage.getByTestId(`executor-profile-card-${localProfile.id}`);
    const remoteRow = testPage.getByTestId(`executor-profile-card-${remote.profileId}`);
    await expect(remoteRow).toContainText("Needs attention");
    await expect(localRow.getByRole("link")).toBeVisible();
    await expect(testPage.getByText("Ready", { exact: true })).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage, "phone executor list");
    const openTarget = await localRow.getByRole("link").boundingBox();
    const removeTarget = await localRow
      .getByRole("button", { name: "Delete profile" })
      .boundingBox();
    expect(openTarget?.height).toBeGreaterThanOrEqual(44);
    expect(removeTarget?.width).toBeGreaterThanOrEqual(44);
    expect(openTarget!.x + openTarget!.width).toBeLessThanOrEqual(removeTarget!.x);
    await captureExecutorLayout(testPage, "order-09-list-phone.png", false);

    await localRow.getByRole("link").tap();
    await expect(testPage).toHaveURL(`/settings/executors/${localProfile.id}`);
    await expect(testPage.locator("#profile-name")).toHaveValue("E2E Mobile Local Profile");
    await testPage.goto("/settings/executors");
    await testPage.getByTestId("new-profile-menu-trigger").tap();
    const drawer = testPage.getByRole("dialog");
    await expect(drawer).toBeVisible();
    const types = ["local", "worktree", "local_docker", "sprites", "remote_docker", "ssh", "k8s"];
    for (const type of types) {
      await expect(testPage.getByTestId(`new-profile-type-${type}`)).toBeVisible();
    }
    await expect(testPage.getByTestId("new-profile-type-k8s")).not.toBeDisabled();
    await assertNoDocumentHorizontalOverflow(testPage, "phone New profile drawer");
    await captureExecutorLayout(testPage, "order-09-new-profile-phone.png", false);
    await testPage.getByTestId("new-profile-type-ssh").tap();
    await expect(testPage).toHaveURL("/settings/executors/new/ssh");
  } finally {
    await apiClient.deleteExecutorProfile(localProfile.id).catch(() => undefined);
    await apiClient.deleteExecutor(localExecutor.id).catch(() => undefined);
    await remote.cleanup();
  }
});
