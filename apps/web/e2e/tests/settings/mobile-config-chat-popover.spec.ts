import { type Locator, type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { openConfigChatFromSettings, startConfigChat } from "../../helpers/config-chat";
import { waitForReadyDraftAttachment } from "../chat/composer-attachment-scope-helpers";
import { expectTouchTarget } from "../chat/quick-chat-opening-composer-helpers";

const PNG_BASE64 =
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMB/6X3pZQAAAAASUVORK5CYII=";

async function attachPng(page: Page, attach: Locator, name: string) {
  const chooserOpen = page.waitForEvent("filechooser");
  await attach.tap();
  const chooser = await chooserOpen;
  await chooser.setFiles({
    name,
    mimeType: "image/png",
    buffer: Buffer.from(PNG_BASE64, "base64"),
  });
}

let initialConfigAgentProfileId: string | null | undefined;

test.describe("Mobile config chat popover", () => {
  test.beforeEach(async ({ apiClient, seedData }) => {
    const response = await apiClient.rawRequest(
      "GET",
      `/api/v1/quick-terminal-tabs?workspace_id=${encodeURIComponent(seedData.workspaceId)}`,
    );
    expect(response.ok).toBe(true);
    const { tabs } = (await response.json()) as { tabs: { tabId: string }[] | null };
    for (const tab of tabs ?? []) {
      const deleted = await apiClient.rawRequest(
        "DELETE",
        `/api/v1/quick-terminal-tabs/${encodeURIComponent(tab.tabId)}`,
      );
      expect(deleted.ok).toBe(true);
    }
    const { workspaces } = await apiClient.listWorkspaces();
    initialConfigAgentProfileId = workspaces.find(
      (workspace) => workspace.id === seedData.workspaceId,
    )?.default_config_agent_profile_id;
    await apiClient.updateWorkspace(seedData.workspaceId, {
      default_config_agent_profile_id: seedData.agentProfileId,
    });
  });

  test.afterEach(async ({ apiClient, seedData }) => {
    if (initialConfigAgentProfileId === undefined) return;
    const response = await apiClient.rawRequest(
      "PATCH",
      `/api/v1/workspaces/${seedData.workspaceId}`,
      { default_config_agent_profile_id: initialConfigAgentProfileId },
    );
    expect(response.ok).toBe(true);
  });

  test("attaches, previews, removes, reselects and sends from a phone configuration chat", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    const popover = await openConfigChatFromSettings(testPage);
    const { sessionId } = await startConfigChat(popover, "/e2e:simple-message");
    await expect(
      popover.getByText("simple mock response for e2e testing", { exact: false }),
    ).toBeVisible({ timeout: 30_000 });

    const attach = popover.getByTestId("chat-attachments-button");
    const submit = popover.getByTestId("submit-message-button");
    await expect(attach).toBeVisible();
    await expectTouchTarget(attach);
    await expectTouchTarget(submit);

    await attachPng(testPage, attach, "mobile-config-first.png");
    const imageChip = popover.getByText(/Image \(/);
    await expect(imageChip).toBeVisible({ timeout: 10_000 });
    await waitForReadyDraftAttachment(testPage, sessionId, "mobile-config-first.png");
    await imageChip.tap();
    const preview = testPage.getByRole("dialog", { name: /Image \(/ });
    await expect(preview.getByRole("img", { name: "Preview" })).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(preview).toBeHidden();
    await expect(popover).toHaveAttribute("data-state", "open");
    const remove = popover.getByTestId("context-chip-remove");
    await expect(remove).toHaveCount(1);
    await expectTouchTarget(remove);
    await remove.tap();
    await expect(popover.getByText(/Image \(/)).toHaveCount(0);

    await attachPng(testPage, attach, "mobile-config-send.png");
    await expect(popover.getByText(/Image \(/)).toBeVisible({ timeout: 10_000 });
    await waitForReadyDraftAttachment(testPage, sessionId, "mobile-config-send.png");
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);

    const marker = "mobile config image";
    await popover.getByTestId("chat-input-editor").fill(marker);
    await submit.tap();
    await expect(popover.getByText(marker, { exact: true })).toBeVisible({ timeout: 30_000 });
    await expect
      .poll(
        async () => {
          const { messages } = await apiClient.listSessionMessages(sessionId);
          const message = messages.find(
            (candidate) => candidate.author_type === "user" && candidate.content.includes(marker),
          );
          const attachments = message?.metadata?.attachments;
          if (!Array.isArray(attachments)) return [];
          return attachments
            .map((attachment: { name?: string } | null) => attachment?.name ?? "")
            .filter(Boolean)
            .sort();
        },
        { timeout: 20_000, message: "wait for the delivered phone attachment" },
      )
      .toEqual(["mobile-config-send.png"]);
  });

  test("keeps the floating Save above config chat and inside a short viewport", async ({
    testPage,
    apiClient,
  }) => {
    await testPage.setViewportSize({ width: 390, height: 667 });
    const initial = await apiClient.getUserSettings();
    const initialLayout = initial.settings.changes_panel_layout === "tree" ? "tree" : "flat";
    const nextLayout = initialLayout === "tree" ? "flat" : "tree";

    try {
      await testPage.goto("/settings/preferences/appearance");
      const layout = testPage.getByTestId("changes-panel-layout-select");
      await layout.tap();
      await testPage
        .getByRole("option", { name: nextLayout === "tree" ? "Tree" : "Flat list" })
        .tap();

      await testPage.getByRole("button", { name: "Configuration Chat" }).tap();
      const floatingSave = testPage.getByTestId("settings-floating-save");
      const saveButton = floatingSave.getByRole("button", { name: "Save changes" });
      const resetButton = floatingSave.getByRole("button", { name: "Reset" });
      const surface = floatingSave.getByTestId("settings-floating-save-surface");
      const configChatPopover = testPage.getByTestId("config-chat-popover");
      await expect(configChatPopover).toBeVisible();
      // The save action is portaled into the popover, whose open animation can
      // temporarily scale its descendants below the 44px touch target.
      await expect
        .poll(async () => (await saveButton.boundingBox())?.height ?? 0, {
          timeout: 10_000,
          intervals: [100, 250, 500],
        })
        .toBeGreaterThanOrEqual(44);

      const [saveBox, chatBox, surfaceBox] = await Promise.all([
        saveButton.boundingBox(),
        configChatPopover.boundingBox(),
        surface.boundingBox(),
      ]);
      expect(saveBox).not.toBeNull();
      expect(chatBox).not.toBeNull();
      expect(surfaceBox).not.toBeNull();
      expect(surfaceBox!.height).toBeLessThanOrEqual(52);
      expect(saveBox!.height).toBeGreaterThanOrEqual(44);
      const resetBox = await resetButton.boundingBox();
      expect(resetBox).not.toBeNull();
      expect(resetBox!.height).toBeGreaterThanOrEqual(44);
      expect(saveBox!.y).toBeGreaterThanOrEqual(0);
      expect(saveBox!.y + saveBox!.height).toBeLessThanOrEqual(chatBox!.y);
      expect(surfaceBox!.y).toBeGreaterThanOrEqual(-1);
      expect(surfaceBox!.y + surfaceBox!.height).toBeLessThanOrEqual(chatBox!.y);
      expect(saveBox!.x + saveBox!.width).toBeLessThanOrEqual(390);
      expect(surfaceBox!.x).toBeGreaterThanOrEqual(0);
      expect(surfaceBox!.x + surfaceBox!.width).toBeLessThanOrEqual(390);
      expect(
        Math.abs(surfaceBox!.x + surfaceBox!.width / 2 - (chatBox!.x + chatBox!.width / 2)),
      ).toBeLessThanOrEqual(2);
      expect(
        await testPage.evaluate(() => document.documentElement.scrollWidth > window.innerWidth),
      ).toBe(false);

      await saveButton.tap();
      await expect(testPage.getByTestId("settings-floating-save")).not.toBeVisible();
      await expect(configChatPopover).toBeVisible();
    } finally {
      await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
        changes_panel_layout: initialLayout,
      });
    }
  });
});
