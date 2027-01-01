import { expect, type Locator, type Page, type TestInfo } from "@playwright/test";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import { touchDrag } from "../chat/question-image-review-helpers";

const SINGLE_IMAGE_NAME = "Open Agent image 1 of 1";
const BATCH_TOTAL = 4;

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
      .getByRole("button", { name: SINGLE_IMAGE_NAME, exact: true });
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
      const unavailable = session
        .activeChat()
        .getByText("Failed to load preview.", { exact: true });
      await expect(unavailable).toHaveCount(1);
      const [previewBox, unavailableBox] = await Promise.all([
        preview.boundingBox(),
        unavailable.locator("xpath=..").boundingBox(),
      ]);
      expect(previewBox).not.toBeNull();
      expect(unavailableBox).not.toBeNull();
      expect(previewBox!.width).toBeCloseTo(unavailableBox!.width, 0);
      expect(previewBox!.height).toBeCloseTo(unavailableBox!.height, 0);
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
    await expect(dialog.getByTestId("question-image-counter")).toHaveCount(0);
    await expect(dialog.getByRole("button", { name: "Previous image", exact: true })).toHaveCount(
      0,
    );
    await expect(dialog.getByRole("button", { name: "Next image", exact: true })).toHaveCount(0);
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

type StripLayout = {
  counts: number[];
  tiles: Array<{ dx: number; dy: number; width: number; height: number }>;
};

async function readStripLayout(chat: Locator): Promise<StripLayout> {
  const strips = chat.getByTestId("agent-image-strip");
  const stripCount = await strips.count();
  const counts: number[] = [];
  const tiles: Array<{ x: number; y: number; width: number; height: number }> = [];
  let tileNumber = 1;
  for (let stripIndex = 0; stripIndex < stripCount; stripIndex++) {
    const buttons = strips.nth(stripIndex).getByRole("button");
    const count = await buttons.count();
    counts.push(count);
    for (let tileIndex = 0; tileIndex < count; tileIndex++) {
      await expect(buttons.nth(tileIndex)).toHaveAccessibleName(
        `Open Agent image ${tileNumber} of ${BATCH_TOTAL}`,
      );
      const box = await buttons.nth(tileIndex).boundingBox();
      expect(box, `strip ${stripIndex} tile ${tileIndex} has bounds`).not.toBeNull();
      tiles.push(box!);
      tileNumber++;
    }
  }
  expect(tileNumber - 1).toBe(BATCH_TOTAL);
  const origin = tiles[0];
  return {
    counts,
    tiles: tiles.map((tile) => ({
      dx: Math.round(tile.x - origin.x),
      dy: Math.round(tile.y - origin.y),
      width: Math.round(tile.width),
      height: Math.round(tile.height),
    })),
  };
}

function expectStripLayout(layout: StripLayout, mobile: boolean) {
  expect(layout.counts).toEqual([3, 1]);
  expect(layout.tiles).toHaveLength(4);
  const firstLine = layout.tiles.slice(0, 3);
  expect(new Set(firstLine.map((tile) => tile.dy)).size).toBe(1);
  expect(firstLine[1].dx).toBeGreaterThan(firstLine[0].dx);
  expect(firstLine[2].dx).toBeGreaterThan(firstLine[1].dx);
  expect(layout.tiles[3].dy).toBeGreaterThan(0);
  const expectedWidth = mobile ? 104 : 144;
  const expectedHeight = mobile ? 72 : 96;
  for (const tile of layout.tiles) {
    expect(tile.width).toBe(expectedWidth);
    expect(tile.height).toBe(expectedHeight);
    expect(tile.height).toBeLessThanOrEqual(96);
    expect(tile.width).toBeGreaterThanOrEqual(44);
    expect(tile.height).toBeGreaterThanOrEqual(44);
  }
}

async function expectNoHorizontalOverflow(page: Page, chat: Locator) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(
    true,
  );
  expect(
    await chat.locator("[data-chat-content]").evaluate((element) => {
      return element.scrollWidth <= element.clientWidth;
    }),
  ).toBe(true);
}

