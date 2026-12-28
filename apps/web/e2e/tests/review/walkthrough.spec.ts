import { expandLastActivity } from "../../helpers/chat-activity";
import {
  exerciseWalkthroughFeedback,
  checkFeedbackReload,
  checkFeedbackViewport,
} from "./walkthrough-feedback";
import { watchWs } from "../../helpers/causal-waits";
import { test, expect } from "../../fixtures/test-base";
import { dwell } from "../../helpers/causal-waits";
import { waitForSessionAgentctlReady } from "../../helpers/session-store";
import { SessionPage } from "../../pages/session-page";
import { waitForSessionState } from "../../helpers/session";
import type { ApiClient } from "../../helpers/api-client";
import type { SeedData } from "../../fixtures/test-base";
import type { Page, Locator } from "@playwright/test";
import { resizeColumnViaSplitview } from "../../helpers/dockview-resize";
import { expectWalkthroughBehindDialog } from "./walkthrough-layering";

async function seedWalkthroughTask(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  scenario: string,
  doneText: string,
): Promise<SessionPage> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Walkthrough E2E",
    seedData.agentProfileId,
    {
      description: `/e2e:${scenario}`,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await expect(session.chat.getByText(doneText, { exact: false })).toBeVisible({ timeout: 45_000 });
  await session.waitForChatIdle();
  return session;
}

async function seedWalkthroughChangesTask(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
): Promise<SessionPage> {
  return seedWalkthroughTask(testPage, apiClient, seedData, "walkthrough-setup", "changes ready");
}

async function customizeChangesWalkthroughPrompt(
  apiClient: ApiClient,
): Promise<() => Promise<void>> {
  const { prompts } = await apiClient.listPrompts();
  const prompt = prompts.find((p) => p.name === "changes-walkthrough");
  expect(prompt, "changes-walkthrough built-in prompt should be seeded").toBeTruthy();
  const originalContent = prompt!.content;
  await apiClient.updatePrompt(prompt!.id, {
    content: [
      "E2E_CUSTOM_CHANGES_WALKTHROUGH",
      "Please create an agent-authored walkthrough of the current changes using `show_walkthrough_kandev`.",
      "",
      "Walkthrough requirements:",
      "- Inspect the changed files yourself instead of relying on UI-provided paths.",
      "- For PR tasks, compare the PR head against the PR base branch.",
      "- For non-PR tasks, compare against the task or repository base.",
      "- The first walkthrough step must contextualize the whole change.",
      "- Anchor the first step to the most representative changed line or range.",
      "- Include an `ELI5:` line in the first step text.",
      "- Use `line_end` whenever a logical explanation spans multiple lines.",
      "- For PR-only files, do not assume the PR head is checked out locally.",
      "- Keep each step concise and direct. Do not include a `Justification:` preamble.",
    ].join("\n"),
  });
  return () => apiClient.updatePrompt(prompt!.id, { content: originalContent });
}

/** Open the floating walkthrough card via the launcher pill. */
async function openWalkthrough(testPage: Page): Promise<Locator> {
  const launcher = testPage.getByTestId("walkthrough-launcher");
  await expect(launcher).toBeVisible({ timeout: 30_000 });
  await launcher.click();
  const card = testPage.getByTestId("walkthrough-floating");
  await expect(card).toBeVisible({ timeout: 30_000 });
  return card;
}

async function expectContainedInPanel(panel: Locator, action: Locator): Promise<void> {
  const [panelBox, actionBox] = await Promise.all([panel.boundingBox(), action.boundingBox()]);
  if (!panelBox || !actionBox) throw new Error("Changes toolbar geometry unavailable");
  expect(actionBox.x).toBeGreaterThanOrEqual(panelBox.x);
  expect(actionBox.x + actionBox.width).toBeLessThanOrEqual(panelBox.x + panelBox.width + 1);
  const actionCenterHitsButton = await action.evaluate((element) => {
    const rect = element.getBoundingClientRect();
    const hit = document.elementFromPoint(rect.left + rect.width / 2, rect.top + rect.height / 2);
    return element.contains(hit);
  });
  expect(actionCenterHitsButton).toBe(true);
}

