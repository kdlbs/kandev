import { expect, type Page } from "@playwright/test";
import type { ApiClient } from "../../helpers/api-client";

export type RecoveryEstimateProfiles = {
  sprites: { id: string; name: string };
  limited: { id: string; name: string };
  local: { id: string; name: string };
  cleanup: () => Promise<void>;
};

export async function createRecoveryEstimateProfiles(
  apiClient: ApiClient,
  suffix: string,
): Promise<RecoveryEstimateProfiles> {
  const createdExecutorIds: string[] = [];
  try {
    const spriteExecutor = await apiClient.createExecutor(`Estimates Sprite ${suffix}`, "sprites");
    createdExecutorIds.push(spriteExecutor.id);
    const sprites = await apiClient.createExecutorProfile(spriteExecutor.id, {
      name: `Journaled Sprite ${suffix}`,
      // Profile creation requires a Sprites token source. This fixture value
      // is never used to launch a session or contact the provider.
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-placeholder-not-used" }],
    });

    const limitedExecutor = await apiClient.createExecutor(
      `Estimates Kubernetes ${suffix}`,
      "k8s",
      {
        auth_mode: "kubeconfig",
        kubeconfig_path: "/tmp/e2e-estimates.kubeconfig",
        namespace: "default",
      },
    );
    createdExecutorIds.push(limitedExecutor.id);
    const limited = await apiClient.createExecutorProfile(limitedExecutor.id, {
      name: `Limited Kubernetes ${suffix}`,
      config: {
        platform: "linux/amd64",
        main_container: "kandev-agent",
        pod_template_yaml:
          "apiVersion: v1\nkind: PodTemplate\ntemplate:\n  spec:\n    containers:\n      - name: kandev-agent\n        image: ghcr.io/kdlbs/kandev:latest\n",
        "workspace.mode": "empty_dir",
      },
    });

    const { executors } = await apiClient.listExecutors();
    const local = executors
      .filter((executor) => ["local", "local_pc"].includes(executor.type))
      .flatMap((executor) => executor.profiles ?? [])[0];
    if (!local) throw new Error("The E2E fixture requires a local executor profile");

    return {
      sprites,
      limited,
      local,
      cleanup: async () => {
        for (const executorId of createdExecutorIds.reverse()) {
          await apiClient.deleteExecutor(executorId);
        }
      },
    };
  } catch (error) {
    for (const executorId of createdExecutorIds.reverse()) {
      await apiClient.deleteExecutor(executorId);
    }
    throw error;
  }
}

export async function selectExecutorProfile(
  page: Page,
  profileName: string,
): Promise<void> {
  const selector = page.getByTestId("executor-profile-selector");
  await selector.click();
  const option = page.getByRole("option").filter({ hasText: profileName });
  await option.waitFor({ state: "visible" });
  await option.click();
  await expect(selector).toContainText(profileName);
}
