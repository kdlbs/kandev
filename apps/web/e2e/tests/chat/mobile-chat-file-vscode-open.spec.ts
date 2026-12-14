import { test, expect } from "../../fixtures/test-base";
import { seedChatFileReference } from "../../helpers/chat-file-vscode-open";

test("keeps chat file references as plain text on phones", async ({
  testPage,
  apiClient,
  seedData,
  backend,
}) => {
  const { message, notePath } = await seedChatFileReference(
    testPage,
    apiClient,
    seedData,
    backend.tmpDir,
  );

  await expect(message).toContainText(`${notePath}:3, status Proposed.`);
  await expect(message.getByTestId("chat-file-vscode-button")).toHaveCount(0);
});
