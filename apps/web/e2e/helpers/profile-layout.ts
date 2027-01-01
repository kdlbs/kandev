import fs from "node:fs";
import path from "node:path";
import type { Page } from "@playwright/test";
import type { ApiClient } from "./api-client";
import { waitForAnimations } from "./layout-assertions";

export async function createSpritesProfile(api: ApiClient, name: string) {
  const executor = await api.createExecutor(`${name} executor`, "sprites");
  const secret = await api.createSecret(
    `${name.toLowerCase().replaceAll(" ", "-")}-token`,
    "fixture-token",
  );
  const profile = await api.createExecutorProfile(executor.id, {
    name,
    config: { sprites_version: "2" },
    prepare_script: "echo profile prepare",
    cleanup_script: "",
    env_vars: [{ key: "SPRITES_API_TOKEN", secret_id: secret.id }],
  });
  return {
    executorId: executor.id,
    profileId: profile.id,
    cleanup: async () => {
      await api.deleteExecutorProfile(profile.id).catch(() => undefined);
      await api.deleteSecret(secret.id).catch(() => undefined);
      await api.deleteExecutor(executor.id).catch(() => undefined);
    },
  };
}

export async function routeSprites(page: Page) {
  await page.route("**/api/v1/sprites/status?*", (route) =>
    route.fulfill({ json: { connected: true, token_configured: true, instance_count: 0 } }),
  );
  await page.route("**/api/v1/sprites/instances?*", (route) => route.fulfill({ json: [] }));
}

export async function captureExecutorLayout(
  page: Page,
  filename: string,
  fullPage: boolean,
): Promise<void> {
  const destination = path.resolve(process.cwd(), "../../tmp/executor-ui");
  fs.mkdirSync(destination, { recursive: true });
  await waitForAnimations(page);
  await page.screenshot({ path: path.join(destination, filename), fullPage });
}

export function activeSetupSnapshot(profileId: string) {
  return {
    eligible: true,
    executor_profile_id: profileId,
    active_revision: {
      id: "profile-layout-active-revision",
      executor_profile_id: profileId,
      status: "active",
      shared_script: "echo shared setup",
      repositories: [
        {
          repository_id: "profile-layout-repository",
          repository_name: "profile-layout-repo",
          base_branch: "main",
          script: "echo repository setup",
          check_command: "",
        },
      ],
      required_secrets: [],
      secret_bindings: [],
      summary: "Saved profile layout scripts.",
      digest: "profile-layout-digest",
    },
    agent_results: [],
    history_count: 1,
  };
}

export function failedSetupSnapshot(profileId: string) {
  return {
    eligible: true,
    executor_profile_id: profileId,
    latest_run: {
      id: "profile-layout-failed-run",
      status: "failed",
      created_at: "2026-12-30T10:00:00Z",
      error_message: "Prepare script failed.",
    },
    agent_results: [],
    history_count: 0,
  };
}
