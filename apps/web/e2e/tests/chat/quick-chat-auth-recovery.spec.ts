import { test } from "../../fixtures/test-base";
import {
  beginQuickChatAuthenticationRecovery,
  completeQuickChatAuthenticationRecovery,
} from "./quick-chat-auth-recovery";

test("restarts an auth-failed Quick Chat after login", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}) => {
  test.setTimeout(180_000);
  const flow = await beginQuickChatAuthenticationRecovery({
    testPage,
    apiClient,
    backend,
    seedData,
    title: `Auth ${Date.now()}`,
  });
  try {
    await prCapture.screenshot("desktop-quick-chat-auth-recovery", {
      caption:
        "Quick Chat names the selected Worktree environment and keeps Restart session available after authentication is rejected.",
    });
    await completeQuickChatAuthenticationRecovery(flow);
  } finally {
    await flow.dispose();
  }
});
