import fs from "node:fs";
import path from "node:path";
import { randomUUID } from "node:crypto";
import { test, expect } from "../../fixtures/test-base";
import { seedRunningGeneratingSession } from "../../helpers/generating-session";
import { typeWhileBusy } from "../../helpers/type-while-busy";
import { waitForActiveSessionSupportsSteering } from "../../helpers/session-store";

// Regression coverage for AC-TASKS-PROMPT-ATTACHMENTS-001.6: an attachment sent
// into a turn that is already generating queues as one durable message and is
// materialized into the session before the agent is prompted after completion.

const ATTACHMENT_NAME = "mid-turn-evidence.txt";

function findMaterializedAttachment(root: string, name: string): string | null {
  const stack: string[] = [root];
  while (stack.length > 0) {
    const dir = stack.pop();
    if (dir === undefined) continue;
    let entries: fs.Dirent[];
    try {
      entries = fs.readdirSync(dir, { withFileTypes: true });
    } catch {
      continue;
    }
    for (const entry of entries) {
      const full = path.join(dir, entry.name);
      if (entry.isDirectory()) {
        if (entry.name === "node_modules" || entry.name === ".git") continue;
        stack.push(full);
      } else if (entry.isFile() && entry.name === name && full.includes(".kandev")) {
        return full;
      }
    }
  }
  return null;
}

test.describe.serial("queued mid-turn attachment delivery", () => {
  test.describe.configure({ retries: 1 });

  test("sends one queued attachment after the running turn completes", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }, testInfo) => {
    test.setTimeout(120_000);
    const releaseMarker = path.join(backend.tmpDir, `mid-turn-attachment-${randomUUID()}.release`);
    const { session } = await seedRunningGeneratingSession(
      testPage,
      apiClient,
      seedData,
      "Mid-turn attachment",
      {
        predecessorPrompt: `e2e:message("Attachment turn ready")\ne2e:await_file(${JSON.stringify(releaseMarker)})`,
      },
    );
    try {
      await waitForActiveSessionSupportsSteering(testPage, false);

      fs.mkdirSync(testInfo.outputDir, { recursive: true });
      const attachmentPath = path.join(testInfo.outputDir, ATTACHMENT_NAME);
      fs.writeFileSync(attachmentPath, "mid-turn attachment bytes");

      await testPage
        .getByTestId("chat-input-editor-shell")
        .locator('input[type="file"]')
        .setInputFiles(attachmentPath);
      await expect(testPage.getByText(ATTACHMENT_NAME, { exact: true })).toBeVisible({
        timeout: 10_000,
      });

      const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
      await typeWhileBusy(testPage, editor, "read the queued attachment");
      await testPage.getByTestId("submit-message-button").click();

      await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });
      fs.writeFileSync(releaseMarker, "");
      await expect(testPage.getByTestId("queue-chip")).not.toBeVisible({ timeout: 30_000 });

      const bubbles = session
        .activeChat()
        .getByTestId("user-message-bubble")
        .filter({ hasText: "read the queued attachment" });
      await expect(bubbles).toHaveCount(1, { timeout: 15_000 });

      await expect
        .poll(() => findMaterializedAttachment(backend.tmpDir, ATTACHMENT_NAME) !== null, {
          timeout: 20_000,
          message: "Wait for the queued attachment to be materialized into the session",
        })
        .toBe(true);

      const materialized = findMaterializedAttachment(backend.tmpDir, ATTACHMENT_NAME);
      if (materialized === null) throw new Error("Materialized attachment disappeared");
      expect(fs.readFileSync(materialized, "utf8")).toBe("mid-turn attachment bytes");
    } finally {
      fs.writeFileSync(releaseMarker, "");
    }
  });
});
