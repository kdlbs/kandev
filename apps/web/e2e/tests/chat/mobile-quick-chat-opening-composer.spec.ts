import type { Locator, Page } from "@playwright/test";
import { waitForFiniteAnimations } from "../../helpers/animations";
import { test, expect } from "../../fixtures/test-base";
import { openMobileQuickChatSetup } from "./quick-chat-saved-prompt-delivery-helpers";
import {
  completeQuickChatOpening,
  expectContextRowSpacing,
  expectMixedContextRow,
  expectNoHorizontalOverflow,
  openFailedQuickChatOpeningMessage,
  expectTouchTarget,
} from "./quick-chat-opening-composer-helpers";

async function expectHostOnlyPhoneToolbarFits(page: Page, dialog: Locator) {
  const controls = [
    dialog.getByTestId("mobile-repository-manager"),
    dialog.getByRole("button", { name: "Attach files" }),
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
    if (!toolbarBox || boxes.some((box) => !box)) throw new Error("phone toolbar bounds missing");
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
    await expectNoHorizontalOverflow(page);
  }
  await page.setViewportSize({ width: 390, height: 844 });
}

test("restores a failed opening request through Edit on phone", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 390, height: 844 });
  const prompt = "Restore this phone opening request after admission fails.";
  const { dialog, taskId, sessionId } = await openFailedQuickChatOpeningMessage(
    testPage,
    apiClient,
    seedData,
    "Quick Chat failed opening message phone",
    prompt,
  );
  const pending = dialog.getByTestId("pending-opening-message");
  await expect(pending).toContainText(prompt);
  await expect(pending.getByRole("status")).toHaveText("The opening message wasn't delivered.");
  const edit = pending.getByRole("button", { name: "Edit" });
  await expect(edit).toBeEnabled();
  await expectTouchTarget(edit);
  const sessionCount = (await apiClient.listTaskSessions(taskId)).total;
  await expect
    .poll(async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.filter((message) => message.author_type === "user").length;
    })
    .toBe(0);
  await expectNoHorizontalOverflow(testPage);
  await prCapture.screenshot("opening-message-failed-edit-phone", {
    caption: "Phone Quick Chat keeps the failed opening request and 44px Edit action visible",
  });

  await edit.tap();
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
  await expectNoHorizontalOverflow(testPage);
  await prCapture.screenshot("failed-edit-restored-composer-phone", {
    caption: "The failed opening request remains editable with recovery controls on phone",
  });
  await testInfo.attach("failed-edit-restored-composer-phone", {
    body: await testPage.screenshot(),
    contentType: "image/png",
  });
});

