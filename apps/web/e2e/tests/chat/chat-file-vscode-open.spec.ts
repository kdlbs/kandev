import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { findCodeServerInstall, seedCodeServerInstall } from "../../helpers/code-server-install";
import { withChatFileReference } from "../../helpers/chat-file-vscode-open";

const codeServerInstall = findCodeServerInstall();

test.beforeEach(async ({ backend }) => {
  const seeded =
    codeServerInstall !== null &&
    seedCodeServerInstall(
      codeServerInstall,
      path.join(backend.tmpDir, ".kandev", "tools", "code-server"),
    );
  test.skip(!seeded, "complete code-server v2 install not available");
});

test("opens a chat file reference in embedded VS Code at its line", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  const gateway = watchWs(testPage);
  await withChatFileReference(
    testPage,
    apiClient,
    seedData,
    backend.tmpDir,
    async ({ session, message, notePath }) => {
      await expect(message).toContainText(`${notePath}:3, status Proposed.`);
      const reference = (name: string) =>
        message.getByTestId("chat-file-reference").filter({ hasText: name });
      const item = testPage.getByRole("menuitem");

      await reference("relative-note.md").click({ button: "right" });
      await expect(item).toHaveText("Open relative-note.md in VS Code");
      await expect(item).toBeEnabled();
      await testPage.keyboard.press("Escape");
      await expect(item).toHaveCount(0);

      // A missing file keeps the browser's own menu once the check answers.
      await reference("missing-note.md").hover();
      await expect(reference("missing-note.md")).toHaveAttribute("data-disabled", "");
      await reference("missing-note.md").click({ button: "right" });
      await expect(item).toHaveCount(0);

      await reference("vscode-note.md").click({ button: "right" });
      await expect(item).toHaveText("Open vscode-note.md in VS Code");
      const openFile = gateway.waitForResponse("vscode.openFile", {
        requestWhere: (payload) => payload.path === "docs/vscode-note.md" && payload.line === 3,
      });
      await item.click();

      await expect(session.vscodeTab()).toBeVisible({ timeout: 10_000 });
      await openFile;
    },
  );
});
