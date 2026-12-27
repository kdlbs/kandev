import { randomUUID } from "node:crypto";
import path from "node:path";
import { writeFile } from "node:fs/promises";
import { test, expect } from "../../fixtures/test-base";
import {
  contextCompactionAlignment,
  openActiveContextCompactionScenario,
  openContextCompactionScenario,
  persistedCompactions,
} from "./context-compaction-helpers";
import { waitForTwoFrames } from "./reading-stability-helpers";

type ContextWindowStore = Window & {
  __KANDEV_E2E_STORE__?: {
    getState: () => {
      contextWindow: {
        bySessionId: Record<string, { compactionCount: number } | undefined>;
      };
    };
  };
};

test.describe("ACP context compaction", () => {
  test.describe.configure({ retries: 0, timeout: 90_000 });

  test("persists and updates one timeline row per compaction identity", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { sessionId, session } = await openContextCompactionScenario(
      testPage,
      apiClient,
      seedData,
      "Context compaction desktop",
    );
    const cards = session.chat.getByTestId("context-compaction-message");
    await expect(cards).toHaveCount(2);
    const completed = cards.nth(0);
    const failed = cards.nth(1);

    await expect(completed.getByTestId("context-compaction-status")).toHaveText(
      "Context compacted",
    );
    await expect(completed.getByTestId("context-compaction-token-counts")).toContainText("31,300");
    await expect(completed.getByTestId("context-compaction-trigger")).toHaveText("manual");
    await expect(completed.getByTestId("context-compaction-duration")).toHaveText("26.8s");
    await completed.getByRole("button", { name: "Show compaction summary" }).click();
    await expect(completed.getByTestId("context-compaction-summary")).toContainText(
      "Keep the delivery cursor stable.",
    );

    await expect(failed.getByTestId("context-compaction-status")).toHaveText(
      "Context compaction failed",
    );
    await failed.getByRole("button", { name: "Show compaction error" }).click();
    await expect(failed.getByTestId("context-compaction-error")).toHaveText(
      "provider could not summarize one optional section",
    );

    await expect
      .poll(() => persistedCompactions(apiClient, sessionId), {
        message: "each provider identity should persist one normalized compaction payload",
      })
      .toEqual([
        expect.objectContaining({ compaction_id: "compaction-completed", status: "completed" }),
        expect.objectContaining({ compaction_id: "compaction-failed", status: "failed" }),
      ]);

    const compactionCount = await testPage.evaluate(
      (id) =>
        (window as ContextWindowStore).__KANDEV_E2E_STORE__?.getState().contextWindow.bySessionId[
          id
        ]?.compactionCount ?? 0,
      sessionId,
    );
    expect(compactionCount).toBe(0);

    await testPage.reload();
    await session.waitForLoad();
    await expect(session.chat.getByTestId("context-compaction-message")).toHaveCount(2);
    await expect(session.chat.getByTestId("context-compaction-summary")).toHaveCount(0);
  });

  test("centers the active grid in normal and reduced motion before settling", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    const releaseFile = path.join(backend.tmpDir, randomUUID());
    try {
      const { session } = await openActiveContextCompactionScenario(
        testPage,
        apiClient,
        seedData,
        "Active context compaction desktop",
        releaseFile,
      );
      const card = session.chat.getByTestId("context-compaction-message");
      await testPage.evaluate(() => document.fonts.ready.then(() => true));
      const normal = await contextCompactionAlignment(card);
      expect(normal.delta, JSON.stringify(normal)).toBeLessThanOrEqual(1);
      await prCapture.screenshot("desktop-compaction-active", {
        caption: "The active context compaction spinner is centered with its label",
      });

      await testPage.emulateMedia({ reducedMotion: "reduce" });
      await waitForTwoFrames(testPage);
      const reduced = await contextCompactionAlignment(card);
      expect(reduced.delta, JSON.stringify(reduced)).toBeLessThanOrEqual(1);
      expect(reduced.animationNames).toEqual(Array(9).fill("none"));
      await prCapture.screenshot("desktop-compaction-reduced-motion", {
        caption: "Reduced motion keeps the active compaction indicator static and aligned",
      });
      await writeFile(
        test.info().outputPath("compaction-alignment.json"),
        JSON.stringify({ normal, reduced }),
      );

      await writeFile(releaseFile, "release");
      await session.waitForChatIdle({ timeout: 30_000 });
      await expect(card.getByTestId("context-compaction-status")).toHaveText("Context compacted");
      await expect(card.getByTestId("context-compaction-active-indicator")).toHaveCount(0);
      await expect(card.getByTestId("context-compaction-token-counts")).toContainText("31,300");
      await expect(card.getByTestId("context-compaction-trigger")).toHaveText("manual");
      await expect(card.getByTestId("context-compaction-duration")).toHaveText("26.8s");
      await prCapture.screenshot("desktop-compaction-settled", {
        caption: "Settled compaction keeps its outcome and metadata",
      });
    } finally {
      await writeFile(releaseFile, "release");
    }
  });
});
