import { type Locator, type Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { writeFile } from "node:fs/promises";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { waitForAgentSessionInput } from "./agent-message-comments-helpers";
import {
  startRowFrameProbe,
  stopRowFrameProbe,
  stabilizeTranscriptLayout,
  waitForTranscriptEnd,
  waitForTranscriptOverflow,
  waitForTwoFrames,
} from "./reading-stability-helpers";

async function verifyPhoneFitViewport(
  page: Page,
  dialog: Locator,
  list: Locator,
  group: Locator,
  prCapture: PrAssetCapture,
) {
  const shortViewport = page.viewportSize();
  if (!shortViewport) throw new Error("Quick Chat phone viewport is unavailable");
  await page.setViewportSize({ width: 393, height: 900 });
  await waitForTwoFrames(page);
  await waitForTranscriptOverflow(list);
  await waitForTranscriptEnd(list);
  const row = await group.evaluate((element) => element.closest('[id^="msg-"]')!.id);
  const before = await list.evaluate((element, rowId) => {
    const target = element.querySelector<HTMLElement>(`[id="${CSS.escape(rowId)}"]`);
    if (!target) throw new Error(`Missing fitting Quick Chat activity row ${rowId}`);
    return {
      scrollTop: element.scrollTop,
      documentScrollY: window.scrollY,
      rootTop: element.getBoundingClientRect().top,
      rootBottom: element.getBoundingClientRect().bottom,
      rowTop: target.getBoundingClientRect().top,
    };
  }, row);

  await group.tap();
  await expect(group).toHaveAttribute("aria-expanded", "true");
  const after = await list.evaluate((element, rowId) => {
    const target = element.querySelector<HTMLElement>(`[id="${CSS.escape(rowId)}"]`);
    if (!target) throw new Error(`Missing expanded Quick Chat activity row ${rowId}`);
    const entries = Array.from(target.querySelectorAll<HTMLElement>("[data-activity-entry]"));
    const root = element.getBoundingClientRect();
    return {
      scrollTop: element.scrollTop,
      maxScrollTop: element.scrollHeight - element.clientHeight,
      documentScrollY: window.scrollY,
      rowHeight: target.getBoundingClientRect().height,
      rootTop: root.top,
      rootBottom: root.bottom,
      entries: entries.map((entry) => {
        const bounds = entry.getBoundingClientRect();
        return { top: bounds.top, bottom: bounds.bottom };
      }),
    };
  }, row);
  const composer = dialog.locator(".tiptap.ProseMirror");
  const composerBox = await composer.boundingBox();
  if (!composerBox) throw new Error("Quick Chat phone composer geometry is unavailable");
  const fitsAvailableViewport = after.rowHeight <= after.rootBottom - after.rootTop;
  const revealOverflow = Math.max(0, after.rowHeight - (after.rootBottom - before.rowTop));
  const availableReveal = Math.max(0, after.maxScrollTop - before.scrollTop);
  const expectedReveal = Math.min(availableReveal, revealOverflow);
  const actualReveal = after.scrollTop - before.scrollTop;
  expect(fitsAvailableViewport).toBe(true);
  expect(after.entries).toHaveLength(6);
  expect(after.entries.every((entry) => entry.top >= after.rootTop - 1)).toBe(true);
  expect(after.entries.every((entry) => entry.bottom <= after.rootBottom + 1)).toBe(true);
  expect(
    Math.abs(actualReveal - expectedReveal),
    `Fitting viewport reveal geometry: ${JSON.stringify({
      before,
      after,
      revealOverflow,
      availableReveal,
      expectedReveal,
      actualReveal,
    })}`,
  ).toBeLessThanOrEqual(1);
  expect(Math.abs(after.documentScrollY - before.documentScrollY)).toBeLessThanOrEqual(1);
  expect(after.rootBottom).toBeLessThanOrEqual(composerBox.y + 1);
  await writeFile(
    test.info().outputPath("reveal-group-fit.json"),
    JSON.stringify({
      before,
      after,
      fitsAvailableViewport,
      revealOverflow,
      availableReveal,
      expectedReveal,
      actualReveal,
      composerTop: composerBox.y,
    }),
  );
  await prCapture.screenshot("phone-quick-activity-fitting-expanded", {
    caption: "All six Quick Chat entries fit above the composer on a tall phone viewport",
  });
  await group.tap();
  await expect(group).toHaveAttribute("aria-expanded", "false");
  await page.setViewportSize(shortViewport);
  await waitForTwoFrames(page);
}

// @covers AC-UI-COMPACT-ACTIVITY-003.1 AC-UI-COMPACT-ACTIVITY-003.4 AC-UI-COMPACT-ACTIVITY-003.5 AC-UI-COMPACT-ACTIVITY-002.2
export function quickChatFailureInspection(phone: boolean) {
  test("Quick Chat reveals paired history and both failures at the composer", async ({
    testPage: page,
    apiClient: api,
    seedData: seed,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    const seedHistory = async () => {
      const quickChat = await api.startQuickChat(
        seed.workspaceId,
        seed.agentProfileId,
        "Inspect compact Quick Chat activity",
      );
      await waitForAgentSessionInput(api, quickChat.task_id, quickChat.session_id);
      const turnStartedAt = new Date(Date.now() - 5_000).toISOString();
      await api.seedSessionMessage(quickChat.session_id, {
        type: "message",
        content: "Reviewing the recent command history.",
        newTurn: true,
        turnStartedAt,
      });
      for (let index = 1; index <= 10; index++) {
        await api.seedSessionMessage(quickChat.session_id, {
          type: "message",
          content: [
            `Review context ${index}`,
            "The command ran in the workspace.",
            "Its output is available in the log.",
            "Check the result before continuing.",
          ].join("  \n"),
        });
      }
      const seedShell = ({
        id,
        command,
        exitCode,
        status = "complete",
        toolCallId = `tool-${id}`,
        stdout,
      }: {
        id: string;
        command: string;
        exitCode: number;
        status?: string;
        toolCallId?: string;
        stdout?: string;
      }) =>
        api.seedSessionMessage(quickChat.session_id, {
          type: "tool_execute",
          content: command,
          metadata: {
            status,
            tool_call_id: toolCallId,
            normalized: {
              shell_exec: {
                command,
                work_dir: "/workspace",
                output: {
                  exit_code: exitCode,
                  has_output: Boolean(stdout),
                  stdout_bytes: stdout?.length ?? 0,
                  stderr_bytes: 0,
                  stdout,
                },
              },
            },
          },
        });
      await seedShell({ id: "doctor-1", command: "tool doctor --json", exitCode: 1 });
      await seedShell({ id: "doctor-2", command: "tool doctor --repair", exitCode: 2 });
      await api.seedSessionMessage(quickChat.session_id, {
        type: "tool_read",
        content: "Read README.md",
        metadata: {
          status: "complete",
          tool_call_id: "tool-read-readme",
          normalized: {
            read_file: {
              file_path: "README.md",
              output: { content: "Quick Chat guide", line_count: 1 },
            },
          },
        },
      });
      await api.seedSessionMessage(quickChat.session_id, {
        type: "tool_search",
        content: "Search for compact activity",
        metadata: { status: "complete", tool_call_id: "tool-search-activity" },
      });
      const pairPrefix = JSON.stringify(quickChat.session_id);
      const pairCommand = "mkdir -p tmp/activity";
      await seedShell({
        id: "pair-execution",
        command: pairCommand,
        exitCode: 0,
        toolCallId: `${pairPrefix}:exec-pair`,
      });
      const terminal = await seedShell({
        id: "pair-terminal",
        command: pairCommand,
        exitCode: 0,
        toolCallId: `${pairPrefix}:terminal:exec-pair`,
        stdout: "paired terminal output",
      });
      const edit = await api.seedSessionMessage(quickChat.session_id, {
        type: "tool_edit",
        content: "Edit README.md",
        metadata: {
          status: "complete",
          tool_call_id: "tool-edit-readme",
          title: "Edit README.md",
          normalized: {
            modify_file: { file_path: "README.md", omitted: true },
          },
        },
      });
      return { terminal, edit, pairCommand };
    };
    const { terminal, edit, pairCommand } = await seedHistory();

    const openQuickChat = async () => {
      if (phone) await page.setViewportSize({ width: 568, height: 320 });
      await page.goto("/");
      await page.waitForLoadState("networkidle");
      if (phone) {
        await page.getByTestId("app-nav-trigger").tap();
        await page.getByTestId("mobile-quick-chat-button").tap();
      } else {
        const modifier = process.platform === "darwin" ? "Meta" : "Control";
        await page.keyboard.press(`${modifier}+Shift+q`);
      }
      const dialog = page.getByRole("dialog", { name: "Quick Chat" });
      await expect(dialog).toBeVisible({ timeout: 15_000 });
      await expect(dialog.getByTestId("quick-chat-messages")).toBeVisible();
      await expect(dialog.locator(".tiptap.ProseMirror")).toBeVisible({ timeout: 30_000 });
      const list = dialog.getByTestId("quick-chat-messages").locator(".chat-message-list");
      const group = dialog.getByTestId("activity-toggle").filter({ hasText: "6 tool calls" });
      return { dialog, list, group };
    };
    const { dialog, list, group } = await openQuickChat();
    const outputRequests: string[] = [];
    page.on("request", (request) => {
      if (request.url().endsWith("/shell-output")) outputRequests.push(request.url());
    });
    const verifyFailureHistory = async () => {
      await expect(group).toHaveAttribute("aria-expanded", "false");
      await expect(group).not.toContainText("2 failed");
      await expect(dialog.getByTestId("activity-command")).toHaveCount(0);
      await waitForTranscriptOverflow(list);
      await waitForTranscriptEnd(list);
      await expect(group).toBeInViewport();
      if (phone) expect((await group.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await prCapture.screenshot(phone ? "phone-quick-activity" : "desktop-quick-activity", {
        caption: "Quick Chat compact activity before inspection",
      });
      if (phone) await verifyPhoneFitViewport(page, dialog, list, group, prCapture);

      const row = await group.evaluate((element) => element.closest('[id^="msg-"]')!.id);
      if (!phone) {
        await group.click();
        await expect(group).toBeFocused();
        await group.press("Enter");
        await expect(group).toHaveAttribute("aria-expanded", "false");
      }
      // Settle the viewport resize and any automatic scroll before measuring the tap.
      await group.scrollIntoViewIfNeeded();
      await stabilizeTranscriptLayout(page, list, 500);
      const before = await list.evaluate((element, rowId) => {
        const target = element.querySelector<HTMLElement>(`[id="${CSS.escape(rowId)}"]`);
        if (!target) throw new Error(`Missing activity row ${rowId}`);
        return {
          scrollTop: element.scrollTop,
          rootTop: element.getBoundingClientRect().top,
          rootBottom: element.getBoundingClientRect().bottom,
          rowTop: target.getBoundingClientRect().top,
          documentScrollY: window.scrollY,
        };
      }, row);
      await startRowFrameProbe(list, row);
      await (phone ? group.tap() : group.press("Enter"));
      await expect(group).toHaveAttribute("aria-expanded", "true");
      const entries = dialog.locator("[data-activity-entry]");
      await expect(entries).toHaveCount(6);
      await expect(group).not.toContainText("2 failed");
      await expect(
        dialog.locator(`[data-activity-entry="${edit.messageId}"]`).getByLabel("Completed"),
      ).toHaveCount(1);
      await expect(dialog.getByTestId("tool-execute-exit-code")).toHaveCount(2);
      await expect(
        dialog.getByTestId("tool-execute-command").filter({ hasText: "tool doctor --json" }),
      ).toBeVisible();
      await expect(
        dialog.getByTestId("tool-execute-command").filter({ hasText: "tool doctor --repair" }),
      ).toBeVisible();
      await expect(dialog.getByLabel("Command failed")).toHaveCount(2);
      await stabilizeTranscriptLayout(page, list);
      const after = await list.evaluate((element, rowId) => {
        const target = element.querySelector<HTMLElement>(`[id="${CSS.escape(rowId)}"]`);
        if (!target) throw new Error(`Missing expanded activity row ${rowId}`);
        const renderedEntries = target.querySelectorAll<HTMLElement>("[data-activity-entry]");
        const first = renderedEntries.item(0);
        const last = renderedEntries.item(renderedEntries.length - 1);
        const header = target.querySelector<HTMLElement>('[data-testid="activity-toggle"]');
        return {
          scrollTop: element.scrollTop,
          maxScrollTop: element.scrollHeight - element.clientHeight,
          rootTop: element.getBoundingClientRect().top,
          rowHeight: target.getBoundingClientRect().height,
          headerTop: header?.getBoundingClientRect().top ?? Number.NaN,
          firstEntryTop: first?.getBoundingClientRect().top ?? Number.NEGATIVE_INFINITY,
          lastEntryBottom: last?.getBoundingClientRect().bottom ?? Number.POSITIVE_INFINITY,
          rootBottom: element.getBoundingClientRect().bottom,
          documentScrollY: window.scrollY,
        };
      }, row);
      const revealOverflow = Math.max(0, after.rowHeight - (before.rootBottom - before.rowTop));
      const availableReveal = Math.max(0, after.maxScrollTop - before.scrollTop);
      const expectedReveal = Math.min(availableReveal, revealOverflow);
      const actualReveal = after.scrollTop - before.scrollTop;
      const fitsAvailableViewport = after.rowHeight <= after.rootBottom - after.rootTop;
      expect(Math.abs(actualReveal - expectedReveal)).toBeLessThanOrEqual(1);
      expect(after.lastEntryBottom).toBeLessThanOrEqual(after.rootBottom + 1);
      expect(Math.abs(after.documentScrollY - before.documentScrollY)).toBeLessThanOrEqual(1);
      expect(fitsAvailableViewport).toBe(!phone);
      if (fitsAvailableViewport) {
        expect(after.firstEntryTop).toBeGreaterThanOrEqual(after.rootTop - 1);
      }
      const frames = await stopRowFrameProbe(page);
      expect(
        Math.abs(frames.maxDisplacement - expectedReveal),
        JSON.stringify({ before, after, expectedReveal, frames }),
      ).toBeLessThanOrEqual(1);
      const composerBox = await dialog.locator(".tiptap.ProseMirror").boundingBox();
      if (!composerBox) throw new Error("Quick Chat composer geometry is unavailable");
      expect(after.rootBottom).toBeLessThanOrEqual(composerBox.y + 1);
      await writeFile(
        test.info().outputPath("reveal-group-end.json"),
        JSON.stringify({
          before,
          after,
          revealOverflow,
          availableReveal,
          expectedReveal,
          actualReveal,
          fitsAvailableViewport,
          composerTop: composerBox.y,
          frameProbe: frames,
        }),
      );
      await prCapture.screenshot(
        phone ? "phone-quick-activity-expanded" : "desktop-quick-activity-expanded",
        {
          caption: "Quick Chat failure details and the group bottom above the composer",
        },
      );
      await dialog.getByTestId("tool-execute-command").first().scrollIntoViewIfNeeded();
      await stabilizeTranscriptLayout(page, list, 500);
      const surface = phone ? "phone" : "desktop";
      await prCapture.screenshot(`${surface}-quick-failure-details`, {
        caption: "Both failed commands and their exit codes in Quick Chat history",
      });
      await page.emulateMedia({ reducedMotion: "reduce" });
      await waitForTwoFrames(page);
      await prCapture.screenshot(`${surface}-quick-reduced-motion`, {
        caption: "Quick Chat failure details remain readable with reduced motion",
      });
      await page.emulateMedia({ reducedMotion: "no-preference" });
      await waitForTwoFrames(page);
    };
    await verifyFailureHistory();

    const verifyPairedOutput = async () => {
      const pair = dialog.getByTestId("activity-command").filter({ hasText: pairCommand });
      await pair.scrollIntoViewIfNeeded();
      await stabilizeTranscriptLayout(page, list, 500);
      const pairBefore = await pair.boundingBox();
      if (!pairBefore) throw new Error("Paired command geometry is unavailable");
      await (phone ? pair.tap() : pair.click());
      await expect(dialog.getByRole("button", { name: "Show command output" })).toBeVisible();
      await stabilizeTranscriptLayout(page, list, 500);
      const pairAfter = await pair.boundingBox();
      if (!pairAfter) throw new Error("Expanded paired command geometry is unavailable");
      expect(Math.abs(pairAfter.y - pairBefore.y)).toBeLessThanOrEqual(1);
      expect(outputRequests).toHaveLength(0);
      const outputToggle = dialog.getByRole("button", { name: /command output/ });
      await outputToggle.scrollIntoViewIfNeeded();
      await stabilizeTranscriptLayout(page, list, 500);
      const outputBefore = await outputToggle.boundingBox();
      if (!outputBefore) throw new Error("Paired output toggle geometry is unavailable");
      const outputResponse = page.waitForResponse((response) =>
        response.url().endsWith(`/messages/${terminal.messageId}/shell-output`),
      );
      await (phone ? outputToggle.tap() : outputToggle.click());
      await outputResponse;
      await expect(dialog.getByTestId("tool-execute-output")).toContainText(
        "paired terminal output",
      );
      await stabilizeTranscriptLayout(page, list, 500);
      const outputAfter = await outputToggle.boundingBox();
      if (!outputAfter) throw new Error("Expanded paired output geometry is unavailable");
      expect(Math.abs(outputAfter.y - outputBefore.y)).toBeLessThanOrEqual(1);
      await writeFile(
        test.info().outputPath("nested-inspection.json"),
        JSON.stringify({ pairBefore, pairAfter, outputBefore, outputAfter }),
      );
      expect(outputRequests).toHaveLength(1);
      expect(outputRequests[0]).toContain(`/messages/${terminal.messageId}/shell-output`);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
        true,
      );
    };
    await verifyPairedOutput();

    const verifyPseudoLocale = async () => {
      await page.context().addCookies([
        {
          name: "kandev_locale",
          value: "pseudo",
          url: new URL(page.url()).origin,
          sameSite: "Lax",
        },
      ]);
      await page.goto("/");
      await expect(page.locator("html")).toHaveAttribute("lang", "pseudo");
      if (phone) {
        await page.getByTestId("app-nav-trigger").tap();
        await page.getByTestId("mobile-quick-chat-button").tap();
      } else {
        const launcher = page.getByTestId("sidebar-quick-chat-shortcut");
        await expect(launcher).toBeVisible();
        await launcher.click();
      }
      const pseudoChat = page.getByTestId("quick-chat-content");
      await expect(pseudoChat).toBeVisible();
      const translatedSummary = pseudoChat.getByTestId("activity-description");
      await expect(translatedSummary).toContainText(/[À-ɏ]/);
      expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
        true,
      );
    };
    await verifyPseudoLocale();
  });
}
