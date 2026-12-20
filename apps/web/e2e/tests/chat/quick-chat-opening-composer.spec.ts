import fs from "node:fs";
import path from "node:path";
import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import {
  addQuickChatRepository,
  openQuickChatSetup,
  selectAgentIfNeeded,
} from "./quick-chat-helpers";
import { expectPromptKeepsFocusAfterOutsideDismissal } from "../../helpers/popover-prompt-dismissal";
import {
  completeQuickChatOpening,
  expectContextRowSpacing,
  expectMixedContextRow,
  expectNoHorizontalOverflow,
  openFailedQuickChatOpeningMessage,
  expectTouchTarget,
} from "./quick-chat-opening-composer-helpers";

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

async function expectNarrowQuickChatToolbar(
  page: import("@playwright/test").Page,
  dialog: Locator,
  addRepo: Locator,
  capture: (name: string, options: { caption: string }) => Promise<void>,
) {
  await page.setViewportSize({ width: 767, height: 850 });
  const narrowAgent = dialog.getByTestId("agent-profile-selector");
  const narrowAttach = dialog.getByRole("button", { name: "Attach files" });
  await expect
    .poll(async () => (await narrowAttach.boundingBox())?.width ?? 0)
    .toBeGreaterThanOrEqual(44);
  await expectTouchTarget(narrowAttach);
  await expectTouchTarget(dialog.getByTestId("quick-chat-send"));
  await expect(narrowAgent).toBeVisible();
  const narrowBox = await narrowAgent.boundingBox();
  expect(narrowBox?.height).toBeGreaterThanOrEqual(44);

  await page.setViewportSize({ width: 768, height: 850 });
  await expect.poll(async () => (await narrowAgent.boundingBox())?.height ?? 0).toBeLessThan(44);

  await page.setViewportSize({ width: 320, height: 850 });
  const narrowFinePointerControls = [
    addRepo,
    narrowAttach,
    dialog.getByTestId("quick-chat-configuration-action"),
    narrowAgent,
    dialog.getByTestId("quick-chat-send"),
  ];
  for (const control of narrowFinePointerControls) {
    await expectTouchTarget(control);
  }
  const narrowFinePointerBoxes = await Promise.all(
    narrowFinePointerControls.map((control) => control.boundingBox()),
  );
  if (narrowFinePointerBoxes.some((box) => !box)) {
    throw new Error("narrow fine-pointer toolbar bounds missing");
  }
  const narrowSettled = narrowFinePointerBoxes as NonNullable<
    (typeof narrowFinePointerBoxes)[number]
  >[];
  for (const [index, box] of narrowSettled.entries()) {
    expect(
      Math.abs(box.y + box.height / 2 - narrowSettled[0].y - narrowSettled[0].height / 2),
    ).toBeLessThanOrEqual(1);
    if (index > 0) {
      const previous = narrowSettled[index - 1];
      expect(previous.x + previous.width).toBeLessThanOrEqual(box.x + 0.5);
    }
  }
  await expectNoHorizontalOverflow(page);
  await page.mouse.move(0, 0);
  const prompt = dialog.getByTestId("task-description-input");
  await prompt.fill("Check narrow toolbar targets");
  for (const [index, control] of narrowFinePointerControls.entries()) {
    const box = await control.boundingBox();
    if (!box) throw new Error("narrow fine-pointer hit target bounds missing");
    const hit = await control.evaluate(
      (element, point) => {
        const target = document.elementFromPoint(point.x, point.y);
        return Boolean(target && element.contains(target));
      },
      { x: box.x + box.width / 2, y: box.y + box.height / 2 },
    );
    expect(hit, `control ${index} hit target at 320px`).toBe(true);
  }
  await prompt.fill("");
  await capture("narrow-fine-pointer-toolbar", {
    caption: "At a 320px fine-pointer viewport, Quick Chat keeps every toolbar control on one row",
  });
  await addRepo.click();
  const narrowSourceMenu = page.getByTestId("workspace-source-menu");
  await expect(narrowSourceMenu).toBeVisible();
  await expectNoHorizontalOverflow(page);
  await page.keyboard.press("Escape");
  await expect(narrowSourceMenu).toBeHidden();
  await expect(addRepo).toBeFocused();
}

