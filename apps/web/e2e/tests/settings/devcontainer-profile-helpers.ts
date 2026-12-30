import { expect, type Page } from "@playwright/test";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import type { ApiClient } from "../../helpers/api-client";

/** Turns the switch on, saves, requests a rebuild and checks what was stored. */
export async function configureDevcontainer(
  page: Page,
  apiClient: ApiClient,
  prCapture: PrAssetCapture,
  viewport: "desktop" | "mobile",
) {
  const { executors } = await apiClient.listExecutors();
  const executor = executors.find((candidate) => candidate.type === "local_docker")!;
  const profile = await apiClient.createExecutorProfile(executor.id, {
    name: "Development container",
    config: { image_tag: "kandev/example:latest", dockerfile: "FROM debian:trixie\n" },
    prepare_script: "",
    cleanup_script: "",
    env_vars: [],
  });
  const stored = async () =>
    (await apiClient.getExecutorProfile(executor.id, profile.id)).config ?? {};
  const save = async () => {
    const saved = page.waitForResponse(
      (response) =>
        response.request().method() === "PATCH" &&
        response.url().endsWith(`/profiles/${profile.id}`) &&
        response.ok(),
    );
    await page.getByRole("button", { name: "Save changes" }).click();
    await saved;
  };

  await page.goto(`/settings/executors/${profile.id}`);
  const toggle = page.getByRole("switch", {
    name: "Use the repository's development container",
  });
  await expect(toggle).not.toBeChecked();
  await expect(page.getByTestId("devcontainer-rebuild")).toHaveCount(0);
  await toggle.click();
  await expect(toggle).toBeChecked();
  await save();
  expect((await stored()).devcontainer).toBe("true");
  expect((await stored()).image_tag, "the profile's own image is kept").toBe(
    "kandev/example:latest",
  );

  await page.reload();
  const rebuild = page.getByTestId("devcontainer-rebuild");
  await expect(toggle).toBeChecked();
  await expect(rebuild).toBeEnabled();
  await rebuild.evaluate((element) => element.scrollIntoView({ block: "center" }));
  await prCapture.screenshot(`devcontainer-profile-${viewport}`, {
    caption: `Development container settings on ${viewport}`,
  });
  await rebuild.click();
  await expect(rebuild).toBeDisabled();
  await save();
  const request = (await stored()).devcontainer_rebuild;
  expect(request).toBeTruthy();
  await expect(rebuild).toBeEnabled();

  await page.reload();
  await expect(toggle).toBeChecked();
  await expect(rebuild, "a saved request is not pending again").toBeEnabled();
  expect((await stored()).devcontainer_rebuild).toBe(request);
}
