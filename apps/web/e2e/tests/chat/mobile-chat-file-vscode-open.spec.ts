import { test, expect } from "../../fixtures/test-base";
import { withChatFileReference } from "../../helpers/chat-file-vscode-open";

test("keeps chat file references as plain text on phones", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  await withChatFileReference(
    testPage,
    apiClient,
    seedData,
    backend.tmpDir,
    async ({ message, notePath }) => {
      await expect(message).toContainText(`${notePath}:3, status Proposed.`);
      await expect(message.getByTestId("chat-file-reference")).toHaveCount(0);
    },
  );
});