test.describe("Quick Chat opening composer", () => {
  test("restores an unadmitted opening message through Edit", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }, testInfo) => {
    test.setTimeout(120_000);
    await testPage.setViewportSize({ width: 1440, height: 900 });
    const prompt = "Restore this opening request after admission fails.";
    const { dialog, taskId, sessionId } = await openFailedQuickChatOpeningMessage(
      testPage,
      apiClient,
      seedData,
      "Quick Chat failed opening message desktop",
      prompt,
    );
    const pending = dialog.getByTestId("pending-opening-message");
    await expect(pending).toContainText(prompt);
    await expect(pending.getByRole("status")).toHaveText("The opening message wasn't delivered.");
    const sessionCount = (await apiClient.listTaskSessions(taskId)).total;
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.filter((message) => message.author_type === "user").length;
      })
      .toBe(0);
    await prCapture.screenshot("opening-message-failed-edit-desktop", {
      caption: "A failed opening request stays visible with an Edit action",
    });

    await pending.getByRole("button", { name: "Edit" }).click();
    const composer = dialog.locator(".tiptap.ProseMirror:visible").last();
    await expect(composer).toBeEditable();
    await expect(composer).toHaveText(prompt);
    await expect(
      dialog.getByRole("button", { name: "Start fresh session", exact: true }),
    ).toBeVisible();
    await expect(dialog.getByTestId("submit-message-button")).toBeDisabled();
    await expect(dialog.getByTestId("pending-opening-message")).toHaveCount(0);
    await expect
      .poll(async () => (await apiClient.listTaskSessions(taskId)).total)
      .toBe(sessionCount);
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(sessionId);
        return messages.filter((message) => message.author_type === "user").length;
      })
      .toBe(0);
    await prCapture.screenshot("failed-edit-restored-composer-desktop", {
      caption: "Editing a failed opening request restores its text without resubmitting it",
    });
    await testInfo.attach("failed-edit-restored-composer-desktop", {
      body: await testPage.screenshot(),
      contentType: "image/png",
    });
  });

  test("starts the opening prompt from the centered desktop composer", async ({
    testPage,
    apiClient,
    backend,
    seedData,
    prCapture,
  }, testInfo) => {
    await testPage.setViewportSize({ width: 1440, height: 900 });
    await testPage.goto("/");
    await testPage.waitForLoadState("networkidle");
    const dialog = await openQuickChatSetup(testPage, false);
    const setup = dialog.getByTestId("quick-chat-setup");
    const scrollRegion = dialog.getByTestId("quick-chat-setup-scroll");
    const editor = dialog.getByTestId("task-description-input");
    const composer = editor.locator("xpath=..");

    await expect(editor).toBeFocused();
    await expect(dialog.getByTestId("composer-context-row")).toBeHidden();
    await expect(composer.getByTestId("repo-chip")).toHaveCount(0);
    await selectAgentIfNeeded(dialog, testPage);
    await expect(dialog.getByTestId("agent-profile-selector")).toContainText("Mock");
    await expect(dialog.getByTestId("add-repository")).toBeEnabled();
    await expect(dialog.getByTestId("quick-chat-environment")).toHaveCount(0);

    const attach = dialog.getByRole("button", { name: "Attach files" });
    const addRepo = dialog.getByTestId("add-repository");
    const send = dialog.getByTestId("quick-chat-send");
    const toolbarPadding = await send.locator("xpath=../../..").evaluate((element) => {
      const style = getComputedStyle(element);
      return { top: style.paddingTop, bottom: style.paddingBottom };
    });
    expect(toolbarPadding.top).toBe(toolbarPadding.bottom);
    expect(parseFloat(toolbarPadding.top)).toBeGreaterThan(0);
    const bounds = await Promise.all([
      addRepo.boundingBox(),
      attach.boundingBox(),
      send.boundingBox(),
    ]);
    const [repoBounds, attachBounds, sendBounds] = bounds;
    if (!repoBounds || !attachBounds || !sendBounds) {
      throw new Error("toolbar bounds missing");
    }
    expect(Math.abs(repoBounds.width - 28)).toBeLessThanOrEqual(1);
    expect(Math.abs(repoBounds.height - 28)).toBeLessThanOrEqual(1);
    for (const control of [repoBounds, attachBounds]) {
      expect(
        Math.abs(control.y + control.height / 2 - sendBounds.y - sendBounds.height / 2),
      ).toBeLessThanOrEqual(1);
    }
    expect(repoBounds.x + repoBounds.width).toBeLessThanOrEqual(attachBounds.x);
    await expect(addRepo).toHaveAccessibleName("Add Repository/Folder");
    await expect(addRepo).not.toContainText("Add Repository/Folder");
    await addRepo.hover();
    await expect(testPage.getByRole("tooltip", { name: "Add Repository/Folder" })).toHaveText(
      "Add Repository/Folder",
    );
    await prCapture.screenshot("toolbar-source-trigger-desktop", {
      caption: "The Quick Chat source trigger is an icon-only plus that names itself on hover",
    });
    await addRepo.click();
    const sourceMenu = testPage.getByTestId("workspace-source-menu");
    await expect(sourceMenu).toBeVisible();
    await prCapture.screenshot("toolbar-source-picker-desktop", {
      caption: "The Quick Chat plus opens the shared workspace source picker",
    });
    await testPage.keyboard.press("Escape");
    await expect(sourceMenu).toBeHidden();
    await expect(addRepo).toBeFocused();
    await testPage.keyboard.press("Tab");
    await testPage.keyboard.press("Shift+Tab");
    await expect(addRepo).toBeFocused();
    await expect(
      testPage.getByRole("tooltip", { name: "Add Repository/Folder", exact: true }),
    ).toHaveText("Add Repository/Folder");

    const outsideDismissalDraft = "Keep this draft while closing the source picker";
    await editor.fill(outsideDismissalDraft);
    await addRepo.click();
    await expectPromptKeepsFocusAfterOutsideDismissal({
      page: testPage,
      prompt: editor,
      popover: sourceMenu,
      trigger: addRepo,
    });
    await testPage.keyboard.press("Space");
    await testPage.keyboard.type("Z");
    await expect(editor).toHaveValue(`${outsideDismissalDraft} Z`);
    await expect(sourceMenu).toBeHidden();
    await expect(editor).toBeFocused();
    await editor.fill("");

    await addQuickChatRepository(dialog, testPage, seedData.repositoryId, false);
    await expect(addRepo).toBeFocused();
    await expect(composer.getByTestId("repo-chip")).toHaveCount(1);
    await expect(dialog.getByTestId("branch-chip-trigger")).toContainText("main");
    await expect(dialog.getByTestId("quick-chat-environment-notice")).toContainText(
      "A repository was added, so this chat will use an isolated Worktree.",
    );
    await addRepo.click();
    await expect(sourceMenu).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(sourceMenu).toBeHidden();
    await expect(addRepo).toBeFocused();
    await expectContextRowSpacing(dialog, dialog.getByTestId("repo-chip"));
    await expectMixedContextRow(dialog, true);
    await prCapture.screenshot("toolbar-desktop", {
      caption: "Quick Chat with repositories and images sharing a compact context row",
    });
    await dialog.getByTestId("context-chip-remove").nth(1).click();
    await dialog.getByTestId("context-chip-remove").click();
    await composer.getByTestId("remove-repo-chip").click();

    const desktopGeometry = await Promise.all([
      dialog.boundingBox(),
      composer.boundingBox(),
      setup.boundingBox(),
    ]);
    expect(desktopGeometry.every(Boolean)).toBe(true);
    const [dialogBox, composerBox, setupBox] = desktopGeometry;
    if (!dialogBox || !composerBox || !setupBox) throw new Error("desktop composer bounds missing");
    expect(
      Math.abs(composerBox.x + composerBox.width / 2 - (dialogBox.x + dialogBox.width / 2)),
    ).toBeLessThanOrEqual(4);
    expect(composerBox.y).toBeGreaterThan(setupBox.y);
    const introductionBox = await dialog.getByTestId("quick-chat-introduction").boundingBox();
    const agentBox = await dialog.getByTestId("agent-profile-selector").boundingBox();
    if (!introductionBox || !agentBox) throw new Error("composer group bounds missing");
    expect(
      Math.abs(
        (introductionBox.y + agentBox.y + agentBox.height) / 2 - (setupBox.y + setupBox.height / 2),
      ),
    ).toBeLessThanOrEqual(4);
    await testInfo.attach("quick-chat-opening-desktop", {
      body: await testPage.screenshot(),
      contentType: "image/png",
    });

    await editor.fill("Keep this draft while switching setup modes");
    const configurationToggle = dialog.getByRole("switch", { name: "Configuration chat" });
    await configurationToggle.hover();
    await expect(testPage.getByRole("tooltip")).toContainText(
      "settings, workflows, agent profiles",
    );
    const inactiveColor = await configurationToggle.evaluate(
      (element) => getComputedStyle(element).backgroundColor,
    );
    await configurationToggle.click();
    await expect(configurationToggle).toHaveAttribute("data-variant", "default");
    await prCapture.screenshot("configuration-source-hidden-desktop", {
      caption: "Configuration mode hides repository controls on the desktop composer",
    });
    expect(
      await configurationToggle.evaluate((element) => getComputedStyle(element).backgroundColor),
    ).not.toBe(inactiveColor);
    await expect(configurationToggle).toHaveAttribute("aria-checked", "true");
    await expect(dialog.getByTestId("add-repository")).toBeDisabled();
    await expect(dialog.getByTestId("quick-chat-repository-chips")).toHaveCount(0);
    await expect(composer.getByRole("status")).toHaveText("Configuration chat");
    await expectContextRowSpacing(dialog, composer.getByRole("status"));
    await expect(editor).toHaveValue("Keep this draft while switching setup modes");
    await configurationToggle.click();
    await expect(dialog.getByTestId("add-repository")).toBeEnabled();
    await expect(editor).toHaveValue("Keep this draft while switching setup modes");
    await editor.fill("");
    await expectNarrowQuickChatToolbar(testPage, dialog, addRepo, (name, options) =>
      prCapture.screenshot(name, options),
    );

    await testPage.setViewportSize({ width: 1440, height: 300 });
    await expect
      .poll(() => scrollRegion.evaluate((element) => element.scrollHeight - element.clientHeight), {
        timeout: 5_000,
      })
      .toBeGreaterThan(0);
    const scrollMetrics = await scrollRegion.evaluate((element) => ({
      scrollHeight: element.scrollHeight,
      clientHeight: element.clientHeight,
      overflowY: getComputedStyle(element).overflowY,
    }));
    expect(scrollMetrics.overflowY).toBe("auto");
    expect(scrollMetrics.scrollHeight).toBeGreaterThan(scrollMetrics.clientHeight);
    await expect(dialog.getByTestId("quick-chat-send")).toBeVisible();

    await testPage.setViewportSize({ width: 1440, height: 900 });
    const prompt = "Explain the startup path in this repository\n\nInclude the message flow";
    const attachmentName = "startup-notes.txt";
    const attachmentPath = path.join(testInfo.outputDir, attachmentName);
    fs.mkdirSync(testInfo.outputDir, { recursive: true });
    fs.writeFileSync(attachmentPath, "Follow the native launcher into the task session.");
    await completeQuickChatOpening(testPage, dialog, apiClient, prompt, {
      submit: (send) => send.click(),
      expectExactPrompt: true,
      verifyReload: true,
      prepare: async () => {
        await dialog.locator('input[type="file"]').first().setInputFiles(attachmentPath);
        await expect(dialog.getByText(attachmentName, { exact: true })).toBeVisible();
      },
      expectedAttachmentName: attachmentName,
    });
    await prCapture.screenshot("opening-message-transcript-desktop", {
      caption: "The opening prompt appears once in the conversation transcript after startup.",
    });

    await expect
      .poll(() => findMaterializedAttachment(backend.tmpDir, attachmentName) !== null, {
        timeout: 30_000,
        message: "Wait for the opening attachment to be materialized into the session",
      })
      .toBe(true);
    const materialized = findMaterializedAttachment(backend.tmpDir, attachmentName);
    if (materialized === null) throw new Error("Materialized opening attachment disappeared");
    expect(fs.readFileSync(materialized, "utf8")).toBe(
      "Follow the native launcher into the task session.",
    );
  });

  test("keeps a failed creation draft and retries without duplicating the opening message", async ({
    testPage,
    apiClient,
  }) => {
    test.setTimeout(120_000);
    await testPage.goto("/");
    await testPage.waitForLoadState("networkidle");
    const dialog = await openQuickChatSetup(testPage, false);
    await selectAgentIfNeeded(dialog, testPage);
    const setup = dialog.getByTestId("quick-chat-setup");
    const editor = dialog.getByTestId("task-description-input");
    const send = dialog.getByTestId("quick-chat-send");
    const prompt = "Keep this prompt until the chat starts";
    let createAttempts = 0;

    await testPage.route("**/api/v1/workspaces/*/quick-chat", async (route) => {
      if (route.request().method() !== "POST") return route.continue();
      createAttempts += 1;
      if (createAttempts === 1) {
        return route.fulfill({
          status: 422,
          contentType: "application/json",
          body: JSON.stringify({
            error: "Temporary start failure",
            error_code: "quick_chat_creation_rejected",
          }),
        });
      }
      return route.continue();
    });

    await editor.fill(prompt);
    await send.click();
    await expect(setup.getByRole("alert")).toBeVisible();
    await expect(editor).toHaveValue(prompt);
    await expect(send).toBeEnabled();
    expect(createAttempts).toBe(1);

    const startResponse = testPage.waitForResponse(
      (response) =>
        response.url().includes("/quick-chat") &&
        response.request().method() === "POST" &&
        response.ok(),
    );
    await send.click();
    const started = (await (await startResponse).json()) as { session_id: string };
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(started.session_id);
        return messages.filter(
          (message) => message.author_type === "user" && message.content === prompt,
        ).length;
      })
      .toBe(1);
    expect(createAttempts).toBe(2);
  });
});
