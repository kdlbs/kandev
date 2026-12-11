import type { TaskSession } from "@/lib/types/http";
import type { BootPayload } from "@/src/boot-payload";
import { expect, test } from "../../fixtures/test-base";
import { assertNoDescendantOverflowsRight } from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";
import { noticeTextContrast } from "./copilot-skill-budget-warning-helpers";

const REPLY = "This is a simple mock response for e2e testing.";
const FALLBACK = "Model fallback";
const ADVISORY = "Provider advisory";

export function registerSessionNoticeScenario() {
  test("keeps independent session notices ahead of the reply across reload", async ({
    testPage,
    apiClient,
    seedData,
    backend,
  }) => {
    test.setTimeout(120_000);
    const releaseEnvironment = await backend.useEnv({ E2E_MOCK_SESSION_NOTICES: "true" });
    let taskId: string | undefined;
    try {
      const task = await apiClient.createTaskWithAgent(
        seedData.workspaceId,
        "Provider session notices",
        seedData.agentProfileId,
        {
          description: "/e2e:simple-message",
          workflow_id: seedData.workflowId,
          workflow_step_id: seedData.startStepId,
          repository_ids: [seedData.repositoryId],
        },
      );
      taskId = task.id;
      if (!task.session_id) throw new Error("notice fixture has no session ID");
      const sessionId = task.session_id;
      await testPage.goto(`/t/${taskId}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const chat = session.activeChat();
      const notices = chat.getByTestId("session-notice");
      const reply = chat.getByText(REPLY, { exact: true });

      await expect(notices.or(reply)).toHaveText([
        /Model fallback/,
        /Model fallback/,
        ADVISORY,
        REPLY,
      ]);
      await expect(notices.nth(2)).toHaveAttribute("data-severity", "error");
      await expect(notices.first()).toContainText("<notice>");
      await expect(notices.first().locator("notice")).toHaveCount(0);
      await assertNoDescendantOverflowsRight(notices.first(), "session notice");
      await expect
        .poll(() => noticeTextContrast(notices.first().locator("p").last()))
        .toBeGreaterThanOrEqual(4.5);
      await session.waitForChatIdle();
      expect((await apiClient.listSessionTurns(sessionId)).turns).toHaveLength(1);
      const { messages } = await apiClient.listSessionMessages(sessionId);
      expect(messages.some((message) => [FALLBACK, ADVISORY].includes(message.content))).toBe(
        false,
      );

      await testPage.reload();
      const bootTitles = await testPage.evaluate((id) => {
        const boot = (window as Window & { __KANDEV_BOOT_PAYLOAD__?: BootPayload })
          .__KANDEV_BOOT_PAYLOAD__;
        const session = boot?.entities?.sessions?.[id] as TaskSession | undefined;
        return session?.session_notices?.map((notice) => notice.title);
      }, sessionId);
      expect(bootTitles).toEqual([FALLBACK, FALLBACK, ADVISORY]);
      await session.waitForLoad();
      await expect(notices.or(reply)).toHaveText([
        /Model fallback/,
        /Model fallback/,
        ADVISORY,
        REPLY,
      ]);
      await expect(await session.composerReady()).toBeVisible();
    } finally {
      if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
      await releaseEnvironment();
    }
  });
}