export async function checkToolImageBatch(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  info: TestInfo,
  capture: PrAssetCapture,
) {
  const task = await api.createTaskWithAgent(
    seed.workspaceId,
    "Tool image batch strips",
    seed.agentProfileId,
    {
      description: 'e2e:message("Ready for image batch.")',
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [seed.repositoryId],
    },
  );
  const mobile = info.project.name === "mobile-chrome";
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
    const completed = ws.waitForEvent("session.turn.completed", {
      where: (payload) => payload.session_id === task.session_id,
    });
    await session.sendMessageViaButton("/e2e:tool-image-batch");
    await completed;

    const chat = session.activeChat();
    await expect(chat.getByTestId("agent-image-strip")).toHaveCount(2);
    const liveLayout = await readStripLayout(chat);
    expectStripLayout(liveLayout, mobile);
    await expectNoHorizontalOverflow(page, chat);
    await capture.screenshot("strip", {
      caption: mobile
        ? "Phone image strip stays inside the conversation width"
        : "Adjacent image-only messages share a strip; a tool call starts a new strip",
    });
    await page.screenshot({ path: info.outputPath("strip.png") });

    await page.reload();
    await session.waitForLoad();
    await expect(chat.getByTestId("agent-image-strip")).toHaveCount(2);
    const reloadedLayout = await readStripLayout(chat);
    expect(reloadedLayout).toEqual(liveLayout);
    expectStripLayout(reloadedLayout, mobile);
    await expectNoHorizontalOverflow(page, chat);

    const tile3 = chat.getByRole("button", {
      name: `Open Agent image 3 of ${BATCH_TOTAL}`,
      exact: true,
    });
    const tile4 = chat.getByRole("button", {
      name: `Open Agent image 4 of ${BATCH_TOTAL}`,
      exact: true,
    });
    await expect(tile3).toHaveCount(1);
    await expect(tile4).toHaveCount(1);
    const tile3Source = await tile3.locator("img").getAttribute("src");
    const tile4Source = await tile4.locator("img").getAttribute("src");
    await tile3.scrollIntoViewIfNeeded();
    const scroller = chat.locator(".chat-message-list");
    const scrollTopBefore = await scroller.evaluate((element) => element.scrollTop);
    if (mobile) {
      await tile3.tap();
    } else {
      await tile3.focus();
      await page.keyboard.press("Enter");
    }
    const dialog = page.getByRole("dialog", { name: "Image preview" });
    await expect(dialog).toBeVisible();
    const counter = dialog.getByTestId("question-image-counter");
    const previous = dialog.getByTestId("question-image-previous");
    const next = dialog.getByTestId("question-image-next");
    await expect(counter).toHaveText("3 of 4");
    await expect(previous).toBeEnabled();
    await expect(next).toBeEnabled();
    await expect(dialog.getByRole("img")).toHaveAttribute("src", tile3Source!);

    if (mobile) {
      const canvas = dialog.getByRole("region", { name: "Image inspection" });
      const box = (await canvas.boundingBox())!;
      await touchDrag(page, canvas, box.x + 40);
    } else {
      await dialog.press("ArrowRight");
    }
    await expect(counter).toHaveText("4 of 4");
    await expect(previous).toBeEnabled();
    await expect(next).toBeDisabled();
    await expect(dialog.getByRole("img")).toHaveAttribute("src", tile4Source!);

    if (mobile) {
      const canvas = dialog.getByRole("region", { name: "Image inspection" });
      const box = (await canvas.boundingBox())!;
      await touchDrag(page, canvas, box.x + 40);
    } else {
      await dialog.press("ArrowRight");
    }
    await expect(counter).toHaveText("4 of 4");
    await expect(next).toBeDisabled();
    await expect(dialog.getByRole("img")).toHaveAttribute("src", tile4Source!);

    if (!mobile) {
      // Using the handle up to the end must leave the arrow keys working.
      await page.keyboard.press("ArrowLeft");
      await next.focus();
      await page.keyboard.press("Enter");
      await expect(next).toBeFocused();
      await expect(next).toBeDisabled();
      await page.keyboard.press("ArrowLeft");
      await expect(counter).toHaveText("3 of 4");
      await page.keyboard.press("ArrowRight");
      await expect(counter).toHaveText("4 of 4");
    }

    if (mobile) {
      for (const handle of [previous, next]) {
        const box = await handle.boundingBox();
        expect(box).not.toBeNull();
        expect(box!.width).toBeGreaterThanOrEqual(44);
        expect(box!.height).toBeGreaterThanOrEqual(44);
      }
    }
    await capture.screenshot("preview", {
      caption: mobile
        ? "Phone preview at the last image, with the counter and no Next control"
        : "Preview at the last image, with the counter and no Next control",
    });
    await page.screenshot({ path: info.outputPath("preview.png") });

    const close = dialog.getByRole("button", { name: "Close", exact: true });
    if (mobile) {
      await close.tap();
    } else {
      await close.click();
    }
    await expect(dialog).toHaveCount(0);
    await expect(tile3).toBeFocused();
    const scrollTopAfter = await scroller.evaluate((element) => element.scrollTop);
    expect(Math.abs(scrollTopAfter - scrollTopBefore)).toBeLessThanOrEqual(1);
  } finally {
    await api.deleteTask(task.id);
  }
}
