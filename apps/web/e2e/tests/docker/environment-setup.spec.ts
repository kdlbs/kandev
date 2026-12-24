import { expect, test } from "../../fixtures/docker-test-base";
import { E2E_IMAGE_TAG } from "../../fixtures/docker-probe";
import { approveRevision, createRevision, getSetupSnapshot } from "../../helpers/environment-setup";

test.describe("Docker environment clean check", () => {
  let releaseEnv: (() => Promise<void>) | undefined;
  test.beforeAll(async ({ backend }) => {
    releaseEnv = await backend.useEnv({ KANDEV_FEATURES_ENVIRONMENT_SETUP: "true" });
  });
  test.afterAll(async () => {
    await releaseEnv?.();
  });

  test("proves a manual setup in a fresh container and removes the check container", async ({
    apiClient,
    seedData,
  }) => {
    test.setTimeout(240_000);
    const { executors } = await apiClient.listExecutors();
    const dockerExec = executors.find((executor) => executor.type === "local_docker");
    expect(dockerExec?.id).toBeTruthy();
    const profile = await apiClient.createExecutorProfile(dockerExec!.id, {
      name: "E2E Docker Environment Setup",
      config: { image_tag: E2E_IMAGE_TAG },
      prepare_script: "",
      cleanup_script: "",
      env_vars: seedData.gitConfigEnvVars,
    });
    try {
      const repository = {
        repository_id: seedData.repositoryId,
        base_branch: "main",
        script: "printf repo-setup > repo-marker",
        check_command: "test -f repo-marker",
      };
      const failing = await createRevision(apiClient, profile.id, {
        shared_script: "printf broken > /tmp/docker-setup; exit 41",
        repositories: [repository],
        summary: "Docker setup that fails",
      });
      await approveRevision(apiClient, profile.id, String(failing.id), String(failing.digest));
      await expect
        .poll(async () => (await getSetupSnapshot(apiClient, profile.id)).latest_check?.status, {
          timeout: 180_000,
          message: "Docker clean check should fail before the corrected setup is approved",
        })
        .toBe("failed");

      const revision = await createRevision(apiClient, profile.id, {
        shared_script: "printf docker-setup > /tmp/docker-setup",
        repositories: [repository],
        summary: "Docker shared setup",
      });
      const response = await approveRevision(
        apiClient,
        profile.id,
        String(revision.id),
        String(revision.digest),
      );
      expect(response.check).toBeTruthy();
      await expect
        .poll(async () => (await getSetupSnapshot(apiClient, profile.id)).active_revision?.id, {
          timeout: 180_000,
          message: "Docker clean check should activate the setup",
        })
        .toBe(revision.id);
      const snapshot = await getSetupSnapshot(apiClient, profile.id);
      expect(snapshot.latest_check?.cleanup_error ?? "").toBe("");
    } finally {
      await apiClient.deleteExecutorProfile(profile.id).catch(() => undefined);
    }
  });
});
