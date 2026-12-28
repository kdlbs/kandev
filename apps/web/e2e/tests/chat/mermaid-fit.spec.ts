import { expect, type Locator } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import {
  CHAINED_LABEL_MERMAID_MESSAGE,
  expectChainedMermaidDiagram,
  expectMermaidMessageUnchanged,
  expectMermaidRecovery,
  expectMermaidDiagramFitsViewport,
  expectFullDiagramHeight,
  GLUED_MERMAID_MESSAGE,
  seedTaskWithWideMermaidMessage,
  TALL_MERMAID_MESSAGE,
  WIDE_PLAN_MERMAID,
} from "./mermaid-fit-helpers";
import { waitForTranscriptEnd } from "./reading-stability-helpers";

async function expectZoomInsideFrame(region: Locator) {
  await region.scrollIntoViewIfNeeded();
  const box = await region.boundingBox();
  if (!box) throw new Error("Missing diagram viewport");
  const svg = region.locator("svg").first();
  const width = () => svg.evaluate((el) => el.getBoundingClientRect().width);
  const initialWidth = await width();
  const pageScale = () => region.page().evaluate(() => window.visualViewport?.scale);
  const initialPageScale = await pageScale();
  const cdp = await region.page().context().newCDPSession(region.page());
  try {
    await cdp.send("Input.synthesizePinchGesture", {
      x: box.x + box.width / 2,
      y: box.y + box.height / 2,
      scaleFactor: 1.5,
      gestureSourceType: "mouse",
    });
    await expect.poll(width).toBeGreaterThan(initialWidth);
    const zoomedFrame = await region.boundingBox();
    expect(zoomedFrame?.height).toBeCloseTo(box.height, 0);
    expect(zoomedFrame?.width).toBeCloseTo(box.width, 0);
    expect(await pageScale()).toBe(initialPageScale);
  } finally {
    await cdp.detach();
  }
}

async function expectManualResize(frame: Locator) {
  const grip = frame.getByRole("separator");
  await grip.scrollIntoViewIfNeeded();
  const box = await grip.boundingBox();
  if (!box) throw new Error("Missing diagram resize grip");
  const height = () => frame.evaluate((el) => el.getBoundingClientRect().height);
  const width = () =>
    frame
      .locator("svg")
      .first()
      .evaluate((el) => el.getBoundingClientRect().width);
  const initial = await height();
  const art = await width();
  const mouse = frame.page().mouse;
  await mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  await mouse.down();
  await mouse.move(box.x + box.width / 2, box.y + box.height / 2 + 80);
  await mouse.up();
  expect(await height()).toBeCloseTo(initial + 80, 0);
  await grip.press("ArrowDown");
  expect(await height()).toBeCloseTo(initial + 96, 0);
  expect(await width()).toBe(art);
  await grip.press("Enter");
  expect(await height()).toBeCloseTo(initial, 0);
}

async function expectShrinkAndReset(region: Locator) {
  const grip = region.locator("..").getByRole("separator");
  const overflow = () => region.evaluate((el) => el.scrollHeight - el.clientHeight);
  await grip.press("ArrowUp");
  await expect.poll(overflow).toBeGreaterThan(1);
  await grip.press("Enter");
  await expectFullDiagramHeight(region);
}

