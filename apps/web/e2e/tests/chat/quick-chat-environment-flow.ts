import type { Executor } from "../../../lib/types/http";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { expect, test } from "../../fixtures/test-base";
import {
  addQuickChatRemoteRepository,
  openQuickChatSetup,
  selectAgentIfNeeded,
} from "./quick-chat-helpers";

const FIXTURE_EXECUTORS = [
  {
    id: "quick-chat-local-executor",
    name: "Local",
    type: "local",
    profileId: "quick-chat-local-profile",
    profileName: "Local",
  },
  {
    id: "quick-chat-worktree-executor",
    name: "Worktree",
    type: "worktree",
    profileId: "quick-chat-worktree-profile",
    profileName: "Worktree",
  },
  {
    id: "quick-chat-docker-executor",
    name: "Docker",
    type: "local_docker",
    profileId: "quick-chat-docker-profile",
    profileName: "default",
    config: { remote_credentials: '["token"]' },
  },
  {
    id: "quick-chat-k8s-executor",
    name: "K8s",
    type: "k8s",
    profileId: "quick-chat-k8s-profile",
    profileName: "Dev",
    config: { remote_credentials: '["token"]' },
  },
  {
    id: "quick-chat-ssh-executor",
    name: "SSH",
    type: "ssh",
    profileId: "quick-chat-ssh-profile",
    profileName: "build-box",
  },
] as const;

async function installEnvironmentFixtures(page: import("@playwright/test").Page) {
  const now = new Date().toISOString();
  const executors = FIXTURE_EXECUTORS.map((fixture) => ({
    id: fixture.id,
    name: fixture.name,
    type: fixture.type,
    status: "active",
    is_system: false,
    created_at: now,
    updated_at: now,
    profiles: [
      {
        id: fixture.profileId,
        executor_id: fixture.id,
        executor_type: fixture.type,
        executor_name: fixture.name,
        name: fixture.profileName,
        config: "config" in fixture ? fixture.config : {},
        prepare_script: "",
        cleanup_script: "",
        created_at: now,
        updated_at: now,
      },
    ],
  })) as Executor[];
  await page.route("**/api/v1/executors**", (route) => {
    const url = new URL(route.request().url());
    if (route.request().method() !== "GET" || url.pathname !== "/api/v1/executors") {
      return route.continue();
    }
    return route.fulfill({ json: { executors } });
  });
  await page.route("**/api/v1/executor-availability", (route) =>
    route.fulfill({ json: { effective: { ssh: "administrator" }, can_manage: false } }),
  );
  await page.route("**/api/v1/remote-credentials", (route) =>
    route.fulfill({
      json: {
        auth_specs: [{ id: "mock-agent", methods: [{ method_id: "token", type: "file" }] }],
      },
    }),
  );
}

async function selectEnvironment(
  page: import("@playwright/test").Page,
  dialog: import("@playwright/test").Locator,
  profileId: string,
  mobile: boolean,
) {
  const trigger = dialog.getByTestId("quick-chat-environment");
  if (mobile) await trigger.tap();
  else await trigger.click();
  const option = page.locator(`[role="option"][data-value="${profileId}"]`);
  await expect(option).toBeVisible();
  if (mobile)
    await expect
      .poll(() => option.boundingBox().then((box) => box?.height ?? 0))
      .toBeGreaterThanOrEqual(44);
  if (mobile) await option.tap();
  else await option.click();
}