test.describe("Code walkthrough", () => {
  test.describe.configure({ retries: 2, timeout: 120_000 });

  test("moves the Changes walkthrough into overflow in narrow panels", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: 1366, height: 900 });
    const session = await seedWalkthroughChangesTask(testPage, apiClient, seedData);
    await session.clickTab("Changes");

    const request = session.changesRequestWalkthroughButton();
    const label = request.getByText("Walkthrough", { exact: true });
    const overflow = session.changes.getByTestId("changes-view-settings");
    const toolbar = session.changes.getByTestId("changes-panel-toolbar");
    const menuRequest = testPage.getByRole("menuitem", {
      name: "Walk me through these changes",
      exact: true,
    });
    await expect(request).toBeEnabled({ timeout: 30_000 });

    const narrowWidth = await resizeColumnViaSplitview(testPage, "right", 349);
    expect(narrowWidth).toBe(349);
    await expect
      .poll(async () => Math.round((await session.changes.boundingBox())?.width ?? 0))
      .toBe(349);
    await expect(label).toBeHidden();
    await expect(request).toBeHidden();
    // The button is also inline, so wait for the overflow state before using it.
    await expect(toolbar).toHaveAttribute("data-panel-overflow", "true");
    await expectContainedInPanel(session.changes, overflow);
    await overflow.click();
    await expect(menuRequest).toBeVisible();
    await expect(menuRequest).toBeEnabled();
    await testPage.keyboard.press("Escape");

    const labeledWidth = await resizeColumnViaSplitview(testPage, "right", 350);
    expect(labeledWidth).toBe(350);
    await expect
      .poll(async () => Math.round((await session.changes.boundingBox())?.width ?? 0))
      .toBe(350);
    await expect(label).toBeVisible();
    await expect(session.changes.getByTestId("changes-panel-toolbar")).not.toHaveAttribute(
      "data-panel-overflow",
      "true",
    );
    await expectContainedInPanel(session.changes, request);
    await prCapture.screenshot("desktop-changes-walkthrough", {
      caption: "Walkthrough stays fully visible in the Changes toolbar",
    });

    const minimumWidth = await resizeColumnViaSplitview(testPage, "right", 180);
    expect(minimumWidth).toBe(180);
    await expect
      .poll(async () => Math.round((await session.changes.boundingBox())?.width ?? 0))
      .toBe(180);
    await expect(label).toBeHidden();
    await expect(request).toBeHidden();
    // The button is also inline, so wait for the overflow state before using it.
    await expect(toolbar).toHaveAttribute("data-panel-overflow", "true");
    await expectContainedInPanel(session.changes, overflow);
    await overflow.click();
    await expect(menuRequest).toBeVisible();
    await expect(menuRequest).toBeEnabled();
  });

  test("narrow Changes-panel request asks the agent to walk through current changes", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedWalkthroughChangesTask(testPage, apiClient, seedData);
    const restorePrompt = await customizeChangesWalkthroughPrompt(apiClient);
    try {
      await expect(session.walkthroughLauncher()).toHaveCount(0);
      await session.clickTab("Changes");
      await resizeColumnViaSplitview(testPage, "right", 349);
      await expect(session.changesRequestWalkthroughButton()).toBeHidden();
      await expect(session.changes.getByTestId("changes-panel-toolbar")).toHaveAttribute(
        "data-panel-overflow",
        "true",
      );
      await session.changes.getByTestId("changes-view-settings").click();
      const request = testPage.getByRole("menuitem", {
        name: "Walk me through these changes",
        exact: true,
      });
      await expect(request).toBeVisible({ timeout: 15_000 });
      await expect(request).toBeEnabled({ timeout: 30_000 });

      await request.click();
      await session.showSessionContext();

      await expect(session.activeChat()).toContainText("@changes-walkthrough", {
        timeout: 15_000,
      });
      await expect(session.activeChat()).not.toContainText("Diff context:");
      await expect(session.activeChat()).not.toContainText("Base branch:");
      await expect(session.activeChat()).not.toContainText("Changed files:");
      await expect(session.activeChat()).not.toContainText("walkthrough_a.txt [");
      await expect(session.activeChat()).not.toContainText("E2E_CUSTOM_CHANGES_WALKTHROUGH");
      await expandLastActivity(session.activeChat(), false);
      await expect(session.activeChat()).toContainText("Walkthrough: Tour of the change", {
        timeout: 45_000,
      });
      await expect(session.activeChat().locator(".tabler-icon-route")).toBeVisible();
      await expect(session.activeChat()).toContainText("walkthrough-request complete", {
        timeout: 45_000,
      });

      const card = await openWalkthrough(testPage);
      await expect(card.getByTestId("walkthrough-step-header")).toContainText("Step 1 / 5");
      await expect(card.getByTestId("walkthrough-step-title")).toContainText("Overview");
      await expect(card.getByTestId("walkthrough-step-body")).toContainText("ELI5:");
      await expect(session.walkthroughEditorRange()).toBeVisible({ timeout: 15_000 });
    } finally {
      await restorePrompt();
    }
  });

  test("expanded review toolbar sends the saved walkthrough prompt reference", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const session = await seedWalkthroughChangesTask(testPage, apiClient, seedData);
    const restorePrompt = await customizeChangesWalkthroughPrompt(apiClient);
    try {
      await session.clickTab("Changes");

      await session.changes.getByRole("button", { name: "Review", exact: true }).click();
      const dialog = testPage.getByRole("dialog", { name: "Review Changes" });
      await expect(dialog).toBeVisible({ timeout: 15_000 });

      const request = session.reviewRequestWalkthroughButton();
      await expect(request).toBeVisible();
      await expect(request).toBeEnabled({ timeout: 30_000 });
      await expect(request).toHaveAttribute("aria-label", "Walk me through these review changes");
      await request.click();

      await dialog.getByRole("button", { name: "Close review" }).click();
      await expect(dialog).toBeHidden({ timeout: 15_000 });
      await session.showSessionContext();

      await expect(session.activeChat()).toContainText("@changes-walkthrough", {
        timeout: 15_000,
      });
      await expect(session.activeChat()).not.toContainText("Diff context:");
      await expect(session.activeChat()).not.toContainText("Base branch:");
      await expect(session.activeChat()).not.toContainText("Changed files:");
      await expect(session.activeChat()).not.toContainText("walkthrough_a.txt [");
      await expect(session.activeChat()).not.toContainText("E2E_CUSTOM_CHANGES_WALKTHROUGH");
      await expect(session.activeChat()).toContainText("walkthrough-request complete", {
        timeout: 45_000,
      });
    } finally {
      await restorePrompt();
    }
  });

  test("floating card walks all steps across changed and unchanged files", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    // @covers AC-TASKS-WALKTHROUGH-TIME-001.1, AC-TASKS-WALKTHROUGH-TIME-001.2
    const ws = watchWs(testPage);
    await seedWalkthroughTask(testPage, apiClient, seedData, "walkthrough-basic", "5-step tour");
    const savedWalkthrough = ws.waitForResponse("task.walkthrough.get");
    const card = await openWalkthrough(testPage);
    const savedAt = (await savedWalkthrough).payload.updated_at;
    expect(typeof savedAt).toBe("string");
    const generatedAt = card.getByTestId("walkthrough-generated-at");
    await expect(generatedAt).toHaveAttribute("datetime", savedAt as string);
    await expect(generatedAt).toContainText("Generated");
    await expect(generatedAt).toHaveCSS("text-align", "left");
    const timeBounds = await generatedAt.boundingBox();
    const badgeTextLeft = await card.getByTestId("walkthrough-badge").evaluate((badge) => {
      const range = document.createRange();
      range.selectNodeContents(badge);
      return range.getBoundingClientRect().x;
    });
    expect(timeBounds!.x).toBeCloseTo(badgeTextLeft, 0);
    await prCapture.screenshot("walkthrough-generation-time", {
      caption: "Left-aligned generation time with timezone available on hover",
    });
    const header = card.getByTestId("walkthrough-step-header");
    const body = card.getByTestId("walkthrough-step-body");

    await expect(header).toContainText("Step 1 / 5");
    await expect(card.getByTestId("walkthrough-step-title")).toContainText("Overview");
    await expect(body).toContainText("ELI5:");
    await expect(card.getByTestId("walkthrough-step-file")).toContainText("walkthrough_a.txt");
    await expect(card.getByTestId("walkthrough-prev")).toBeDisabled();

    const initialNavigation = await card.getByTestId("walkthrough-navigation").boundingBox();
    if (!initialNavigation) throw new Error("walkthrough navigation missing before step change");

    const expectStep = async (n: number, text: string) => {
      await card.getByTestId("walkthrough-next").click();
      await expect(header).toContainText(`Step ${n} / 5`);
      await expect(body).toContainText(text);
    };
    await expectStep(2, "WALKTHROUGH_CHANGE_A");
    const nextNavigation = await card.getByTestId("walkthrough-navigation").boundingBox();
    if (!nextNavigation) throw new Error("walkthrough navigation missing after step change");
    expect(nextNavigation.y).toBeLessThan(initialNavigation.y);
    const viewport = testPage.viewportSize();
    if (viewport) {
      expect(nextNavigation.y + nextNavigation.height).toBeLessThanOrEqual(viewport.height);
    }
    await expectStep(3, "WALKTHROUGH_CHANGE_B");
    await expectStep(4, "WALKTHROUGH_CHANGE_C");
    await expectStep(5, "WALKTHROUGH_UNCHANGED");
    await expect(card.getByTestId("walkthrough-next")).toBeDisabled();
    await expect(generatedAt).toHaveAttribute("datetime", savedAt as string);

    // The unchanged/base file is opened in an editor tab, but it does not belong
    // in the Review diff because it was not changed by this task.
    await expect(testPage.locator('.dv-default-tab:has-text("walkthrough_base.txt")')).toBeVisible({
      timeout: 15_000,
    });
    await testPage.evaluate(() => window.dispatchEvent(new CustomEvent("open-review-dialog")));
    const dialog = testPage.getByRole("dialog", { name: "Review Changes" });
    await expect(dialog).toBeVisible({ timeout: 15_000 });
    await expect(
      dialog.getByTestId("review-dialog-sidebar").getByText("walkthrough_base.txt"),
    ).toHaveCount(0);
    await expect(
      dialog.getByTestId("changes-repo-group").getByText("walkthrough_base.txt"),
    ).toHaveCount(0);
    await testPage.reload();
    const reloadedCard = await openWalkthrough(testPage);
    await expect(reloadedCard.getByTestId("walkthrough-generated-at")).toHaveAttribute(
      "datetime",
      savedAt as string,
    );
  });

  // @covers AC-UI-WALKTHROUGH-EDITOR-REVEAL-001.1, AC-UI-WALKTHROUGH-EDITOR-REVEAL-001.2
  test("reveals the first Monaco range on open", async ({ testPage, apiClient, seedData }) => {
    await seedWalkthroughTask(
      testPage,
      apiClient,
      seedData,
      "walkthrough-first-range",
      "walkthrough-first-range complete",
    );
    const card = await openWalkthrough(testPage);
    const editor = testPage.getByTestId("monaco-editor-area").filter({ visible: true });
    const marker = editor.getByTestId("walkthrough-editor-range");
    const rangeBoundsInViewport = () =>
      marker.evaluate((element) => {
        const rangeBounds = element.getBoundingClientRect();
        const viewport = element.parentElement!.getBoundingClientRect();
        return rangeBounds.top >= viewport.top && rangeBounds.bottom <= viewport.bottom;
      });
    const expectRangeInViewport = async (range: string) => {
      await expect(marker).toHaveAttribute("data-line-range", range);
      await expect.poll(rangeBoundsInViewport).toBe(true);
    };

    await expect(card.getByTestId("walkthrough-step-header")).toContainText("Step 1 / 2");
    await expectRangeInViewport("153-154");
    await card.getByTestId("walkthrough-next").click();
    await expectRangeInViewport("1-2");
    await card.getByTestId("walkthrough-prev").click();
    await expectRangeInViewport("153-154");

    await editor.click({ position: { x: 80, y: 100 } });
    await testPage.keyboard.press("Control+Home");
    await expect.poll(rangeBoundsInViewport).toBe(false);
    await expect(card.getByTestId("walkthrough-step-header")).toContainText("Step 1 / 2");
  });

  test("editor walkthrough shows range marker, connector, and supports dragging", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await seedWalkthroughTask(testPage, apiClient, seedData, "walkthrough-basic", "5-step tour");
    const card = await openWalkthrough(testPage);

    await expect(testPage.getByTestId("walkthrough-editor-range")).toBeVisible({
      timeout: 15_000,
    });
    await expect(testPage.getByTestId("walkthrough-connector")).toBeVisible({ timeout: 15_000 });

    await card.getByTestId("walkthrough-next").click();
    await expect(card.getByTestId("walkthrough-step-header")).toContainText("Step 2 / 5");
    await expect(testPage.getByTestId("walkthrough-editor-range")).toHaveAttribute(
      "data-line-range",
      "2-3",
      { timeout: 15_000 },
    );

    // Move from shorter file A to longer file B. The shared Monaco preview
    // switches models after the walkthrough step changes; B's 4-5 range must
    // be clamped against B, not A's previous model.
    await card.getByTestId("walkthrough-next").click();
    await expect(card.getByTestId("walkthrough-step-header")).toContainText("Step 3 / 5");
    await expect(testPage.locator(".monaco-editor:visible .view-lines")).toContainText(
      "WALKTHROUGH_CHANGE_B",
    );
    await expect(testPage.getByTestId("walkthrough-editor-range")).toHaveAttribute(
      "data-line-range",
      "4-5",
    );

    // Returning to A must also restore its original multi-line range.
    await card.getByTestId("walkthrough-prev").click();
    await expect(card.getByTestId("walkthrough-step-header")).toContainText("Step 2 / 5");
    await expect(testPage.locator(".monaco-editor:visible .view-lines")).toContainText(
      "WALKTHROUGH_CHANGE_A",
    );
    await expect(testPage.getByTestId("walkthrough-editor-range")).toHaveAttribute(
      "data-line-range",
      "2-3",
    );

    const before = await card.boundingBox();
    if (!before) throw new Error("walkthrough card missing before drag");
    const dragHandle = card.getByTestId("walkthrough-drag-handle");
    const handleBox = await dragHandle.boundingBox();
    if (!handleBox) throw new Error("walkthrough drag handle missing");
    await testPage.mouse.move(
      handleBox.x + handleBox.width / 2,
      handleBox.y + handleBox.height / 2,
    );
    await testPage.mouse.down();
    await testPage.mouse.move(handleBox.x - 120, handleBox.y + 80, { steps: 6 });
    await testPage.mouse.up();

    const after = await card.boundingBox();
    if (!after) throw new Error("walkthrough card missing after drag");
    expect(Math.abs(after.x - before.x)).toBeGreaterThan(40);
    expect(Math.abs(after.y - before.y)).toBeGreaterThan(30);
    await testPage.mouse.move(after.x + 100, after.y + 12);
    await testPage.mouse.down();
    await testPage.mouse.move(after.x + 100, testPage.viewportSize()!.height - 20, { steps: 6 });
    await testPage.mouse.up();
    await card.getByTestId("walkthrough-comment-trigger").click();
    await expect
      .poll(async () => {
        const bounds = (await card.boundingBox())!;
        return bounds.y + bounds.height;
      })
      .toBeLessThanOrEqual(testPage.viewportSize()!.height - 16);
    await expect(card.getByRole("button", { name: "Cancel", exact: true })).toBeVisible();
  });

  test("step file label is shown and opens the file", async ({ testPage, apiClient, seedData }) => {
    await seedWalkthroughTask(testPage, apiClient, seedData, "walkthrough-basic", "5-step tour");
    const card = await openWalkthrough(testPage);

    const fileLabel = card.getByTestId("walkthrough-step-file");
    await expect(fileLabel).toContainText("walkthrough_a.txt");
    await fileLabel.click();
    await expect(testPage.locator('.dv-default-tab:has-text("walkthrough_a.txt")')).toBeVisible({
      timeout: 15_000,
    });
  });

  test("keeps step feedback, drafts, counts, and submitted history", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const ws = watchWs(testPage);
    await seedWalkthroughTask(testPage, apiClient, seedData, "walkthrough-basic", "5-step tour");
    const card = await openWalkthrough(testPage);
    await exerciseWalkthroughFeedback(testPage, card, ws);
    await checkFeedbackReload(testPage, card);
    await checkFeedbackViewport(testPage, card);
    await prCapture.screenshot("desktop-walkthrough-feedback-controls", {
      caption: "Step comments and counts with an on-demand composer",
    });
  });

  test("closing minimizes the card but keeps the launcher; reopen restores it", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await seedWalkthroughTask(testPage, apiClient, seedData, "walkthrough-basic", "5-step tour");
    const card = await openWalkthrough(testPage);
    const range = testPage.getByTestId("walkthrough-editor-range");
    await expect(range).toBeVisible({ timeout: 15_000 });

    await card.getByTestId("walkthrough-close").click();
    await expect(card).toBeHidden({ timeout: 5_000 });
    await expect(range).toHaveCount(0);
    // The launcher persists — the tour is not lost, just minimized.
    const launcher = testPage.getByTestId("walkthrough-launcher");
    await expect(launcher).toBeVisible();
    await launcher.click();
    await expect(testPage.getByTestId("walkthrough-floating")).toBeVisible({ timeout: 10_000 });
    await expect(range).toBeVisible({ timeout: 15_000 });
  });

  test("discard removes the persisted walkthrough after confirmation", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const session = await seedWalkthroughTask(
      testPage,
      apiClient,
      seedData,
      "walkthrough-basic",
      "5-step tour",
    );
    const card = await openWalkthrough(testPage);
    await expect(session.walkthroughEditorRange()).toBeVisible({ timeout: 15_000 });

    for (let step = 0; step < 3; step++) {
      await card.getByTestId("walkthrough-next").click();
    }
    await expect(card.getByTestId("walkthrough-step-header")).toContainText("Step 4 / 5");

    await testPage.evaluate(() => window.dispatchEvent(new CustomEvent("open-review-dialog")));
    const reviewDialog = testPage.getByRole("dialog", { name: "Review Changes" });
    await expect(reviewDialog).toBeVisible({ timeout: 15_000 });
    await expect(reviewDialog.locator('[data-walkthrough-active="true"]')).toHaveCount(0);
    const reviewProgress = reviewDialog.getByText(/^0 of \d+ files reviewed$/);
    await expect(reviewProgress).toBeVisible({ timeout: 15_000 });
    await dwell(
      testPage,
      600,
      "negative-assertion",
      "asserts the walkthrough behind the dialog never scrolls the review or advances its progress; both checks are absences, so they need the window in which a stray scroll or auto-review would land to elapse first",
    );
    await expect(reviewDialog.getByTestId("review-diff-scroll")).toHaveJSProperty("scrollTop", 0);
    // File discovery may add more diff entries while the dialog is open; the
    // invariant here is that the walkthrough did not mark any of them reviewed.
    await expect(reviewProgress).toHaveText(/^0 of \d+ files reviewed$/);
    await expectWalkthroughBehindDialog(testPage, reviewDialog, [
      { locator: card, name: "walkthrough window" },
      { locator: session.walkthroughLauncher().locator(".."), name: "walkthrough launcher" },
    ]);
    await reviewDialog.getByRole("button", { name: "Close review" }).click();
    await expect(reviewDialog).toBeHidden({ timeout: 15_000 });

    await session.walkthroughLauncher().hover();
    await expect(session.walkthroughDiscardButton()).toBeVisible({ timeout: 5_000 });
    await session.walkthroughDiscardButton().click();
    const discardConfirmation = session.walkthroughDiscardConfirmation();
    await expect(discardConfirmation).toBeVisible();
    await expect(discardConfirmation).toHaveAttribute("role", "dialog");
    await expect(testPage.getByRole("alertdialog")).toHaveCount(0);
    await prCapture.screenshot("desktop-walkthrough-discard-confirmation", {
      caption: "Desktop walkthrough confirms discard in its anchored toolbar",
    });
    const [confirmationZIndex, launcherZIndex] = await Promise.all([
      discardConfirmation.evaluate((element) =>
        Number.parseInt(getComputedStyle(element).zIndex, 10),
      ),
      session
        .walkthroughLauncher()
        .locator("..")
        .evaluate((element) => Number.parseInt(getComputedStyle(element).zIndex, 10)),
    ]);
    expect(confirmationZIndex).toBeGreaterThan(launcherZIndex);
    await discardConfirmation.getByRole("button", { name: "Cancel" }).click();
    await expect(card).toBeVisible();
    await expect(session.walkthroughLauncher()).toHaveCount(1);

    await session.walkthroughLauncher().hover();
    await session.walkthroughDiscardButton().click();
    await expect(session.walkthroughDiscardConfirmation()).toBeVisible();
    await session
      .walkthroughDiscardConfirmation()
      .getByRole("button", { name: "Discard walkthrough" })
      .click();

    await expect(session.walkthroughDiscardConfirmation()).toBeHidden({ timeout: 10_000 });
    await expect(session.walkthroughLauncher()).toHaveCount(0);
    await expect(session.walkthroughFloating()).toHaveCount(0);
    await expect(session.walkthroughEditorRange()).toHaveCount(0);
  });

  test.describe("live walkthrough replacement", () => {
    test.describe.configure({ retries: 0 });

    test("a re-emitted walkthrough replaces the previous one without a page reload", async ({
      testPage,
      apiClient,
      seedData,
    }) => {
      test.setTimeout(180_000);
      const ws = watchWs(testPage);
      const walkthroughStep = await apiClient.createWorkflowStep(
        seedData.workflowId,
        "Walkthrough Re-emission",
        4,
      );
      let taskId: string | undefined;
      try {
        const task = await apiClient.createTaskWithAgent(
          seedData.workspaceId,
          "Walkthrough re-emission",
          seedData.agentProfileId,
          {
            description: "/e2e:walkthrough-reemit",
            workflow_id: seedData.workflowId,
            workflow_step_id: walkthroughStep.id,
            repository_ids: [seedData.repositoryId],
          },
        );
        taskId = task.id;
        const sessionId = task.session_id;
        if (!sessionId) throw new Error("walkthrough task did not start a session");
        await testPage.goto(`/t/${task.id}`);
        const session = new SessionPage(testPage);
        await session.waitForLoad();
        await waitForSessionAgentctlReady(testPage, sessionId, 60_000);
        try {
          await expect(
            session.activeChat().getByText("reemit-first-done", { exact: false }),
          ).toBeVisible({ timeout: 45_000 });
        } catch (error) {
          const [{ messages }, { sessions }] = await Promise.all([
            apiClient.listSessionMessages(sessionId),
            apiClient.listTaskSessions(task.id),
          ]);
          const failedSession = sessions.find((candidate) => candidate.id === sessionId);
          const diagnostic = {
            session: failedSession && {
              id: failedSession.id,
              state: failedSession.state,
              updated_at: failedSession.updated_at,
              agent_execution_id: failedSession.agent_execution_id,
            },
            messages: messages.map((message) => ({
              author_type: message.author_type,
              type: message.type,
              content: message.content,
              created_at: message.created_at,
            })),
          };
          throw new Error(
            `${error instanceof Error ? error.message : String(error)}\n` +
              `First turn server state: ${JSON.stringify(diagnostic)}`,
          );
        }

        const { sessions } = await apiClient.listTaskSessions(task.id);
        const primarySession = sessions.find((candidate) => candidate.is_primary);
        if (!primarySession) throw new Error("walkthrough task has no primary session");
        await waitForSessionState(apiClient, {
          taskId: task.id,
          sessionId: primarySession.id,
          expectedState: "WAITING_FOR_INPUT",
          message: "first walkthrough turn to finish",
          timeout: 45_000,
        });

        const card = await openWalkthrough(testPage);
        await expect(card.getByTestId("walkthrough-step-header")).toContainText("Step 1 / 2");
        await expect(card.getByTestId("walkthrough-step-body")).toContainText("REEMIT_FIRST");
        const generatedAt = card.getByTestId("walkthrough-generated-at");
        const firstGeneration = await generatedAt.getAttribute("datetime");
        expect(firstGeneration).toBeTruthy();
        await card.getByTestId("walkthrough-comment-trigger").click();
        await card.getByRole("textbox").fill("Feedback for the original revision");
        await card.getByRole("button", { name: "Add", exact: true }).click();
        await expect(card.getByTestId("walkthrough-comment")).toHaveCount(1);
        await expect(generatedAt).toHaveAttribute("datetime", firstGeneration!);

        const replacementSaved = ws.waitForEvent("task.walkthrough.updated", {
          timeout: 45_000,
          where: (payload) => payload.task_id === task.id,
        });
        await apiClient.addUserMessage(
          task.id,
          primarySession.id,
          "/e2e:walkthrough-reemit-second",
        );
        const replacementTimestamp = (await replacementSaved).payload.updated_at;
        expect(typeof replacementTimestamp).toBe("string");
        await expect(card.getByTestId("walkthrough-step-header")).toContainText("Step 1 / 3");
        await expect(testPage.getByTestId("walkthrough-launcher")).toHaveCount(1);
        await expect(card.getByTestId("walkthrough-step-body")).toContainText("REEMIT_SECOND");
        await expect(generatedAt).not.toHaveAttribute("datetime", firstGeneration!);
        await expect(generatedAt).toHaveAttribute("datetime", replacementTimestamp as string);
        await expect(card.getByTestId("walkthrough-step-body")).not.toContainText("REEMIT_FIRST");
        await expect(card.getByTestId("walkthrough-comment")).toHaveCount(0);
        await expect(card.getByTestId("walkthrough-comment-trigger")).toContainText("(0)");
        await waitForSessionState(apiClient, {
          taskId: task.id,
          sessionId: primarySession.id,
          expectedState: "WAITING_FOR_INPUT",
          message: "second walkthrough turn to finish",
          timeout: 45_000,
        });
      } finally {
        try {
          if (taskId) await apiClient.deleteTask(taskId);
        } finally {
          await apiClient.deleteWorkflowStep(walkthroughStep.id);
        }
      }
    });
  });
});