test.describe("Mermaid diagram fit", () => {
  test("fits wide diagrams and confines trackpad zoom to the diagram", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const { session, taskId } = await seedTaskWithWideMermaidMessage(
      testPage,
      apiClient,
      seedData,
      "Mermaid Fit Desktop",
    );

    await expectMermaidDiagramFitsViewport(session);

    const region = session.activeChat().locator(".mermaid-scroll-region").last();
    await expectZoomInsideFrame(region);
    await expectManualResize(region.locator(".."));

    await apiClient.wsRequest("task.plan.create", {
      task_id: taskId,
      title: "Plan diagram",
      content: ["```mermaid", "flowchart LR", "A --> B", "```"].join("\n"),
    });
    if (!(await session.planPanel.isVisible())) await session.togglePlanMode();
    const planRegion = session.planPanel.locator(".mermaid-container").first();
    await expect(planRegion.locator("div svg").first()).toBeVisible();
    const planWidth = await planRegion.evaluate((el) => {
      const parent = el.parentElement!;
      const style = getComputedStyle(parent);
      return parent.clientWidth - parseFloat(style.paddingLeft) - parseFloat(style.paddingRight);
    });
    await expect
      .poll(() => planRegion.getByRole("separator").evaluate((el) => el.clientWidth))
      .toBeCloseTo(planWidth, 0);
    await expectZoomInsideFrame(planRegion);
    const revisions = () => apiClient.wsRequest("task.plan.revisions.list", { task_id: taskId });
    const before = await revisions();
    const content = (await apiClient.getTaskPlan(taskId))?.content;
    await expectManualResize(planRegion);
    expect((await apiClient.getTaskPlan(taskId))?.content).toBe(content);
    expect(await revisions()).toEqual(before);
  });

  // @covers AC-UI-MERMAID-RENDERING-004.4
  test("shows tall diagrams at full height in chat and plans", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);
    const { session, taskId } = await seedTaskWithWideMermaidMessage(
      testPage,
      apiClient,
      seedData,
      "Mermaid Full Height",
      TALL_MERMAID_MESSAGE,
    );
    const region = session.activeChat().locator(".mermaid-scroll-region").last();
    await expectFullDiagramHeight(region);
    const viewportHeight = await testPage.evaluate(() => innerHeight);
    expect((await region.boundingBox())!.height).toBeGreaterThan(viewportHeight / 2);
    await waitForTranscriptEnd(session.activeChat().locator(".chat-message-list"));
    await region.screenshot({ path: test.info().outputPath("desktop-chat.png") });
    await expectShrinkAndReset(region);

    await apiClient.wsRequest("task.plan.create", {
      task_id: taskId,
      title: "Tall and wide diagrams",
      content: [TALL_MERMAID_MESSAGE, WIDE_PLAN_MERMAID].join("\n\n"),
    });
    if (!(await session.planPanel.isVisible())) await session.togglePlanMode();
    const frames = session.planPanel.locator(".mermaid-container");
    await expect(frames).toHaveCount(2);
    const planRegion = (index: number) =>
      frames.nth(index).locator("div:has(+ .mermaid-frame-grip)");
    await expectFullDiagramHeight(planRegion(0));
    await expectFullDiagramHeight(planRegion(1));
    expect(await planRegion(1).evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true);
    await frames.nth(1).screenshot({ path: test.info().outputPath("desktop-plan-wide.png") });
    await frames.nth(0).screenshot({ path: test.info().outputPath("desktop-plan.png") });
    await expectShrinkAndReset(planRegion(0));
  });

  // @covers AC-UI-MERMAID-RENDERING-005.2
  test("keeps completed Gantt labels readable in dark mode", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    await testPage.emulateMedia({ colorScheme: "dark" });
    const message = [
      "```mermaid",
      "gantt",
      "    dateFormat YYYY-MM-DD",
      "    Complete :done, complete, 2026-01-01, 20d",
      "    Follow up :next, after complete, 2d",
      "```",
    ].join("\n");
    const { session } = await seedTaskWithWideMermaidMessage(
      testPage,
      apiClient,
      seedData,
      "Mermaid Gantt Contrast",
      message,
    );
    const diagram = session.activeChat().locator(".mermaid-block");
    const label = diagram.locator("text.taskText.doneText0", { hasText: "Complete" });
    await expect(label).toBeVisible();
    await expect(label).toHaveCSS("fill", "rgb(225, 246, 252)");
    await expect(diagram.locator("rect.done0")).toHaveCSS("fill", "rgb(39, 54, 70)");
  });

  // @covers AC-UI-MERMAID-RENDERING-001.2, AC-UI-MERMAID-RENDERING-001.5
  test("preserves chained edge labels in chat and task plans", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const { session, sessionId, taskId } = await seedTaskWithWideMermaidMessage(
      testPage,
      apiClient,
      seedData,
      "Mermaid Chained Labels Desktop",
      CHAINED_LABEL_MERMAID_MESSAGE,
    );

    await expectChainedMermaidDiagram(session.activeChat().locator(".mermaid-block"));
    await expectMermaidMessageUnchanged(apiClient, sessionId, CHAINED_LABEL_MERMAID_MESSAGE);

    await apiClient.wsRequest("task.plan.create", {
      task_id: taskId,
      title: "Chained labels plan",
      content: CHAINED_LABEL_MERMAID_MESSAGE,
    });
    if (!(await session.planPanel.isVisible())) await session.togglePlanMode();
    await expectChainedMermaidDiagram(session.planPanel.locator(".mermaid-container"));
    expect((await apiClient.getTaskPlan(taskId))?.content).toBe(CHAINED_LABEL_MERMAID_MESSAGE);
  });

  // @covers AC-UI-MERMAID-RENDERING-002.4, AC-UI-MERMAID-RENDERING-002.5
  test("separates glued prose and preserves the saved message after reload", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(90_000);

    const seeded = await seedTaskWithWideMermaidMessage(
      testPage,
      apiClient,
      seedData,
      "Mermaid Fence Recovery Desktop",
      GLUED_MERMAID_MESSAGE,
    );

    await expectMermaidRecovery(seeded.session);
    await expectMermaidMessageUnchanged(apiClient, seeded.sessionId, GLUED_MERMAID_MESSAGE);

    await testPage.reload();
    await seeded.session.waitForLoad();
    await expectMermaidRecovery(seeded.session);
    await expectMermaidMessageUnchanged(apiClient, seeded.sessionId, GLUED_MERMAID_MESSAGE);
  });
});