export function environmentScenarios(mobile: boolean) {
  test(`chooses executor profiles in Quick Chat${mobile ? " on phone" : ""}`, async ({
    testPage,
    apiClient,
    prCapture,
  }) => {
    await testPage.setViewportSize(
      mobile ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    );
    await installEnvironmentFixtures(testPage);
    await apiClient.mockGitHubAddBranches("kandev-fixture", "quick-chat-remote", [
      { name: "main" },
    ]);
    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage, "Mock");
    await addQuickChatRemoteRepository(
      dialog,
      testPage,
      "https://github.com/kandev-fixture/quick-chat-remote",
      mobile,
    );

    const trigger = dialog.getByTestId("quick-chat-environment");
    await expect(trigger).toBeVisible();
    await expect(trigger).toHaveAttribute("data-testid", "quick-chat-environment");
    for (const fixture of FIXTURE_EXECUTORS.slice(0, 4)) {
      await selectEnvironment(testPage, dialog, fixture.profileId, mobile);
      await expect(trigger).toContainText(fixture.profileName);
    }

    if (mobile) await trigger.tap();
    else await trigger.click();
    const sshOption = testPage.locator(
      `[role="option"][data-value="${FIXTURE_EXECUTORS[4].profileId}"]`,
    );
    await expect(sshOption).toBeDisabled();
    await expect(sshOption).toContainText("This executor type is disabled on this instance.");
    await prCapture.screenshot(
      mobile ? "environment-disabled-reason-phone" : "environment-disabled-reason-desktop",
      {
        caption: mobile
          ? "Quick Chat explains why SSH is unavailable in the phone environment picker"
          : "Quick Chat explains why SSH is unavailable in the desktop environment picker",
      },
    );
    await testPage.keyboard.press("Escape");

    const environment = dialog.getByTestId("quick-chat-environment");
    await selectEnvironment(testPage, dialog, FIXTURE_EXECUTORS[2].profileId, mobile);
    await dialog.getByTestId("task-description-input").fill("Keep this Docker setup selected.");
    await testPage.route("**/api/v1/workspaces/*/quick-chat", (route) =>
      route.fulfill({
        status: 422,
        contentType: "application/json",
        body: JSON.stringify({
          error: "The E2E executor binding is intentionally rejected.",
          error_code: "quick_chat_creation_rejected",
        }),
      }),
    );
    const request = testPage.waitForRequest(
      (candidate) =>
        candidate.method() === "POST" && new URL(candidate.url()).pathname.endsWith("/quick-chat"),
    );
    const send = dialog.getByTestId("quick-chat-send");
    if (mobile) await send.tap();
    else await send.click();
    const payload = (await request).postDataJSON() as {
      executor_id: string;
      executor_profile_id: string;
    };
    expect(payload).toMatchObject({
      executor_id: FIXTURE_EXECUTORS[2].id,
      executor_profile_id: FIXTURE_EXECUTORS[2].profileId,
    });
    await expect(environment).toContainText("Docker");
    await expect(dialog.getByTestId("task-description-input")).toHaveValue(
      "Keep this Docker setup selected.",
    );
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot(mobile ? "environment-phone" : "environment-desktop", {
      caption: mobile
        ? "Quick Chat environment choices in the phone picker"
        : "Quick Chat environment choices in the desktop picker",
    });
  });

  if (!mobile) {
    test("requires a profile when the default executor has multiple profiles", async ({
      testPage,
      apiClient,
      seedData,
      prCapture,
    }) => {
      const { workspaces } = await apiClient.listWorkspaces();
      const workspace = workspaces.find((candidate) => candidate.id === seedData.workspaceId);
      expect(workspace).toBeTruthy();
      const originalExecutorId = workspace?.default_executor_id ?? "";
      const { executors } = await apiClient.listExecutors();
      const localExecutor = executors.find((executor) => executor.type === "local");
      expect(localExecutor).toBeTruthy();

      let extraProfileId: string | undefined;
      try {
        await apiClient.updateWorkspace(seedData.workspaceId, {
          default_executor_id: localExecutor!.id,
        });
        const extraProfile = await apiClient.createExecutorProfile(localExecutor!.id, {
          name: "Quick Chat profile choice",
        });
        extraProfileId = extraProfile.id;

        await testPage.setViewportSize({ width: 1440, height: 900 });
        const dialog = await openQuickChatSetup(testPage);
        await selectAgentIfNeeded(dialog, testPage, "Mock");
        await dialog.getByTestId("task-description-input").fill("Choose a Local profile.");

        await expect(dialog.getByTestId("quick-chat-environment-profile-required")).toContainText(
          "Choose an executor profile to continue.",
        );
        await expect(dialog.getByTestId("quick-chat-send")).toBeDisabled();

        const trigger = dialog.getByTestId("quick-chat-environment");
        await trigger.click();
        await expect(testPage.locator('[role="option"]').filter({ hasText: "Local" })).toHaveCount(
          2,
        );
        await expect(dialog.getByTestId("quick-chat-send")).toBeDisabled();
        await assertNoDocumentHorizontalOverflow(testPage);
        await prCapture.screenshot("environment-profile-required-desktop", {
          caption: "Quick Chat requires choosing between multiple Local profiles before sending",
        });
      } finally {
        try {
          if (extraProfileId) await apiClient.deleteExecutorProfile(extraProfileId);
        } finally {
          await apiClient.updateWorkspace(seedData.workspaceId, {
            default_executor_id: originalExecutorId,
          });
        }
      }
    });
  }
}
