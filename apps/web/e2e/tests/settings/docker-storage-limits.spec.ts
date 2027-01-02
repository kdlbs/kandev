import { expect, test } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import {
  createDockerStorageProfile,
  deleteDockerStorageProfile,
  type DockerExecutorType,
} from "./docker-storage-limits-helpers";

test.describe("Docker profile storage limits", () => {
  test("saves, reloads, and clears limits on both Docker profile types", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    test.setTimeout(60_000);
    for (const type of ["local_docker", "remote_docker"] as DockerExecutorType[]) {
      const { executor, profile } = await createDockerStorageProfile(apiClient, type, "desktop");
      try {
        await testPage.goto(`/settings/executors/${profile.id}`);
        await testPage.getByRole("tab", { name: "Advanced" }).click();
        const memoryLimit = testPage.locator("#docker-memory-limit");
        const tmpSize = testPage.locator("#docker-tmp-size");
        const logMaxSize = testPage.locator("#docker-log-max-size");
        const logMaxFiles = testPage.locator("#docker-log-max-files");
        await expect(memoryLimit).toBeVisible();
        await expect(memoryLimit).toHaveValue("");
        await expect(tmpSize).toBeVisible();
        await expect(tmpSize).toHaveValue("");
        await memoryLimit.fill("lots");
        await expect(memoryLimit).toHaveAttribute("aria-invalid", "true");
        await expect(testPage.locator("#docker-memory-limit-help")).toContainText("10g");
        const invalidSave = testPage
          .getByTestId("settings-floating-save")
          .getByRole("button", { name: /save/i });
        const patchRequests: string[] = [];
        testPage.on("request", (request) => {
          if (request.method() === "PATCH" && request.url().includes(`/profiles/${profile.id}`)) {
            patchRequests.push(request.url());
          }
        });
        await expect(invalidSave).toBeEnabled();
        await invalidSave.click();
        await dwell(testPage, 150, "negative-assertion", "invalid storage values must not save");
        expect(patchRequests).toEqual([]);
        await expect(
          testPage
            .getByTestId("settings-floating-save")
            .getByRole("button", { name: "1 field needs attention" }),
        ).toBeVisible();
        await memoryLimit.fill("10g");
        await expect(memoryLimit).toHaveAttribute("aria-invalid", "false");
        await tmpSize.fill("2g");
        await logMaxSize.fill("100m");
        await logMaxFiles.fill("3");

        const save = testPage
          .getByTestId("settings-floating-save")
          .getByRole("button", { name: "Save changes" });
        await expect(save).toBeEnabled();
        await save.click();
        await expect
          .poll(async () => (await apiClient.getExecutorProfile(executor.id, profile.id)).config)
          .toMatchObject({
            docker_memory_limit: "10g",
            docker_tmp_size: "2g",
            docker_log_max_size: "100m",
            docker_log_max_files: "3",
            custom_storage_test_key: "keep-me",
          });

        await testPage.reload();
        await expect(memoryLimit).toHaveValue("10g");
        await expect(tmpSize).toHaveValue("2g");
        await expect(logMaxSize).toHaveValue("100m");
        await expect(logMaxFiles).toHaveValue("3");
        const limitsCard = testPage
          .locator('[data-settings-dirty-level="card"]')
          .filter({ has: memoryLimit });
        await limitsCard.scrollIntoViewIfNeeded();
        await prCapture.screenshot(`docker-container-limits-${type}`, {
          caption: "Container limits card saves and reloads memory, /tmp and log limits",
          locator: limitsCard,
        });

        await memoryLimit.fill("");
        await tmpSize.fill("");
        await testPage
          .getByTestId("settings-floating-save")
          .getByRole("button", { name: "Save changes" })
          .click();
        await expect
          .poll(async () => {
            const config = (await apiClient.getExecutorProfile(executor.id, profile.id)).config;
            return {
              memoryLimit: config?.docker_memory_limit,
              tmpSize: config?.docker_tmp_size,
              logMaxSize: config?.docker_log_max_size,
              logMaxFiles: config?.docker_log_max_files,
              customStorageKey: config?.custom_storage_test_key,
            };
          })
          .toEqual({
            memoryLimit: undefined,
            tmpSize: undefined,
            logMaxSize: "100m",
            logMaxFiles: "3",
            customStorageKey: "keep-me",
          });

        await testPage.reload();
        await expect(memoryLimit).toHaveValue("");
        await expect(tmpSize).toHaveValue("");
        await expect(logMaxSize).toHaveValue("100m");
        await expect(logMaxFiles).toHaveValue("3");
      } finally {
        await deleteDockerStorageProfile(apiClient, executor.id, profile.id);
      }
    }
  });
});
