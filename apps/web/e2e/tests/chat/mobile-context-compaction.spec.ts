import { randomUUID } from "node:crypto";
import path from "node:path";
import { writeFile } from "node:fs/promises";
import { test, expect } from "../../fixtures/test-base";
import {
  contextCompactionAlignment,
  openActiveContextCompactionScenario,
  openContextCompactionScenario,
} from "./context-compaction-helpers";
import { waitForTwoFrames } from "./reading-stability-helpers";

test.describe("Mobile ACP context compaction", () => {
  test.describe.configure({ retries: 0, timeout: 90_000 });

  test("keeps compaction details reachable by touch without horizontal overflow", async ({
    testPage,
    apiClient,
    seedData,
  }, testInfo) => {
    test.skip(testInfo.project.name !== "mobile-chrome", "phone context compaction row");
    const { session } = await openContextCompactionScenario(
      testPage,
      apiClient,
      seedData,
      "Context compaction mobile",
    );
    const card = session.chat.getByTestId("context-compaction-message").nth(0);
    const expand = card.getByRole("button", { name: "Show compaction summary" });
    await expect(expand).toBeVisible();
    const hitBox = await expand.boundingBox();
    expect(hitBox).toBeTruthy();
    expect(hitBox!.height).toBeGreaterThanOrEqual(44);
    expect(hitBox!.x).toBeGreaterThanOrEqual(0);

    await expand.tap();
    await expect(card.getByTestId("context-compaction-summary")).toContainText(
      "Keep the delivery cursor stable.",
    );
    await expect(card.getByTestId("context-compaction-trigger")).toBeVisible();
    await expect(card.getByTestId("context-compaction-duration")).toBeVisible();
    const status = card.getByTestId("context-compaction-status");
    const tokenCounts = card.getByTestId("context-compaction-token-counts");
    await expect(status).toBeVisible();
    await expect(tokenCounts).toBeVisible();
    const metadataDoesNotOverlap = await card.evaluate((element) => {
      const status = element.querySelector('[data-testid="context-compaction-status"]');
      const tokenCounts = element.querySelector('[data-testid="context-compaction-token-counts"]');
      if (!status || !tokenCounts) return false;
      const statusBox = status.getBoundingClientRect();
      const tokenCountBox = tokenCounts.getBoundingClientRect();
      const separatedVertically =
        tokenCountBox.top >= statusBox.bottom - 1 || statusBox.top >= tokenCountBox.bottom - 1;
      const separatedHorizontally =
        tokenCountBox.left >= statusBox.right - 1 || statusBox.left >= tokenCountBox.right - 1;
      return separatedVertically || separatedHorizontally;
    });
    expect(metadataDoesNotOverlap).toBe(true);

    const viewport = testPage.viewportSize();
    if (!viewport) throw new Error("mobile viewport size is unavailable");
    const documentWidth = await testPage.evaluate(() => document.documentElement.scrollWidth);
    expect(documentWidth).toBeLessThanOrEqual(viewport.width);
  });

  test("centers the active grid in normal and reduced motion before settling", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }, testInfo) => {
    test.skip(testInfo.project.name !== "mobile-chrome", "phone context compaction row");
    const releaseFile = path.join(backend.tmpDir, randomUUID());
    try {
      const { session } = await openActiveContextCompactionScenario(
        testPage,
        apiClient,
        seedData,
        "Active context compaction mobile",
        releaseFile,
      );
      const card = session.chat.getByTestId("context-compaction-message");
      await testPage.evaluate(() => document.fonts.ready.then(() => true));
      const normal = await contextCompactionAlignment(card);
      expect(normal.delta, JSON.stringify(normal)).toBeLessThanOrEqual(1);
      await prCapture.screenshot("phone-compaction-active", {
        caption: "The phone compaction spinner is centered with its label",
      });

      await testPage.emulateMedia({ reducedMotion: "reduce" });
      await waitForTwoFrames(testPage);
      const reduced = await contextCompactionAlignment(card);
      expect(reduced.delta, JSON.stringify(reduced)).toBeLessThanOrEqual(1);
      expect(reduced.animationNames).toEqual(Array(9).fill("none"));
      await prCapture.screenshot("phone-compaction-reduced-motion", {
        caption: "Reduced motion keeps the phone compaction indicator static and aligned",
      });
      await writeFile(
        testInfo.outputPath("compaction-alignment.json"),
        JSON.stringify({ normal, reduced }),
      );

      await writeFile(releaseFile, "release");
      await session.waitForChatIdle({ timeout: 30_000 });
      await expect(card.getByTestId("context-compaction-status")).toHaveText("Context compacted");
      await expect(card.getByTestId("context-compaction-active-indicator")).toHaveCount(0);
      await expect(card.getByTestId("context-compaction-token-counts")).toContainText("31,300");
      await expect(card.getByTestId("context-compaction-trigger")).toHaveText("manual");
      await expect(card.getByTestId("context-compaction-duration")).toHaveText("26.8s");
      await prCapture.screenshot("phone-compaction-settled", {
        caption: "Settled phone compaction keeps its outcome and metadata",
      });
    } finally {
      await writeFile(releaseFile, "release");
    }
  });
});
