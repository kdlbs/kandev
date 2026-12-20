import fs from "node:fs";
import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import {
  addQuickChatFolder,
  openQuickChatSetup,
  selectAgentIfNeeded,
  startQuickChatFromSetup,
  addQuickChatRepository,
} from "./quick-chat-helpers";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

export function registerQuickChatSetupMemoryScenario() {
  test("restores the last successful Quick Chat setup in a new tab", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    test.setTimeout(150_000);
    const isPhone = testInfo.project.name === "mobile-chrome";
    await testPage.setViewportSize(
      isPhone ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    );
    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage);
    const selectedAgent = (await dialog.getByTestId("agent-profile-selector").innerText()).trim();

    await addQuickChatRepository(dialog, testPage, seedData.repositoryId, isPhone);
    await expect(dialog.getByTestId("branch-chip-trigger")).toContainText("main", {
      timeout: 15_000,
    });

    const firstRepository = dialog.getByTestId("repo-chip").first();
    const repositoryId = await firstRepository.getAttribute("data-repository-id");
    expect(repositoryId).toBe(seedData.repositoryId);
    await assertNoDocumentHorizontalOverflow(testPage);
    await prCapture.screenshot(
      isPhone ? "quick-chat-memory-before-phone" : "quick-chat-memory-before",
      {
        caption: "Quick Chat setup before saving the successful selection",
      },
    );

    const startRequest = testPage.waitForRequest(
      (request) =>
        request.method() === "POST" && new URL(request.url()).pathname.endsWith("/quick-chat"),
    );
    await startQuickChatFromSetup(dialog, testPage, "Remember this setup");
    const requestPayload = (await startRequest).postDataJSON() as {
      agent_profile_id: string;
      repositories: Array<{ repository_id: string; base_branch: string }>;
    };
    await expect(dialog.getByTestId("quick-chat-setup")).not.toBeVisible({ timeout: 30_000 });
    await expect
      .poll(async () => {
        const { settings } = await apiClient.getUserSettings();
        const lastUsed = settings.quick_chat_last_used_by_workspace?.[seedData.workspaceId];
        return (
          lastUsed?.agent_profile_id === requestPayload.agent_profile_id &&
          lastUsed.workspace_sources?.[0]?.repository_id === seedData.repositoryId
        );
      })
      .toBe(true);

    const secondTab = await testPage.context().newPage();
    try {
      await secondTab.setViewportSize(
        isPhone ? { width: 390, height: 844 } : { width: 1440, height: 900 },
      );
      const restoredDialog = await openQuickChatSetup(secondTab);
      await expect
        .poll(async () => {
          const text = await restoredDialog.getByTestId("agent-profile-selector").textContent();
          return text?.replace(/\s+/g, "") ?? "";
        })
        .toBe(selectedAgent.replace(/\s+/g, ""));
      await expect(restoredDialog.getByTestId("repo-chip")).toHaveAttribute(
        "data-repository-id",
        seedData.repositoryId,
      );
      await expect(restoredDialog.getByTestId("branch-chip-trigger")).toContainText("main");
      await expect(restoredDialog.getByTestId("quick-chat-remembered-setup-notice")).toHaveCount(0);
      await assertNoDocumentHorizontalOverflow(secondTab);
      await prCapture.screenshot(
        isPhone ? "quick-chat-memory-restored-phone" : "quick-chat-memory-restored",
        {
          caption: "Quick Chat setup restored from backend user settings in a new tab",
          page: secondTab,
        },
      );
      await testInfo.attach(isPhone ? "quick-chat-memory-phone" : "quick-chat-memory-desktop", {
        body: await secondTab.screenshot(),
        contentType: "image/png",
      });

      if (!isPhone) {
        const staleTab = await testPage.context().newPage();
        try {
          await staleTab.addInitScript((workspaceId) => {
            type QuickChatSetup = {
              agentProfileId: string | null;
              executorId: string | null;
              executorProfileId: string | null;
              workspaceSources: Array<{ kind: string; repository_id?: string }>;
            };
            type BootPayload = {
              initialState?: {
                userSettings?: {
                  quickChatLastUsedByWorkspace?: Record<string, QuickChatSetup>;
                };
              };
            };
            const bootWindow = window as Window & {
              __KANDEV_BOOT_PAYLOAD__?: BootPayload;
              __QUICK_CHAT_STALE_SETTINGS_INJECTED__?: boolean;
            };
            let payload = bootWindow.__KANDEV_BOOT_PAYLOAD__;
            Object.defineProperty(bootWindow, "__KANDEV_BOOT_PAYLOAD__", {
              configurable: true,
              get: () => payload,
              set: (next: BootPayload | undefined) => {
                const remembered =
                  next?.initialState?.userSettings?.quickChatLastUsedByWorkspace?.[workspaceId];
                const rememberedSource = remembered?.workspaceSources[0];
                if (remembered && rememberedSource) {
                  remembered.executorProfileId = "deleted-quick-chat-profile";
                  remembered.workspaceSources = [
                    {
                      ...rememberedSource,
                      kind: "repository",
                      repository_id: "deleted-quick-chat-repository",
                    },
                  ];
                  bootWindow.__QUICK_CHAT_STALE_SETTINGS_INJECTED__ = true;
                }
                payload = next;
              },
            });
          }, seedData.workspaceId);
          await staleTab.setViewportSize({ width: 1440, height: 900 });
          const staleDialog = await openQuickChatSetup(staleTab);
          expect(
            await staleTab.evaluate(
              () =>
                (
                  window as Window & {
                    __QUICK_CHAT_STALE_SETTINGS_INJECTED__?: boolean;
                  }
                ).__QUICK_CHAT_STALE_SETTINGS_INJECTED__,
            ),
          ).toBe(true);
          await expect(staleDialog.getByTestId("quick-chat-remembered-setup-notice")).toBeVisible();
          await expect(staleDialog.getByTestId("quick-chat-source-validation")).toHaveCount(0);
          await expect(staleDialog.getByTestId("repo-chip")).toHaveAttribute(
            "data-repository-id",
            "deleted-quick-chat-repository",
          );
          await expect(staleDialog.getByTestId("remove-repo-chip")).toBeEnabled();
          await expect(staleDialog.getByTestId("quick-chat-send")).toBeDisabled();
          await prCapture.screenshot("quick-chat-memory-stale-fallback-desktop", {
            caption:
              "Quick Chat warns about stale remembered setup and blocks sending until it is fixed",
            page: staleTab,
          });
        } finally {
          await staleTab.close();
        }
      }
    } finally {
      await secondTab.close();
    }
  });

  test("keeps a removed remembered folder visible and blocks sending", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }, testInfo) => {
    test.setTimeout(150_000);
    const isPhone = testInfo.project.name === "mobile-chrome";
    await testPage.setViewportSize(
      isPhone ? { width: 390, height: 844 } : { width: 1440, height: 900 },
    );
    const folderPath = path.join(backend.tmpDir, `quick-chat-remembered-folder-${Date.now()}`);
    fs.mkdirSync(folderPath, { recursive: true });

    try {
      const dialog = await openQuickChatSetup(testPage);
      await selectAgentIfNeeded(dialog, testPage);
      await addQuickChatFolder(dialog, testPage, folderPath, isPhone);
      await expect(dialog.getByTestId("workspace-folder-selection")).toContainText(
        path.basename(folderPath),
      );

      await startQuickChatFromSetup(dialog, testPage, "Remember this folder source");
      await expect
        .poll(async () => {
          const { settings } = await apiClient.getUserSettings();
          return settings.quick_chat_last_used_by_workspace?.[seedData.workspaceId]
            ?.workspace_sources?.[0]?.local_path;
        })
        .toBe(folderPath);

      fs.rmSync(folderPath, { recursive: true, force: true });
      const rememberedSetupPage = await testPage.context().newPage();
      try {
        await rememberedSetupPage.setViewportSize(
          isPhone ? { width: 390, height: 844 } : { width: 1440, height: 900 },
        );
        const missingFolderCheck = rememberedSetupPage.waitForResponse((response) => {
          const url = new URL(response.url());
          return (
            url.pathname === "/api/v1/fs/list-dir" && url.searchParams.get("path") === folderPath
          );
        });
        const rememberedDialog = await openQuickChatSetup(rememberedSetupPage);
        expect((await missingFolderCheck).ok()).toBe(false);
        const setup = rememberedDialog.getByTestId("quick-chat-setup");
        await expect(setup.getByTestId("quick-chat-remembered-setup-notice")).toBeVisible();
        const folderChip = setup.getByTestId("workspace-folder-selection");
        await expect(folderChip).toContainText(path.basename(folderPath));
        await expect(folderChip).toHaveAttribute("data-invalid", "true");
        const removeFolder = setup.getByTestId("remove-workspace-folder");
        await expect(removeFolder).toBeEnabled();
        await expect(setup).not.toContainText(folderPath);
        await expect(setup).not.toContainText("lstat");

        await setup.getByTestId("task-description-input").fill("Use the remembered folder");
        await expect(setup.getByTestId("quick-chat-send")).toBeDisabled();
        await assertNoDocumentHorizontalOverflow(rememberedSetupPage);
        await prCapture.screenshot(
          isPhone
            ? "quick-chat-memory-stale-folder-phone"
            : "quick-chat-memory-stale-folder-desktop",
          {
            caption: isPhone
              ? "A missing remembered folder stays visible with an error and remove action on phone"
              : "A missing remembered folder stays visible with an error and remove action on desktop",
            page: rememberedSetupPage,
          },
        );
        if (isPhone) await removeFolder.tap();
        else await removeFolder.click();
        await expect(folderChip).toHaveCount(0);
        await expect(setup.getByTestId("quick-chat-send")).toBeEnabled();
      } finally {
        await rememberedSetupPage.close();
      }
    } finally {
      fs.rmSync(folderPath, { recursive: true, force: true });
    }
  });
}
