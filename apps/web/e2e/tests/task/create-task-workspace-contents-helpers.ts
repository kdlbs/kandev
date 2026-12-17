import { expect, type Locator, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";

export async function clearWorkspaceSources(container: Locator): Promise<void> {
  const removeRepository = container.getByTestId("remove-repo-chip");
  const removeFolder = container.getByTestId("remove-workspace-folder");
  while ((await removeRepository.count()) > 0) await removeRepository.first().click();
  while ((await removeFolder.count()) > 0) await removeFolder.first().click();
}

export async function selectExecutorProfile(
  page: Page,
  apiClient: ApiClient,
  profileId: string,
  touch = false,
): Promise<void> {
  const { executors } = await apiClient.listExecutors();
  const profile = executors
    .flatMap((executor) => executor.profiles ?? [])
    .find((item) => item.id === profileId);
  expect(profile, `executor profile ${profileId} must be available`).toBeDefined();
  const selector = page.getByTestId("executor-profile-selector");
  const option = page.getByRole("option", { name: new RegExp(profile!.name) });
  if (touch) {
    await selector.tap();
    await option.tap();
  } else {
    await selector.click();
    await option.click();
  }
}

export async function selectLocalExecutorProfile(
  page: Page,
  apiClient: ApiClient,
  touch = false,
): Promise<void> {
  const { executors } = await apiClient.listExecutors();
  const localExecutor =
    executors.find((executor) => executor.type === "local") ??
    executors.find((executor) => executor.type === "local_pc");
  const localProfile = localExecutor?.profiles?.[0];
  expect(localProfile, "a local executor profile is required by the fixture").toBeDefined();
  const selector = page.getByTestId("executor-profile-selector");
  const option = page.getByRole("option", { name: new RegExp(localProfile!.name) });
  if (touch) {
    await selector.tap();
    await option.tap();
  } else {
    await selector.click();
    await option.click();
  }
}
