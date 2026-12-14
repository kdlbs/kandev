import path from "node:path";
import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { findCodeServerInstall, seedCodeServerInstall } from "../../helpers/code-server-install";
import { seedChatFileReference } from "../../helpers/chat-file-vscode-open";

const codeServerDir = findCodeServerInstall();

test.beforeEach(async ({ backend }) => {
  test.skip(!codeServerDir, "code-server not installed");
  seedCodeServerInstall(
    codeServerDir!,
    path.join(backend.tmpDir, ".kandev", "tools", "code-server"),
  );
});

test("opens a chat file reference in embedded VS Code at its line", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  const gateway = watchWs(testPage);
  const { session, message, notePath } = await seedChatFileReference(
    testPage,
    apiClient,
    seedData,
    backend.tmpDir,
  );

  await expect(message).toContainText(`${notePath}:3, status Proposed.`);
  const button = message.getByRole("button", { name: "Open vscode-note.md in VS Code" });
  await expect(button).toHaveCount(1);
  const openFile = gateway.waitForResponse("vscode.openFile", {
    requestWhere: (payload) => payload.path === "docs/vscode-note.md" && payload.line === 3,
  });
  await button.click();

  await expect(session.vscodeTab()).toBeVisible({ timeout: 10_000 });
  await openFile;
});
