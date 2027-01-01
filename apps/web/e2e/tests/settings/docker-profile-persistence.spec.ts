import { test, expect } from "../../fixtures/test-base";
import { setStoreRole } from "../../helpers/session-store";

/**
 * Regression test for the Docker executor profile UI persisting Dockerfile
 * content and image tag. The original bug was that DockerSections owned the
 * `dockerfile` and `image_tag` state via its own useState (instead of lifting
 * to useProfileFormState), so saving the profile never wrote them back to
 * `profile.config`.
 *
 * The "Use defaults" button is the most deterministic exercise of the form
 * because it fills both fields with known values via the same callbacks the
 * editor would use — bypassing CodeMirror, which is awkward to drive.
 */
test.describe("Docker executor profile persistence", () => {
  test("new Docker profile defaults the name and requires a successful image build", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(60_000);
    let createdProfileId: string | null = null;

    await testPage.route("**/api/v1/docker/build", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/x-ndjson",
        body: JSON.stringify({ stream: "Successfully built\n" }) + "\n",
      });
    });

    try {
      await testPage.goto("/settings/executors/new/local_docker");

      await expect(testPage.locator("#profile-name")).toHaveValue("Docker", {
        timeout: 10_000,
      });

      await testPage.getByRole("button", { name: "Use defaults" }).click();
      await expect(testPage.getByRole("button", { name: "Create Profile" })).toHaveCount(0);
      const saveButton = testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" });
      await expect(saveButton).toBeDisabled();

      await expect(
        testPage.getByText("Build this Docker image before creating the profile."),
      ).toBeVisible();

      await testPage.getByRole("button", { name: "Build Image" }).click();
      await expect(testPage.getByText("Success", { exact: true })).toBeVisible({
        timeout: 10_000,
      });

      await expect(saveButton).toBeEnabled();
      await saveButton.click();

      await expect(testPage).toHaveURL(/\/settings\/executors\/[^/]+$/);
      createdProfileId = testPage.url().split("/").pop() ?? null;
      expect(createdProfileId).toBeTruthy();
    } finally {
      if (createdProfileId) {
        await apiClient.deleteExecutorProfile(createdProfileId).catch(() => {});
      }
    }
  });

  test("profile page lists related Docker containers and can remove them during profile deletion", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(60_000);
    const exec = await apiClient.createExecutor("e2e-docker-containers", "local_docker");
    const profile = await apiClient.createExecutorProfile(exec.id, {
      name: "containers",
      config: {
        image_tag: "kandev/e2e:test",
        dockerfile: "FROM busybox\nWORKDIR /workspace\n",
      },
    });
    const containers = [
      {
        id: "container-1",
        name: "kandev-agent-test",
        image: "kandev/e2e:test",
        state: "running",
        status: "Up 5 seconds",
        labels: {
          "kandev.executor_profile_id": profile.id,
          "kandev.task_id": "task-abc123",
          "kandev.task_title": "Readable Task Title",
          "kandev.task_environment_id": "env-123",
        },
      },
    ];
    let visibleContainers = [...containers];
    const removed: string[] = [];

    await testPage.route("**/api/v1/docker/containers?*", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ containers: visibleContainers }),
      });
    });
    await testPage.route("**/api/v1/docker/containers/container-1", async (route) => {
      if (route.request().method() !== "DELETE") {
        await route.fallback();
        return;
      }
      removed.push("container-1");
      visibleContainers = [];
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ success: true }),
      });
    });

    try {
      await testPage.goto(`/settings/executors/${profile.id}`);
      await testPage.getByRole("tab", { name: "General" }).click();

      const row = testPage.getByTestId("docker-container-row-container-1");
      await expect(row).toBeVisible({ timeout: 10_000 });
      await expect(row.getByTestId("docker-container-task")).toContainText("Readable Task Title");
      await expect(row.getByText("Up 5 seconds")).toBeVisible();

      await testPage.getByRole("tab", { name: "Advanced" }).click();
      await testPage.getByRole("button", { name: "Delete Profile" }).click();
      await expect(
        testPage.getByText("1 related Docker container will also be removed."),
      ).toBeVisible();
      await expect(
        testPage.getByRole("checkbox", { name: "Remove related Docker containers" }),
      ).toBeChecked();
      await testPage.getByRole("button", { name: "Delete" }).click();

      await expect.poll(() => removed).toContain("container-1");
    } finally {
      await apiClient.deleteExecutor(exec.id).catch(() => {});
    }
  });

  test("Dockerfile content and image tag round-trip through Save", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(60_000);

    // Create a fresh local_docker executor + profile via the API so we land
    // on a known-empty edit page without polluting workspace defaults.
    const exec = await apiClient.createExecutor("e2e-docker-persistence", "local_docker");
    const profile = await apiClient.createExecutorProfile(exec.id, "default");

    try {
      // Sanity check: profile starts with no docker config persisted.
      const before = await apiClient.getExecutorProfile(exec.id, profile.id);
      expect(before.config?.dockerfile ?? "").toBe("");
      expect(before.config?.image_tag ?? "").toBe("");

      await testPage.goto(`/settings/executors/${profile.id}`);
      // Wait for the page to render — the Image Tag input is a stable anchor.
      await expect(testPage.locator("#image-tag")).toBeVisible({ timeout: 10_000 });

      // Click "Use defaults" → fills both Image Tag input and Dockerfile editor.
      // Visible only when at least one of those fields is empty (which is true
      // for a fresh profile).
      await testPage.getByRole("button", { name: "Use defaults" }).click();

      // Image tag should now be populated; verify via the input value.
      const imageTagInput = testPage.locator("#image-tag");
      await expect(imageTagInput).not.toHaveValue("", { timeout: 5_000 });
      const populatedTag = await imageTagInput.inputValue();
      expect(populatedTag).toMatch(/.+:.+/); // shape "name:tag"

      const floatingSave = testPage.getByTestId("settings-floating-save");
      await floatingSave.getByRole("button", { name: "Save changes" }).click();
      await expect(
        testPage.getByTestId("toast-message").getByText("Profile saved", { exact: true }),
      ).toBeVisible({ timeout: 10_000 });

      await expect(floatingSave).not.toBeVisible({ timeout: 10_000 });

      // Verify the values landed on profile.config.
      await expect
        .poll(
          async () => {
            const after = await apiClient.getExecutorProfile(exec.id, profile.id);
            return {
              dockerfile: (after.config?.dockerfile ?? "").trim(),
              imageTag: after.config?.image_tag ?? "",
            };
          },
          {
            timeout: 10_000,
            message: "Dockerfile + image_tag should persist on profile.config after Save",
          },
        )
        .toEqual(expect.objectContaining({ imageTag: populatedTag }));

      const after = await apiClient.getExecutorProfile(exec.id, profile.id);
      expect((after.config?.dockerfile ?? "").length).toBeGreaterThan(0);
      expect(after.config?.image_tag).toBe(populatedTag);

      // Reload and confirm the editor renders with the saved value.
      await testPage.reload();
      await expect(testPage.locator("#image-tag")).toHaveValue(populatedTag, { timeout: 10_000 });
    } finally {
      await apiClient.deleteExecutor(exec.id).catch(() => {});
    }
  });

  /**
   * The network card writes three keys. An untouched card must write none, so
   * a profile saved without it keeps behaving exactly as it did before the
   * card existed.
   *
   * @covers AC-EXECUTORS-DOCKER-NETWORKS-003.1
   * @covers AC-EXECUTORS-DOCKER-NETWORKS-003.4
   */
  test("container networks persist through Save and reload", async ({ testPage, apiClient }) => {
    const exec = await apiClient.createExecutor("e2e-networks-persistence", "local_docker");
    const profile = await apiClient.createExecutorProfile(exec.id, {
      name: "networks",
      config: { image_tag: "kandev-agent:e2e" },
    });
    await testPage.route("**/api/v1/docker/containers?*", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: '{"containers":[]}',
      });
    });

    try {
      await testPage.goto(`/settings/executors/${profile.id}`);
      await testPage.getByRole("tab", { name: "Advanced" }).click();
      const primary = testPage.locator("#docker-primary-network");
      await expect(primary).toHaveValue("");

      // Saving without touching the card must not introduce any network key.
      await expect
        .poll(async () => (await apiClient.getExecutorProfile(exec.id, profile.id)).config)
        .not.toHaveProperty("docker_network");

      await primary.fill("lab-bridge");
      await testPage.locator("#docker-primary-gw-priority").fill("10");
      await testPage.getByRole("button", { name: "Add network" }).click();
      await testPage.locator("#docker-additional-network-0").fill("lan-macvlan");
      await testPage.locator("#docker-additional-priority-0").fill("-10");

      await testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" })
        .click();
      await expect
        .poll(async () => (await apiClient.getExecutorProfile(exec.id, profile.id)).config)
        .toMatchObject({
          docker_network: "lab-bridge",
          docker_network_gw_priority: "10",
          docker_additional_networks: '[{"name":"lan-macvlan","gw_priority":-10}]',
        });

      await testPage.reload();
      await expect(testPage.locator("#docker-primary-network")).toHaveValue("lab-bridge");
      await expect(testPage.locator("#docker-additional-network-0")).toHaveValue("lan-macvlan");
      await expect(testPage.locator("#docker-additional-priority-0")).toHaveValue("-10");
    } finally {
      await apiClient.deleteExecutor(exec.id).catch(() => {});
    }
  });

  test("user namespace support persists through Save and reload", async ({
    testPage,
    apiClient,
  }) => {
    const exec = await apiClient.createExecutor("e2e-userns-persistence", "local_docker");
    const profile = await apiClient.createExecutorProfile(exec.id, {
      name: "userns",
      config: { image_tag: "kandev-agent:e2e" },
    });
    await testPage.route("**/api/v1/docker/containers?*", async (route) => {
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: '{"containers":[]}',
      });
    });

    try {
      await testPage.goto(`/settings/executors/${profile.id}`);
      const toggle = testPage.getByRole("switch", { name: "User namespace support" });
      await expect(toggle).not.toBeChecked();

      await toggle.click();
      await testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" })
        .click();
      await expect(
        testPage.getByTestId("toast-message").getByText("Profile saved", { exact: true }),
      ).toBeVisible();
      await expect
        .poll(async () => (await apiClient.getExecutorProfile(exec.id, profile.id)).config)
        .toMatchObject({ allow_user_namespaces: "true" });

      await testPage.reload();
      await expect(toggle).toBeChecked();

      await toggle.click();
      await testPage
        .getByTestId("settings-floating-save")
        .getByRole("button", { name: "Save changes" })
        .click();
      await expect
        .poll(async () => (await apiClient.getExecutorProfile(exec.id, profile.id)).config)
        .not.toHaveProperty("allow_user_namespaces");
    } finally {
      await apiClient.deleteExecutor(exec.id).catch(() => {});
    }
  });

  /**
   * POST /api/v1/docker/build is admin-gated on the backend, so a member must
   * not be shown an enabled control that can only end in a 403. Auth is
   * disabled in e2e, which leaves the role undefined and the button enabled,
   * so the member identity is injected through the store bridge the same way
   * the message-queue settings spec does.
   */
  test("member sees the build control disabled with an explanation", async ({ testPage }) => {
    await testPage.goto("/settings/executors/new/local_docker");
    await expect(testPage.locator("#profile-name")).toHaveValue("Docker", { timeout: 10_000 });
    await testPage.getByRole("button", { name: "Use defaults" }).click();

    const buildButton = testPage.getByRole("button", { name: "Build Image" });
    await expect(buildButton).toBeEnabled();

    await setStoreRole(testPage, "member");

    await expect(buildButton).toBeDisabled();
    await expect(testPage.getByText("Only administrators can build images.")).toBeVisible();
  });
});
