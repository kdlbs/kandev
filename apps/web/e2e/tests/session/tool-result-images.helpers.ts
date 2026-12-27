import { expect, type Page, type TestInfo } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";

export async function checkToolImages(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  info: TestInfo,
  capture: PrAssetCapture,
) {
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    "Tool image delivery",
    seed.agentProfileId,
    {
      description: 'e2e:message("Ready for image fixture.")',
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [seed.repositoryId],
    },
  );
  const ws = watchWs(page);
  try {
    const subscribed = ws.waitForResponse("session.conversation.subscribe", {
      requestWhere: (payload) => payload.session_id === task.session_id,
    });
    await page.goto(`/t/${task.id}`);
    const session = new SessionPage(page);
    await session.waitForLoad();
    await subscribed;
    await session.waitForDirectInput(30_000);
    const delivered = ws.waitForEvent("session.conversation.changed", {
      where: (payload) =>
        payload.session_id === task.session_id &&
        Array.isArray(payload.operations) &&
        payload.operations.some((operation: { message?: { metadata?: Record<string, unknown> } }) =>
          Array.isArray(operation.message?.metadata?.content_blocks),
        ),
    });
    await session.sendMessageViaButton("/e2e:tool-images");
    await delivered;
    const preview = session
      .activeChat()
      .getByRole("button", { name: "Open Agent image", exact: true });
    for (const reload of [false, true]) {
      if (reload) {
        await page.reload();
        await session.waitForLoad();
      }
      await expect(preview).toHaveCount(1, { timeout: 30_000 });
      await expect(preview).toBeVisible();
      await expect
        .poll(() => preview.locator("img").evaluate((img: HTMLImageElement) => img.naturalWidth))
        .toBe(320);
      await expect(
        session.activeChat().getByText("Failed to load preview.", { exact: true }),
      ).toHaveCount(1);
      await expect(session.activeChat()).not.toContainText("iVBORw0KGgo");
      await expect(session.activeChat()).not.toContainText("(empty)");
      await expect(session.activeChat()).toContainText(
        "The generated preview follows this answer.",
      );
    }
    await preview.scrollIntoViewIfNeeded();
    await capture.screenshot("image", {
      caption: "Generated image and unavailable-image notice in task chat",
    });
    await page.screenshot({ path: info.outputPath("image.png") });
    await session
      .activeChat()
      .getByText("Failed to load preview.", { exact: true })
      .scrollIntoViewIfNeeded();
    await capture.screenshot("unavailable", {
      caption: "Unavailable image preserves the successful sibling",
    });
    await preview.scrollIntoViewIfNeeded();
    if (info.project.name === "mobile-chrome") {
      await preview.tap();
    } else {
      await preview.focus();
      await page.keyboard.press("Enter");
    }
    const dialog = page.getByRole("dialog", { name: "Image preview" });
    await expect(dialog).toBeVisible();
    await capture.screenshot("preview", {
      caption: "Generated image in the existing preview dialog",
    });
    await page.screenshot({ path: info.outputPath("preview.png") });
    await dialog.getByRole("button", { name: "Close", exact: true }).click();
    await expect(dialog).toHaveCount(0);
    await expect(preview).toBeFocused();
    expect(
      await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
    ).toBe(true);
  } finally {
    await api.deleteTask(task.id);
  }
}
