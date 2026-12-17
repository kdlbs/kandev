import fs from "node:fs";
import path from "node:path";
import { type Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import {
  openConfigChatFromSettings,
  openConfigChatPopover,
  startConfigChat,
} from "../../helpers/config-chat";
import { expectElementsNotToIntersect } from "../../helpers/layout-assertions";
import {
  expectUploadScope,
  pastePng,
  waitForReadyDraftAttachment,
} from "../chat/composer-attachment-scope-helpers";

// The ACP session id is not exposed to the browser, so materialized files are
// found by name beneath any session's `.kandev/attachments/` directory.
function findMaterializedAttachment(root: string, name: string): string | null {
  const pending: string[] = [root];
  while (pending.length > 0) {
    const directory = pending.pop();
    if (!directory) continue;
    let entries: fs.Dirent[];
    try {
      entries = fs.readdirSync(directory, { withFileTypes: true });
    } catch {
      continue;
    }
    for (const entry of entries) {
      const fullPath = path.join(directory, entry.name);
      if (entry.isDirectory()) {
        if (entry.name !== "node_modules" && entry.name !== ".git") pending.push(fullPath);
      } else if (entry.isFile() && entry.name === name && fullPath.includes(`${path.sep}.kandev`)) {
        return fullPath;
      }
    }
  }
  return null;
}

async function dropFile(target: Locator, name: string, text: string): Promise<void> {
  await target.evaluate(
    (element, payload) => {
      const transfer = new DataTransfer();
      transfer.items.add(new File([payload.text], payload.name, { type: "text/plain" }));
      element.dispatchEvent(
        new DragEvent("drop", { bubbles: true, cancelable: true, dataTransfer: transfer }),
      );
    },
    { name, text },
  );
}

async function sendMessage(dialog: Locator, text: string) {
  const editor = dialog.getByTestId("chat-input-editor");
  const modifier = process.platform === "darwin" ? "Meta" : "Control";
  await expect(editor).toHaveAttribute("contenteditable", "true", { timeout: 30_000 });
  await editor.fill(text);
  await editor.press(`${modifier}+Enter`);
}

let initialConfigAgentProfileId: string | null | undefined;

test.describe("Configuration Chat", () => {
  test.afterEach(async ({ apiClient, seedData }) => {
    if (initialConfigAgentProfileId === undefined) return;
    const response = await apiClient.rawRequest(
      "PATCH",
      `/api/v1/workspaces/${seedData.workspaceId}`,
      { default_config_agent_profile_id: initialConfigAgentProfileId },
    );
    expect(response.ok).toBe(true);
  });
  test.afterEach(async ({ backend }, testInfo) => {
    if (testInfo.status === testInfo.expectedStatus) return;
    await testInfo.attach("config-chat-backend.log", {
      path: backend.logPath,
      contentType: "text/plain",
    });
  });
  test.beforeEach(async ({ apiClient, seedData }) => {
    // A saved terminal from another spec keeps Quick Chat open after this
    // test deletes its last configuration chat. Own an empty terminal fixture.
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

  test("keeps the floating Save action clear of the closed and open config chat", async ({
    testPage,
    apiClient,
  }) => {
    const initial = await apiClient.getUserSettings();
    const initialLayout = initial.settings.changes_panel_layout === "tree" ? "tree" : "flat";
    const nextLayout = initialLayout === "tree" ? "flat" : "tree";
    expect(initial.settings.app_status_bar_enabled).toBe(false);

    try {
      await testPage.goto("/settings/preferences/appearance");
      await expect(testPage.getByTestId("app-status-bar")).toHaveCount(0);
      await expect
        .poll(() =>
          testPage.evaluate(() =>
            getComputedStyle(document.documentElement).getPropertyValue("--app-status-bar-height"),
          ),
        )
        .toBe("0px");
      const layout = testPage.getByTestId("changes-panel-layout-select");
      await layout.click();
      await testPage
        .getByRole("option", { name: nextLayout === "tree" ? "Tree" : "Flat list" })
        .click();

      const floatingSave = testPage.getByTestId("settings-floating-save");
      const saveButton = floatingSave.getByRole("button", { name: "Save changes" });
      const resetButton = floatingSave.getByRole("button", { name: "Reset" });
      const surface = floatingSave.getByTestId("settings-floating-save-surface");
      const contentArea = testPage.getByTestId("settings-scroll-container");
      const configChatButton = testPage.getByRole("button", { name: "Configuration Chat" });
      const [closedSurfaceBox, contentBox, configChatBox, resetBox, saveBox] = await Promise.all([
        surface.boundingBox(),
        contentArea.boundingBox(),
        configChatButton.boundingBox(),
        resetButton.boundingBox(),
        saveButton.boundingBox(),
      ]);
      expect(closedSurfaceBox).not.toBeNull();
      expect(contentBox).not.toBeNull();
      expect(configChatBox).not.toBeNull();
      expect(resetBox).not.toBeNull();
      expect(saveBox).not.toBeNull();
      expect(closedSurfaceBox!.height).toBeLessThanOrEqual(40);
      expect(resetBox!.height).toBeLessThanOrEqual(32);
      expect(saveBox!.height).toBeLessThanOrEqual(32);
      expect(
        Math.abs(
          closedSurfaceBox!.x +
            closedSurfaceBox!.width / 2 -
            (contentBox!.x + contentBox!.width / 2),
        ),
      ).toBeLessThanOrEqual(2);
      expect(closedSurfaceBox!.height - saveBox!.height).toBeGreaterThanOrEqual(6);
      expect(
        Math.abs(
          closedSurfaceBox!.y +
            closedSurfaceBox!.height / 2 -
            (configChatBox!.y + configChatBox!.height / 2),
        ),
      ).toBeLessThanOrEqual(2);
      await expect(saveButton).toHaveClass(/bg-success/);
      await expect(floatingSave).not.toHaveClass(/bg-success/);
      await expectElementsNotToIntersect(saveButton, configChatButton);

      await configChatButton.click();
      const configChatPopover = testPage.getByTestId("config-chat-popover");
      await expect(configChatPopover).toBeVisible();
      await expectElementAbove(saveButton, configChatPopover);
      await expectElementAbove(surface, configChatPopover);
      const [surfaceBox, popoverBox] = await Promise.all([
        surface.boundingBox(),
        configChatPopover.boundingBox(),
      ]);
      expect(surfaceBox).not.toBeNull();
      expect(popoverBox).not.toBeNull();
      expect(surfaceBox!.height).toBeLessThanOrEqual(48);
      expect(
        Math.abs(surfaceBox!.x + surfaceBox!.width / 2 - (popoverBox!.x + popoverBox!.width / 2)),
      ).toBeLessThanOrEqual(2);
      const leftParentGap = surfaceBox!.x - popoverBox!.x;
      const rightParentGap =
        popoverBox!.x + popoverBox!.width - (surfaceBox!.x + surfaceBox!.width);
      expect(leftParentGap).toBeGreaterThanOrEqual(8);
      expect(rightParentGap).toBeGreaterThanOrEqual(8);
      expect(Math.abs(leftParentGap - rightParentGap)).toBeLessThanOrEqual(2);
    } finally {
      await apiClient.rawRequest("PATCH", "/api/v1/user/settings", {
        changes_panel_layout: initialLayout,
      });
    }
  });

  test("keeps the floating launcher visible and operable while open", async ({ testPage }) => {
    const popover = await openConfigChatFromSettings(testPage);
    const launcher = testPage.getByRole("button", { name: "Configuration Chat", exact: true });

    await expect(launcher).toBeVisible();
    await expect(launcher).toBeEnabled();
    await expect(launcher).not.toHaveAttribute("aria-hidden", "true");
    await expect(launcher).not.toHaveAttribute("tabindex", "-1");

    await launcher.click();
    await expect(popover).not.toBeVisible();
  });

  test("starts floating, expands the same session, restores, and continues", async ({
    testPage,
  }) => {
    await testPage.setViewportSize({ width: 900, height: 520 });
    const popover = await openConfigChatFromSettings(testPage);
    const viewport = testPage.viewportSize();
    const box = await popover.boundingBox();
    expect(box).not.toBeNull();
    expect(viewport).not.toBeNull();
    expect(box!.width).toBeLessThan(viewport!.width * 0.7);
    const setup = popover.getByTestId("config-chat-setup");
    const input = setup.getByPlaceholder("Ask anything about your configuration...");
    const scrollRegion = setup.getByTestId("config-chat-guidance");
    await expect.poll(() => scrollRegion.evaluate((element) => element.scrollTop)).toBe(0);
    await expect(setup.getByRole("heading", { name: "Configuration Chat" })).toHaveCount(0);
    await expect(setup.getByRole("button", { name: "Cancel" })).toHaveCount(0);
    await expect(setup.locator("footer")).toHaveCount(0);
    const inputBox = await input.boundingBox();
    expect(inputBox).not.toBeNull();
    await expect(setup.getByRole("button", { name: "Start configuration chat" })).toBeInViewport({
      ratio: 1,
    });

    await startConfigChat(popover, "/e2e:simple-message");
    await expect(popover.getByTestId("quick-chat-tab")).toHaveCount(0);
    await expect(popover.getByRole("button", { name: "Start new configuration chat" })).toHaveCount(
      0,
    );
    await expect(
      popover.getByText("simple mock response for e2e testing", { exact: false }),
    ).toBeVisible({ timeout: 30_000 });
    await popover.getByRole("button", { name: "Open in Quick Chat" }).click();
    const dialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    await expect(dialog).toBeVisible({ timeout: 10_000 });
    await expect(
      dialog.getByText("simple mock response for e2e testing", { exact: false }),
    ).toBeVisible();

    await testPage.reload();
    await testPage.waitForLoadState("networkidle");
    const restored = await openConfigChatPopover(testPage);
    await expect(restored.getByTestId("chat-input-editor")).toBeVisible({ timeout: 10_000 });
    await expect(
      restored.getByText("simple mock response for e2e testing", { exact: false }),
    ).toBeVisible({ timeout: 20_000 });

    await sendMessage(restored, 'e2e:message("continued config response")');
    await expect(restored.getByText("continued config response", { exact: true })).toBeVisible({
      timeout: 30_000,
    });
  });

  test("opens the file chooser and delivers attachments from an active configuration chat", async ({
    testPage,
    apiClient,
    backend,
    seedData,
  }) => {
    test.setTimeout(120_000);
    await testPage.addInitScript(() => {
      const originalFetch = window.fetch;
      window.fetch = (input, init) => {
        const url = input instanceof Request ? input.url : String(input);
        if (url.includes("/api/v1/attachments") && init?.body instanceof FormData) {
          window.sessionStorage.setItem(
            "e2e.attachment-upload-workspace-id",
            String(init.body.get("workspace_id") ?? ""),
          );
        }
        return originalFetch(input, init);
      };
    });

    const popover = await openConfigChatFromSettings(testPage);
    const { sessionId } = await startConfigChat(popover, "/e2e:simple-message");
    await expect(
      popover.getByText("simple mock response for e2e testing", { exact: false }),
    ).toBeVisible({ timeout: 30_000 });
    const editor = popover.getByTestId("chat-input-editor");
    await expect(editor).toHaveAttribute("contenteditable", "true", { timeout: 30_000 });

    let uploads = 0;
    testPage.on("response", (response) => {
      if (
        response.request().method() === "POST" &&
        response.url().includes("/api/v1/attachments") &&
        response.ok()
      ) {
        uploads += 1;
      }
    });

    const attach = popover.getByTestId("chat-attachments-button");
    await expect(attach).toBeVisible();
    const chooserOpen = testPage.waitForEvent("filechooser");
    await attach.click();
    const chooser = await chooserOpen;
    await chooser.setFiles({
      name: "config-picker.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("picker bytes"),
    });
    await expect(popover.getByText("config-picker.txt", { exact: true })).toBeVisible({
      timeout: 10_000,
    });

    await pastePng(testPage, editor, "config-paste.png");
    await expect(popover.getByText(/Image \(/)).toBeVisible({ timeout: 10_000 });

    const dropped = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        response.url().includes("/api/v1/attachments") &&
        response.ok(),
    );
    await dropFile(popover.getByTestId("chat-input-editor-shell"), "config-drop.txt", "drop bytes");
    await dropped;
    await expect(popover.getByText("config-drop.txt", { exact: true })).toBeVisible({
      timeout: 10_000,
    });

    await waitForReadyDraftAttachment(testPage, sessionId, "config-picker.txt");
    await waitForReadyDraftAttachment(testPage, sessionId, "config-paste.png");
    await waitForReadyDraftAttachment(testPage, sessionId, "config-drop.txt");
    await expectUploadScope(testPage, seedData.workspaceId);
    expect(uploads, "one upload per selected file").toBe(3);

    const submit = popover.getByTestId("submit-message-button");
    const [attachBox, submitBox] = await Promise.all([attach.boundingBox(), submit.boundingBox()]);
    expect(attachBox).not.toBeNull();
    expect(submitBox).not.toBeNull();
    expect(attachBox!.x + attachBox!.width).toBeLessThanOrEqual(submitBox!.x);
    expect(
      Math.abs(attachBox!.y + attachBox!.height / 2 - (submitBox!.y + submitBox!.height / 2)),
    ).toBeLessThanOrEqual(1);
    expect(
      await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);

    const marker = "config attachments delivered";
    await sendMessage(popover, marker);
    await expect(popover.getByText(marker, { exact: true })).toBeVisible({ timeout: 30_000 });

    type PersistedAttachment = { name?: string; attachment_id?: string };
    const persistedNames = ["config-drop.txt", "config-paste.png", "config-picker.txt"];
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
            .map((attachment: PersistedAttachment | null) => attachment?.name ?? "")
            .filter(Boolean)
            .sort();
        },
        { timeout: 20_000, message: "wait for the delivered attachment descriptors" },
      )
      .toEqual(persistedNames);
    const { messages } = await apiClient.listSessionMessages(sessionId);
    const delivered = messages.find(
      (candidate) => candidate.author_type === "user" && candidate.content.includes(marker),
    );
    const attachments = (delivered?.metadata?.attachments ?? []) as PersistedAttachment[];
    expect(attachments.every((attachment) => Boolean(attachment.attachment_id))).toBe(true);

    for (const [name, body] of [
      ["config-picker.txt", "picker bytes"],
      ["config-drop.txt", "drop bytes"],
    ] as const) {
      await expect
        .poll(() => findMaterializedAttachment(backend.tmpDir, name) !== null, {
          timeout: 30_000,
          message: `wait for ${name} to reach the agent workspace`,
        })
        .toBe(true);
      const materialized = findMaterializedAttachment(backend.tmpDir, name);
      if (materialized === null) throw new Error(`${name} disappeared after materialization`);
      expect(fs.readFileSync(materialized, "utf8")).toBe(body);
    }
    await expect
      .poll(() => findMaterializedAttachment(backend.tmpDir, "config-paste.png") !== null, {
        timeout: 30_000,
        message: "wait for the pasted image to reach the agent workspace",
      })
      .toBe(true);
  });

  test("holds send during an upload, retries a failure, and restores text-only sending", async ({
    testPage,
  }) => {
    test.setTimeout(120_000);
    const popover = await openConfigChatFromSettings(testPage);
    await startConfigChat(popover, "/e2e:simple-message");
    await expect(
      popover.getByText("simple mock response for e2e testing", { exact: false }),
    ).toBeVisible({ timeout: 30_000 });
    const editor = popover.getByTestId("chat-input-editor");
    const submit = popover.getByTestId("submit-message-button");

    let attempts = 0;
    let releaseFirstUpload: (() => void) | undefined;
    const firstUploadHeld = new Promise<void>((resolve) => {
      releaseFirstUpload = resolve;
    });
    await testPage.route("**/api/v1/attachments", async (route) => {
      if (route.request().method() !== "POST") {
        await route.continue();
        return;
      }
      attempts += 1;
      if (attempts === 1) {
        await firstUploadHeld;
        await route.fulfill({
          status: 500,
          contentType: "application/json",
          body: JSON.stringify({ error: "Temporary upload error" }),
        });
        return;
      }
      await route.continue();
    });

    const attach = popover.getByTestId("chat-attachments-button");
    const chooserOpen = testPage.waitForEvent("filechooser");
    await attach.click();
    const chooser = await chooserOpen;
    await chooser.setFiles({
      name: "config-retry.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("retry bytes"),
    });
    await expect(popover.getByText("config-retry.txt", { exact: true })).toBeVisible({
      timeout: 10_000,
    });
    await expect.poll(() => attempts).toBe(1);

    await editor.fill("pending upload blocks this send");
    await expect(submit).toBeDisabled();
    releaseFirstUpload?.();

    await popover.getByRole("button", { name: "config-retry.txt", exact: true }).hover();
    const retry = testPage.getByTestId("attachment-upload-retry");
    await expect(retry).toBeVisible({ timeout: 10_000 });
    await expect(submit).toBeDisabled();
    await retry.click();
    await expect.poll(() => attempts).toBe(2);
    await expect(retry).toHaveCount(0);
    await expect(submit).toBeEnabled();

    await popover.getByTestId("context-chip-remove").click();
    await expect(popover.getByText("config-retry.txt", { exact: true })).toHaveCount(0);
    await expect(submit).toBeEnabled();
  });

  test("deletes an expanded configuration chat and returns to setup", async ({ testPage }) => {
    const popover = await openConfigChatFromSettings(testPage);
    await startConfigChat(popover, "/e2e:simple-message");
    await expect(
      popover.getByText("simple mock response for e2e testing", { exact: false }),
    ).toBeVisible({ timeout: 30_000 });

    await popover.getByRole("button", { name: "Open in Quick Chat" }).click();
    const restoredDialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    await expect(restoredDialog).toBeVisible({ timeout: 10_000 });
    await expect(restoredDialog.getByTestId("quick-chat-tab")).toHaveCount(1);
    await restoredDialog
      .getByTestId("quick-chat-tab")
      .getByRole("button", { name: /^Close / })
      .click();
    const deleteDialog = testPage.getByRole("alertdialog");
    await expect(deleteDialog).toContainText("Delete Quick Chat?");
    const deleteResponse = testPage.waitForResponse(
      (response) => response.request().method() === "DELETE" && response.ok(),
    );
    await deleteDialog.getByRole("button", { name: "Delete" }).click();
    await deleteResponse;
    await expect(restoredDialog).not.toBeVisible();

    await testPage.reload();
    await testPage.waitForLoadState("networkidle");
    const freshPopover = await openConfigChatPopover(testPage);
    await expect(freshPopover.getByTestId("config-chat-setup")).toBeVisible({ timeout: 10_000 });
  });

  test("opens the same typed setup from the command palette", async ({ testPage }) => {
    await testPage.goto("/");
    await expect(testPage.getByTestId("kanban-board")).toBeVisible({ timeout: 15_000 });
    const modifier = process.platform === "darwin" ? "Meta" : "Control";
    await testPage.keyboard.press(`${modifier}+k`);
    const palette = testPage.getByRole("dialog", { name: "Command Palette" });
    await expect(palette).toBeVisible({ timeout: 5_000 });
    await palette.locator("input").fill("Configuration Chat");
    await palette.getByText("Configuration Chat", { exact: true }).click();

    const dialog = testPage.getByRole("dialog", { name: "Quick Chat" });
    const setup = dialog.getByTestId("quick-chat-setup");
    await expect(setup).toBeVisible({ timeout: 10_000 });
    await expect(setup.getByRole("switch", { name: "Configuration chat" })).toBeChecked();
  });

  test("keeps conversation context visible around an inline clarification", async ({
    testPage,
  }) => {
    const popover = await openConfigChatFromSettings(testPage);
    await startConfigChat(popover, 'e2e:message("context before clarification")');
    const messageList = popover.locator(".chat-message-list");
    await expect(
      messageList.getByText("context before clarification", { exact: true }),
    ).toBeVisible({
      timeout: 30_000,
    });

    await sendMessage(popover, "/ask-single");
    const clarification = popover.getByTestId("clarification-overlay-container");
    await expect(clarification).toContainText("Which database", { timeout: 30_000 });
    const historyBox = await messageList.boundingBox();
    expect(historyBox).not.toBeNull();
    expect(historyBox!.height).toBeGreaterThan(40);
    await expect(
      messageList.getByText("context before clarification", { exact: true }),
    ).toBeVisible();

    await popover.getByRole("button", { name: "Collapse clarification" }).click();
    await expect(clarification.getByText("Which database", { exact: false })).not.toBeVisible();
    await popover.getByRole("button", { name: "Expand clarification" }).click();
    await expect(clarification.getByText("Which database", { exact: false })).toBeVisible();
    await clarification.getByText("PostgreSQL", { exact: true }).click();
    await clarification.getByRole("button", { name: "Send answer" }).click();
    await expect(clarification).not.toBeVisible({ timeout: 30_000 });
  });
});

async function expectElementAbove(
  upper: import("@playwright/test").Locator,
  lower: import("@playwright/test").Locator,
) {
  const [upperBox, lowerBox] = await Promise.all([upper.boundingBox(), lower.boundingBox()]);
  expect(upperBox).not.toBeNull();
  expect(lowerBox).not.toBeNull();
  expect(upperBox!.y + upperBox!.height).toBeLessThanOrEqual(lowerBox!.y);
}
