import path from "node:path";
import type { Locator, Page } from "@playwright/test";
import { test, expect, type SSHSeedData } from "../../fixtures/ssh-test-base";
import { execInContainer, remotePathExists } from "../../helpers/ssh";

function checkoutFixture(seed: SSHSeedData) {
  const remote = (args: string[]) =>
    execInContainer(seed.sshTarget, ["sudo", "-u", seed.sshTarget.user, "--", ...args]);
  const root = `/home/${seed.sshTarget.user}/.kandev`;
  const origin = `${root}/cleanup-journey-origin.git`;
  remote(["mkdir", "-p", `${root}/tasks`]);
  remote(["git", "init", "--bare", origin]);
  const makeCheckout = (id: string) => {
    const directory = `${root}/tasks/task-${id}`;
    remote(["git", "clone", origin, directory]);
    commitFixture(remote, directory, "Published fixture commit");
    remote(["git", "-C", directory, "push", "-u", "origin", "HEAD"]);
    return directory;
  };
  return { root, remote, makeCheckout };
}

function commitFixture(remote: (args: string[]) => string, directory: string, message: string) {
  remote([
    "git",
    "-C",
    directory,
    "-c",
    "user.name=E2E",
    "-c",
    "user.email=e2e@example.invalid",
    "commit",
    "--allow-empty",
    "-m",
    message,
  ]);
}

async function confirmRemoval(page: Page, row: Locator, executorName: string) {
  await row.getByRole("button", { name: "Remove", exact: true }).click();
  const dialog = page.getByTestId("ssh-workspace-remove-dialog");
  // Other specs on this backend rename the shared executor, so read its current name.
  await expect(dialog).toContainText(executorName);
  await expect(dialog.getByRole("checkbox")).toHaveCount(0);
  await dialog.getByTestId("ssh-workspace-remove-confirm").click();
}

// @covers AC-EXECUTORS-SSH-WORKSPACES-001.1 AC-EXECUTORS-SSH-WORKSPACES-001.3
// @covers AC-EXECUTORS-SSH-WORKSPACES-002.1 AC-EXECUTORS-SSH-WORKSPACES-002.2 AC-EXECUTORS-SSH-WORKSPACES-002.6
test("removes a published SSH workspace and preserves unpushed work", async ({
  apiClient,
  seedData,
  testPage,
}) => {
  test.setTimeout(180_000);
  const profile = () =>
    apiClient.getExecutorProfile(seedData.sshExecutorId, seedData.sshExecutorProfileId);
  const initialConfig = (await profile()).config;
  expect(initialConfig?.ssh_reclaim_task_dir).not.toBe("true");
  const { root, remote, makeCheckout } = checkoutFixture(seedData);
  const options = { workflow_id: seedData.workflowId, workflow_step_id: seedData.startStepId };
  const publishedTask = await apiClient.createTask(
    seedData.workspaceId,
    "Published SSH workspace",
    options,
  );
  const unpushedTask = await apiClient.createTask(
    seedData.workspaceId,
    "Unpushed SSH workspace",
    options,
  );
  const published = makeCheckout(publishedTask.id);
  const unpushed = makeCheckout(unpushedTask.id);
  commitFixture(remote, unpushed, "Keep this unpublished commit");
  const unpublishedHead = remote(["git", "-C", unpushed, "rev-parse", "HEAD"]).trim();
  const neighbour = `${root}/tasks/cleanup-neighbour`;
  remote(["mkdir", neighbour]);
  remote(["touch", `${neighbour}/preserve`]);
  await apiClient.archiveTask(publishedTask.id);
  await apiClient.archiveTask(unpushedTask.id);
  expect(remotePathExists(seedData.sshTarget, published)).toBe(true);
  expect(remotePathExists(seedData.sshTarget, unpushed)).toBe(true);

  await testPage.goto(`/settings/executors/ssh/${seedData.sshExecutorId}`);
  const card = testPage.getByTestId("ssh-workspaces-card");
  await card.getByRole("button", { name: "Scan host", exact: true }).click();
  const row = (directory: string) =>
    card
      .locator('[data-testid="ssh-workspace-row"]:visible')
      .filter({ hasText: path.posix.basename(directory) });
  await expect(row(published)).toContainText("Archived");
  await expect(row(unpushed)).toContainText("Archived");
  const executorName = (await apiClient.getExecutor(seedData.sshExecutorId)).name;
  await confirmRemoval(testPage, row(published), executorName);
  await expect(row(published)).toHaveCount(0);
  expect(remotePathExists(seedData.sshTarget, published)).toBe(false);

  await confirmRemoval(testPage, row(unpushed), executorName);
  await expect(row(unpushed)).toContainText("Unpushed commits");
  expect(remote(["git", "-C", unpushed, "rev-parse", "HEAD"]).trim()).toBe(unpublishedHead);
  expect(remotePathExists(seedData.sshTarget, `${neighbour}/preserve`)).toBe(true);
  expect((await profile()).config).toEqual(initialConfig);
  await card.scrollIntoViewIfNeeded();
  await testPage.screenshot({ path: test.info().outputPath("workspace-cleanup-journey.png") });
});
