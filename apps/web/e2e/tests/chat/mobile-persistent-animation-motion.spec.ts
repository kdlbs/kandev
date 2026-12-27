import { verifyReducedMotionFallback } from "./reduced-motion-helpers";
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { waitForSessionDone } from "../../helpers/session";
import { waitForActiveSessionForegroundActivity } from "../../helpers/session-store";

// @covers AC-UI-PHONE-COMPOSER-001.11
test("shows phone activity and stop without a composer glow", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(60_000);
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Mobile persistent composer motion",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  if (!task.session_id) throw new Error("Expected a session for the motion check");
  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "initial motion test turn settled",
    30_000,
  );
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });

  const shell = session.activeChat().getByTestId("chat-input-editor-shell");
  const surface = shell.locator("..");
  await expect(surface).toHaveCSS("border-radius", "16px");
  await expect(shell.getByTestId("mobile-chat-input-toolbar")).toHaveCSS("border-top-width", "0px");
  await shell.locator(".tiptap").focus();
  await expect(surface).not.toHaveCSS("box-shadow", "none");
  await prCapture.screenshot("focus");
  await session.sendMessageViaButton("/slow 8s");
  await waitForActiveSessionForegroundActivity(testPage, "generating", task.session_id);
  const glow = session.activeChat().getByTestId("chat-input-glow");
  await expect(glow).toHaveCount(0);
  await expect(session.agentStatus()).toBeVisible();
  await expect(shell.getByTestId("cancel-agent-button")).toBeEnabled();
  await expect(shell.getByTestId("mobile-chat-toolbar-secondary-row")).toHaveCount(0);
  await expect(
    shell.getByTestId("chat-attachments-button").locator(".tabler-icon-paperclip"),
  ).toBeVisible();
  await expect(
    shell.getByTestId("cancel-agent-button").locator(".tabler-icon-player-stop-filled"),
  ).toBeVisible();
  await prCapture.screenshot("running");
  expect(
    await testPage.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
  ).toBe(true);

  await waitForSessionDone(
    apiClient,
    task.id,
    task.session_id,
    "slow motion test turn settled",
    30_000,
  );
  await expect(glow).toHaveCount(0);
});

test("keeps static status visible with reduced motion in the CSS fallback", async ({
  backend,
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(60_000);
  await verifyReducedMotionFallback(testPage, apiClient, seedData, prCapture, backend.tmpDir);
});
