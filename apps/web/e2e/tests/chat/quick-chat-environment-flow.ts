import type { Locator, Page } from "@playwright/test";
import type { Executor } from "../../../lib/types/http";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { expect, test } from "../../fixtures/test-base";
import {
  addQuickChatRemoteRepository,
  openQuickChatSetup,
  selectAgentIfNeeded,
} from "./quick-chat-helpers";
import { expectPromptKeepsFocusAfterOutsideDismissal } from "../../helpers/popover-prompt-dismissal";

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

const REMOTE_REPOSITORY_URL = "https://github.com/kandev-fixture/quick-chat-remote";

async function installEnvironmentFixtures(page: Page) {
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

async function addConfiguredRemoteProfileToCatalog(page: Page) {
  await page.route("**/api/v1/executors**", async (route) => {
    if (
      route.request().method() !== "GET" ||
      new URL(route.request().url()).pathname !== "/api/v1/executors"
    ) {
      return route.continue();
    }
    const response = await route.fetch();
    const body = (await response.json()) as { executors?: Executor[] };
    const now = new Date().toISOString();
    body.executors = [
      ...(body.executors ?? []),
      {
        id: "quick-chat-catalog-remote-executor",
        name: "Catalog remote",
        type: "ssh",
        status: "active",
        is_system: false,
        created_at: now,
        updated_at: now,
        profiles: [
          {
            id: "quick-chat-catalog-remote-profile",
            executor_id: "quick-chat-catalog-remote-executor",
            executor_type: "ssh",
            executor_name: "Catalog remote",
            name: "Catalog",
            prepare_script: "",
            cleanup_script: "",
            created_at: now,
            updated_at: now,
          },
        ],
      },
    ];
    await route.fulfill({
      status: response.status(),
      contentType: "application/json",
      body: JSON.stringify(body),
    });
  });
}

async function environmentDescription(dialog: Locator): Promise<string> {
  return (await dialog.getByTestId("quick-chat-environment-description").textContent()) ?? "";
}

async function tapOrClick(locator: Locator, mobile: boolean) {
  if (mobile) await locator.tap();
  else await locator.click();
}

async function selectEnvironment(page: Page, dialog: Locator, profileId: string, mobile: boolean) {
  const trigger = dialog.getByTestId("quick-chat-environment");
  await tapOrClick(trigger, mobile);
  const option = page.locator(`[role="option"][data-value="${profileId}"]`);
  await expect(option).toBeVisible();
  if (mobile)
    await expect
      .poll(() => option.boundingBox().then((box) => box?.height ?? 0))
      .toBeGreaterThanOrEqual(44);
  await tapOrClick(option, mobile);
  await expect(trigger).toBeFocused();
}

async function expectEnvironmentTriggerPresentation(args: {
  page: Page;
  dialog: Locator;
  trigger: Locator;
  mobile: boolean;
  capture: (name: string, options: { caption: string }) => Promise<void>;
}) {
  const { page, dialog, trigger, mobile, capture } = args;
  const tooltip = page.getByRole("tooltip", { name: /Environment/ });
  await expect(trigger).toBeVisible();
  await expect(trigger).toHaveAttribute("data-testid", "quick-chat-environment");
  await expect(trigger).toHaveAccessibleName("Environment");
  await expect.poll(() => environmentDescription(dialog)).toBe("Worktree");
  const triggerBox = await trigger.boundingBox();
  expect(triggerBox).not.toBeNull();
  if (!mobile) {
    expect(Math.abs((triggerBox?.width ?? 0) - 28)).toBeLessThanOrEqual(1);
    expect(Math.abs((triggerBox?.height ?? 0) - 28)).toBeLessThanOrEqual(1);
  } else {
    expect(triggerBox?.width ?? 0).toBeGreaterThanOrEqual(44);
    expect(triggerBox?.height ?? 0).toBeGreaterThanOrEqual(44);
  }
  await page.mouse.move(0, 0);
  await trigger.evaluate(() => (document.activeElement as HTMLElement | null)?.blur());
  await expect(page.getByRole("tooltip")).toBeHidden();
  await capture(mobile ? "environment-toolbar-phone" : "environment-toolbar-desktop", {
    caption: mobile
      ? "Phone Quick Chat keeps every toolbar control in one row with Environment visible"
      : "Desktop Quick Chat shows the code monitor beside the windowed source trigger and configuration action",
  });
  if (!mobile) {
    await trigger.hover();
    await expect(tooltip).toContainText("Environment");
    await expect(tooltip).toContainText("Worktree");
    await capture("environment-tooltip-desktop", {
      caption: "The desktop code monitor names the effective Worktree environment on hover",
    });
    await page.mouse.move(0, 0);
    await expect(tooltip).toBeHidden();
    await trigger.focus();
    await expect(tooltip).toContainText("Environment");
    await expect(tooltip).toContainText("Worktree");
  }
}

async function expectEnvironmentChooserRows(args: {
  page: Page;
  trigger: Locator;
  mobile: boolean;
  capture: (name: string, options: { caption: string }) => Promise<void>;
}) {
  const { page, trigger, mobile, capture } = args;
  await tapOrClick(trigger, mobile);
  const selectedOption = page.locator(
    `[role="option"][data-value="${FIXTURE_EXECUTORS[3].profileId}"]`,
  );
  await expect(selectedOption).toBeVisible();
  await expect(selectedOption.locator("svg").last()).toHaveCSS("opacity", "1");
  const sshOption = page.locator(`[role="option"][data-value="${FIXTURE_EXECUTORS[4].profileId}"]`);
  await expect(sshOption).toBeDisabled();
  await expect(sshOption).toContainText("This executor type is disabled on this instance.");
  await capture(
    mobile ? "environment-disabled-reason-phone" : "environment-disabled-reason-desktop",
    {
      caption: mobile
        ? "Quick Chat explains why SSH is unavailable in the phone environment picker"
        : "Quick Chat explains why SSH is unavailable in the desktop environment picker",
    },
  );
  await page.keyboard.press("Escape");
  await expect(trigger).toBeFocused();
}

async function expectEnvironmentOutsidePointerPreservesDraft(
  page: Page,
  dialog: Locator,
  trigger: Locator,
) {
  const editor = dialog.getByTestId("task-description-input");
  const popover = page.locator('[data-slot="popover-content"]').filter({
    has: page.locator('input[placeholder="Search profiles..."]'),
  });
  const draft = "Keep this draft while closing the environment picker";
  await editor.fill(draft);
  await trigger.click();
  await expectPromptKeepsFocusAfterOutsideDismissal({
    page,
    prompt: editor,
    popover,
    trigger,
  });
  await page.keyboard.press("Space");
  await page.keyboard.type("Z");
  await expect(editor).toHaveValue(`${draft} Z`);
  await expect(popover).toBeHidden();
  await expect(editor).toBeFocused();
}

async function expectEnvironmentToolbarFits(page: Page, dialog: Locator, mobile: boolean) {
  const controls = [
    dialog.getByTestId(mobile ? "mobile-repository-manager" : "add-repository"),
    dialog.getByRole("button", { name: "Attach files" }),
    dialog.getByTestId("quick-chat-environment"),
    dialog.getByTestId("quick-chat-configuration-action"),
    dialog.getByTestId("agent-profile-selector"),
    dialog.getByTestId("quick-chat-send"),
  ];
  const toolbar = dialog.getByTestId("quick-chat-composer-toolbar");
  for (const width of [320, 360, 390]) {
    await page.setViewportSize({ width, height: 844 });
    await expect.poll(() => page.evaluate(() => window.innerWidth)).toBe(width);
    await expect
      .poll(
        async () => (await dialog.getByTestId("agent-profile-selector").boundingBox())?.height ?? 0,
      )
      .toBeGreaterThanOrEqual(44);
    await waitForFiniteAnimations(dialog);
    await expect.poll(async () => (await toolbar.boundingBox())?.width ?? 0).toBeGreaterThan(0);
    const toolbarBox = await toolbar.boundingBox();
    const boxes = await Promise.all(controls.map((control) => control.boundingBox()));
    if (!toolbarBox || boxes.some((box) => !box)) throw new Error("toolbar bounds missing");
    const settled = boxes as NonNullable<(typeof boxes)[number]>[];
    for (const [index, box] of settled.entries()) {
      expect(box.width, `control ${index} width at ${width}px`).toBeGreaterThanOrEqual(44);
      expect(box.height, `control ${index} height at ${width}px`).toBeGreaterThanOrEqual(44);
      expect(
        Math.abs(box.y + box.height / 2 - settled[0].y - settled[0].height / 2),
        `control ${index} vertical alignment at ${width}px`,
      ).toBeLessThanOrEqual(1);
      expect(box.x, `control ${index} left edge at ${width}px`).toBeGreaterThanOrEqual(
        toolbarBox.x - 1,
      );
      expect(box.x + box.width, `control ${index} right edge at ${width}px`).toBeLessThanOrEqual(
        toolbarBox.x + toolbarBox.width + 1,
      );
      if (index > 0) {
        const previous = settled[index - 1];
        expect(
          previous.x + previous.width,
          `control ${index - 1} and ${index} overlap at ${width}px`,
        ).toBeLessThanOrEqual(box.x + 0.5);
      }
    }
    await expect
      .poll(() => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth))
      .toBe(true);
  }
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
    await addQuickChatRemoteRepository(dialog, testPage, REMOTE_REPOSITORY_URL, mobile);

    const trigger = dialog.getByTestId("quick-chat-environment");
    await expectEnvironmentTriggerPresentation({
      page: testPage,
      dialog,
      trigger,
      mobile,
      capture: (name, options) => prCapture.screenshot(name, options),
    });
    for (const fixture of FIXTURE_EXECUTORS.slice(0, 4)) {
      await selectEnvironment(testPage, dialog, fixture.profileId, mobile);
      await expect.poll(() => environmentDescription(dialog)).toContain(fixture.profileName);
    }
    await expectEnvironmentChooserRows({
      page: testPage,
      trigger,
      mobile,
      capture: (name, options) => prCapture.screenshot(name, options),
    });
    if (!mobile) {
      await expectEnvironmentOutsidePointerPreservesDraft(testPage, dialog, trigger);
    }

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
    await tapOrClick(send, mobile);
    const payload = (await request).postDataJSON() as {
      executor_id: string;
      executor_profile_id: string;
    };
    expect(payload).toMatchObject({
      executor_id: FIXTURE_EXECUTORS[2].id,
      executor_profile_id: FIXTURE_EXECUTORS[2].profileId,
    });
    await expect.poll(() => environmentDescription(dialog)).toContain("Docker");
    await expect(dialog.getByTestId("task-description-input")).toHaveValue(
      "Keep this Docker setup selected.",
    );
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot(mobile ? "environment-phone" : "environment-desktop", {
      caption: mobile
        ? "Quick Chat environment choices in the phone picker"
        : "Quick Chat environment choices in the desktop picker",
    });
    await expectEnvironmentToolbarFits(testPage, dialog, mobile);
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
        await addConfiguredRemoteProfileToCatalog(testPage);

        await testPage.setViewportSize({ width: 1440, height: 900 });
        const dialog = await openQuickChatSetup(testPage);
        await selectAgentIfNeeded(dialog, testPage, "Mock");
        await dialog.getByTestId("task-description-input").fill("Choose a Local profile.");

        await expect(dialog.getByTestId("quick-chat-environment-profile-required")).toContainText(
          "Choose an executor profile to continue.",
        );
        await expect(dialog.getByTestId("quick-chat-send")).toBeDisabled();

        const trigger = dialog.getByTestId("quick-chat-environment");
        await expect(trigger).toBeVisible();
        await expect.poll(() => environmentDescription(dialog)).toBe("Choose environment");
        await trigger.click();
        const options = testPage.locator('[role="option"]').filter({ hasText: "Local" });
        await expect(options).toHaveCount(2);
        await expect(dialog.getByTestId("quick-chat-send")).toBeDisabled();
        const choice = testPage.locator(`[role="option"][data-value="${extraProfileId}"]`);
        await choice.click();
        await expect(trigger).toBeFocused();
        await expect
          .poll(() => environmentDescription(dialog))
          .toContain("Quick Chat profile choice");
        await expect(dialog.getByTestId("quick-chat-send")).toBeEnabled();
        await assertNoDocumentHorizontalOverflow(testPage);
        await prCapture.screenshot("environment-profile-required-desktop", {
          caption: "Quick Chat requires choosing between multiple Local profiles before sending",
        });
      } finally {
        await testPage.unrouteAll({ behavior: "ignoreErrors" });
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
