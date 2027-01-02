import { expect, test } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import {
  createDockerStorageProfile,
  deleteDockerStorageProfile,
  expectNoHorizontalOverflow,
  expectTouchTarget,
  type DockerExecutorType,
} from "./docker-storage-limits-helpers";

test.describe("Docker profile storage limits on mobile", () => {
  test("resets and saves limits by touch on both Docker profile types", async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    test.setTimeout(60_000);
    for (const type of ["local_docker", "remote_docker"] as DockerExecutorType[]) {
      const { executor, profile } = await createDockerStorageProfile(apiClient, type, "mobile", {
        docker_memory_limit: "10g",
        docker_tmp_size: "2g",
      });
      try {
        await testPage.goto(`/settings/executors/${profile.id}`);
        await testPage.getByRole("tab", { name: "Advanced" }).tap();
        const memoryLimit = testPage.locator("#docker-memory-limit");
        const tmpSize = testPage.locator("#docker-tmp-size");
        const logMaxSize = testPage.locator("#docker-log-max-size");
        await expect(memoryLimit).toHaveValue("10g");
        await expect(tmpSize).toHaveValue("2g");
        await memoryLimit.fill("20g");
        await tmpSize.fill("4g");

        const floatingSave = testPage.getByTestId("settings-floating-save");
        const reset = floatingSave.getByRole("button", { name: "Reset" });
        await expectTouchTarget(reset);
        await expectNoHorizontalOverflow(testPage);
        await reset.tap();
        await expect(memoryLimit).toHaveValue("10g");
        await expect(tmpSize).toHaveValue("2g");

        await memoryLimit.fill("lots");
        await expect(memoryLimit).toHaveAttribute("aria-invalid", "true");
        const invalidSave = floatingSave.getByRole("button", { name: /save/i });
        const patchRequests: string[] = [];
        testPage.on("request", (request) => {
          if (request.method() === "PATCH" && request.url().includes(`/profiles/${profile.id}`)) {
            patchRequests.push(request.url());
          }
        });
        await expect(invalidSave).toBeEnabled();
        await invalidSave.tap();
        await dwell(testPage, 150, "negative-assertion", "invalid storage values must not save");
        expect(patchRequests).toEqual([]);
        await expect(
          testPage
            .getByTestId("settings-floating-save")
            .getByRole("button", { name: "1 field needs attention" }),
        ).toBeVisible();
        await expectNoHorizontalOverflow(testPage);
        await memoryLimit.fill("12g");
        await logMaxSize.fill("150m");
        const save = floatingSave.getByRole("button", { name: "Save changes" });
        await expectTouchTarget(save);
        await expectNoHorizontalOverflow(testPage);
        await save.tap();
        await expect
          .poll(async () => (await apiClient.getExecutorProfile(executor.id, profile.id)).config)
          .toMatchObject({
            docker_memory_limit: "12g",
            docker_tmp_size: "2g",
            docker_log_max_size: "150m",
            custom_storage_test_key: "keep-me",
          });

        await testPage.reload();
        await expect(memoryLimit).toHaveValue("12g");
        await expect(tmpSize).toHaveValue("2g");
        await expect(logMaxSize).toHaveValue("150m");
        await expectNoHorizontalOverflow(testPage);
        const limitsCard = testPage
          .locator('[data-settings-dirty-level="card"]')
          .filter({ has: memoryLimit });
        await limitsCard.scrollIntoViewIfNeeded();
        await prCapture.screenshot(`mobile-docker-container-limits-${type}`, {
          caption: "Phone Container limits card saves memory, /tmp and log limits without overflow",
          locator: limitsCard,
        });
      } finally {
        await deleteDockerStorageProfile(apiClient, executor.id, profile.id);
      }
    }
  });
});
