import { test } from "../../fixtures/test-base";
import {
  beginQuickChatAuthenticationRecovery,
  completeQuickChatAuthenticationRecovery,
} from "./quick-chat-auth-recovery";

test("restarts an auth-failed Quick Chat after login on phone", async ({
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
    title: `Auth phone ${Date.now()}`,
    mobile: true,
  });
  try {
    await prCapture.screenshot("phone-quick-chat-auth-recovery", {
      caption:
        "The phone names the selected Worktree environment and keeps Restart session available after authentication is rejected.",
    });
    await completeQuickChatAuthenticationRecovery(flow);
  } finally {
    await flow.dispose();
  }
});