test("opens the phone picker and delivers the opening prompt", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}, testInfo) => {
  test.setTimeout(120_000);
  await testPage.setViewportSize({ width: 390, height: 844 });
  const { agents } = await apiClient.listAgents();
  const mockAgent = agents.find((agent) => agent.name === "mock-agent");
  if (!mockAgent) throw new Error("mock-agent is required for the phone profile picker test");

  const temporaryProfiles = await Promise.all(
    Array.from({ length: 8 }, (_, index) =>
      apiClient.createAgentProfile(
        mockAgent.id,
        `Quick Chat Picker ${testInfo.workerIndex} ${Date.now()} ${index}`,
        { model: "mock-fast" },
      ),
    ),
  );
  try {
    const dialog = await openMobileQuickChatSetup(testPage);
    await expect
      .poll(async () => {
        const box = await dialog.boundingBox();
        return box !== null && box.x <= 1 && box.y <= 1;
      })
      .toBe(true);
    const dialogBox = await dialog.boundingBox();
    expect(dialogBox).not.toBeNull();
    expect(dialogBox?.x ?? -1).toBeLessThanOrEqual(1);
    expect(dialogBox?.y ?? -1).toBeLessThanOrEqual(1);
    expect(Math.abs((dialogBox?.width ?? 0) - 390)).toBeLessThanOrEqual(2);
    expect(Math.abs((dialogBox?.height ?? 0) - 844)).toBeLessThanOrEqual(2);

    const editor = dialog.getByTestId("task-description-input");
    const send = dialog.getByTestId("quick-chat-send");
    const attach = dialog.getByRole("button", { name: "Attach files" });
    const toolbar = dialog.getByTestId("quick-chat-composer-toolbar");
    const setupScroll = dialog.getByTestId("quick-chat-setup-scroll");
    await expectTouchTarget(attach);
    await expectTouchTarget(send);
    await expect(dialog.getByTestId("quick-chat-environment")).toHaveCount(0);
    await expectHostOnlyPhoneToolbarFits(testPage, dialog);
    const padding = await toolbar.evaluate((element) => {
      const style = getComputedStyle(element);
      return { top: style.paddingTop, bottom: style.paddingBottom };
    });
    expect(padding.top).toBe(padding.bottom);
    expect(parseFloat(padding.top)).toBeGreaterThan(0);
    await expect(editor).toBeVisible();
    await expect(dialog.getByTestId("composer-context-row")).toBeHidden();

    await testPage.setViewportSize({ width: 390, height: 360 });
    await expect
      .poll(() => setupScroll.evaluate((element) => element.getBoundingClientRect().bottom), {
        timeout: 5_000,
      })
      .toBeLessThanOrEqual(360);
    const shortViewportMetrics = await setupScroll.evaluate((element) => {
      const box = element.getBoundingClientRect();
      return {
        scrollHeight: element.scrollHeight,
        clientHeight: element.clientHeight,
        top: box.top,
        bottom: box.bottom,
      };
    });
    expect(shortViewportMetrics.clientHeight).toBeGreaterThan(0);
    expect(shortViewportMetrics.top).toBeGreaterThanOrEqual(0);
    expect(shortViewportMetrics.bottom).toBeLessThanOrEqual(360);
    expect(shortViewportMetrics.scrollHeight).toBeGreaterThanOrEqual(
      shortViewportMetrics.clientHeight,
    );
    if (shortViewportMetrics.scrollHeight > shortViewportMetrics.clientHeight) {
      await setupScroll.evaluate((element) => {
        element.scrollTop = element.scrollHeight;
      });
      expect(await setupScroll.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
    }
    const shortSendBox = await send.boundingBox();
    expect(shortSendBox).not.toBeNull();
    expect(shortSendBox!.x).toBeGreaterThanOrEqual(0);
    expect(shortSendBox!.x + shortSendBox!.width).toBeLessThanOrEqual(390);
    expect(shortSendBox!.y + shortSendBox!.height).toBeLessThanOrEqual(360);
    await expect(send).toBeVisible();
    await expectNoHorizontalOverflow(testPage);
    await prCapture.screenshot("short-viewport-composer-phone", {
      caption: "Quick Chat composer controls remain usable at a 360px phone height",
    });

    await testPage.setViewportSize({ width: 390, height: 844 });
    await testInfo.attach("quick-chat-opening-phone", {
      body: await testPage.screenshot(),
      contentType: "image/png",
    });

    const agentTrigger = dialog.getByTestId("agent-profile-selector");
    await expectTouchTarget(agentTrigger);
    const addRepository = dialog.getByTestId("mobile-repository-manager");
    await expectTouchTarget(addRepository);
    await testPage.evaluate(() => {
      document.documentElement.dataset.quickChatFocusTrace = "[]";
      document.addEventListener(
        "focusin",
        (event) => {
          const target = event.target as HTMLElement | null;
          const trace = JSON.parse(
            document.documentElement.dataset.quickChatFocusTrace ?? "[]",
          ) as string[];
          trace.push(
            target
              ? `${target.tagName}[data-testid=${target.dataset.testid ?? ""}][aria-label=${target.getAttribute("aria-label") ?? ""}]`
              : "no-target",
          );
          document.documentElement.dataset.quickChatFocusTrace = JSON.stringify(trace);
        },
        true,
      );
    });
    await addRepository.tap();
    const sourceSheet = testPage.getByTestId("mobile-repository-sheet-content");
    await expect(sourceSheet).toBeVisible();
    await expect(sourceSheet.getByTestId("workspace-source-menu-options")).toBeVisible();
    const repositoryPicker = sourceSheet.getByTestId("task-repository-picker");
    await expect(repositoryPicker).toBeVisible();
    await expect(dialog.getByTestId("repo-chip")).toHaveCount(0);
    await prCapture.screenshot("source-picker-phone", {
      caption: "The phone plus opens the shared workspace source sheet",
    });
    const repositoryOption = repositoryPicker.locator(
      `[data-testid="task-repository-local-option"][data-repository-id="${seedData.repositoryId}"]`,
    );
    await repositoryOption.tap();
    await expect(sourceSheet).toBeHidden();
    const focusSnapshot = await testPage.evaluate(() => {
      const active = document.activeElement as HTMLElement | null;
      const trigger = document.querySelector<HTMLElement>(
        '[data-testid="mobile-repository-manager"]',
      );
      return {
        active: {
          tagName: active?.tagName,
          testId: active?.dataset.testid,
          ariaLabel: active?.getAttribute("aria-label"),
          className: active?.className,
        },
        trigger: {
          connected: trigger?.isConnected,
          disabled: (trigger as HTMLButtonElement | null)?.disabled,
          active: trigger === active,
          rect: trigger ? trigger.getBoundingClientRect().toJSON() : null,
        },
        focusTrace: JSON.parse(
          document.documentElement.dataset.quickChatFocusTrace ?? "[]",
        ) as string[],
      };
    });
    await expect(
      addRepository,
      `Focus after source selection: ${JSON.stringify(focusSnapshot)}`,
    ).toBeFocused();
    await addRepository.press("Enter");
    await expect(sourceSheet).toBeVisible();
    await testPage.keyboard.press("Escape");
    await expect(sourceSheet).toBeHidden();
    await expect(addRepository).toBeFocused();
    await prCapture.screenshot("source-picker-focus-return-phone", {
      caption: "After keyboard dismissal, focus returns to the phone source trigger.",
    });
    await expect(
      dialog.getByTestId("quick-chat-repository-chips").getByTestId("repo-chip"),
    ).toHaveCount(1);
    const branch = dialog.getByTestId("branch-chip-trigger");
    await expectTouchTarget(branch);
    await expect(branch).toContainText("main");
    await expectContextRowSpacing(dialog, dialog.getByTestId("repo-chip"));
    await expectMixedContextRow(dialog, false);
    await expectNoHorizontalOverflow(testPage);
    await prCapture.screenshot("toolbar-phone", {
      caption: "Phone Quick Chat with repositories and images in one wrapping context row",
    });
    await dialog.getByTestId("context-chip-remove").nth(1).click();
    await dialog.getByTestId("context-chip-remove").click();
    await branch.tap();
    const branchPicker = testPage.getByRole("dialog", { name: "Branch" });
    await expect(branchPicker).toBeVisible();
    await branchPicker.getByRole("option").first().tap();
    await expect(branchPicker).toBeHidden();
    await expect(branch).toBeFocused();
    await expectTouchTarget(dialog.getByTestId("remove-repo-chip"));

    const configurationAction = dialog.getByTestId("quick-chat-configuration-action");
    await expectTouchTarget(configurationAction);
    await configurationAction.tap();
    await expect(testPage.getByRole("heading", { name: "Configuration chat" })).toBeVisible();
    await expect(
      testPage
        .getByText(
          "Let the agent update Kandev settings, workflows, agent profiles, and MCP configuration.",
          { exact: true },
        )
        .last(),
    ).toBeVisible();
    await testPage.getByRole("switch", { name: "Configuration chat" }).tap();
    await expect(configurationAction).toHaveAttribute("data-variant", "default");
    await prCapture.screenshot("configuration-source-hidden-phone", {
      caption: "Configuration mode hides repository controls on the phone composer",
    });
    const configSourceAction = dialog.getByTestId("add-repository");
    await expect(configSourceAction).toBeDisabled();
    await expectTouchTarget(configSourceAction);
    await expect(dialog.getByTestId("quick-chat-repository-chips")).toHaveCount(0);
    const configurationLabel = dialog.getByTestId("quick-chat-setup").getByRole("status");
    await expect(configurationLabel).toHaveText("Configuration chat");
    await expectContextRowSpacing(dialog, configurationLabel);
    await configurationAction.tap();
    await testPage.getByRole("switch", { name: "Configuration chat" }).tap();
    await expect(dialog.getByTestId("repo-chip")).toHaveCount(1);
    await dialog.getByTestId("remove-repo-chip").tap();
    await expect(addRepository).toBeEnabled();

    await agentTrigger.tap();
    const picker = testPage.getByTestId("quick-chat-agent-picker-content");
    await expect(picker).toBeVisible();
    const list = picker.locator("[cmdk-list]");
    await expect(list.getByRole("option")).toHaveCount(9, { timeout: 10_000 });
    const listMetrics = await list.evaluate((element) => ({
      scrollHeight: element.scrollHeight,
      clientHeight: element.clientHeight,
    }));
    expect(listMetrics.scrollHeight).toBeGreaterThan(listMetrics.clientHeight);
    await list.evaluate((element) => {
      element.scrollTop = element.scrollHeight;
    });
    await expect.poll(() => list.evaluate((element) => element.scrollTop)).toBeGreaterThan(0);
    await testPage.keyboard.press("Escape");
    await expect(picker).toBeHidden();
    await expect(agentTrigger).toBeFocused();
    await agentTrigger.tap();
    await picker.getByRole("option").last().tap();
    await expect(agentTrigger).not.toContainText("Select agent");

    const prompt = "Review this feature from my phone\n\nInclude phone behavior";
    await completeQuickChatOpening(testPage, dialog, apiClient, prompt, {
      submit: (button) => button.tap(),
      expectExactPrompt: true,
      verifyReload: true,
    });
    await prCapture.screenshot("opening-message-transcript-phone", {
      caption:
        "The opening prompt appears once in the phone conversation transcript after startup.",
    });
    await expectNoHorizontalOverflow(testPage);
  } finally {
    await Promise.all(
      temporaryProfiles.map((profile) =>
        apiClient.deleteAgentProfile(profile.id, true).catch(() => undefined),
      ),
    );
  }
});
