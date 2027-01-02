import { expect, type Page, type TestInfo } from "@playwright/test";
import type { ApiClient } from "./api-client";
import type { PrAssetCapture } from "./pr-asset-capture";
import type { SeedData } from "../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import { SessionPage } from "../pages/session-page";

const QUEUE_TEXT = "Fix the review comments";
const RAW_BACKEND_ERROR = "raw backend launch detail that must stay hidden";
const WARNING_TITLE = "Your queued message was not sent.";
const WARNING_BODY =
  "Something went wrong while starting the agent. The message is back in the queue, so you can try again.";

type FailedNoticeContext = {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  testInfo: TestInfo;
  mobile: boolean;
  prCapture?: PrAssetCapture;
};

export async function exerciseSendNowFailedNotice({
  page,
  apiClient,
  seedData,
  testInfo,
  mobile,
  prCapture,
}: FailedNoticeContext) {
  testInfo.setTimeout(120_000);
  const task = await apiClient.createTask(
    seedData.workspaceId,
    mobile ? "Phone failed Send Now" : "Desktop failed Send Now",
    {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const seeded = await apiClient.seedTaskSession(task.id, {
    state: "WAITING_FOR_INPUT",
    agentProfileId: seedData.agentProfileId,
    repositoryId: seedData.repositoryId,
  });
  const identity = await apiClient.getQueueSessionIdentity(task.id, seeded.session_id);
  await apiClient.setQueueAutoRun(identity, false);
  await apiClient.queueMessage(identity, QUEUE_TEXT);
  await apiClient.seedSessionMessage(seeded.session_id, {
    type: "status",
    content: RAW_BACKEND_ERROR,
    metadata: { variant: "warning", kind: "send_now_failed" },
  });

  const assertNoticeAndQueue = async (state: string) => {
    const session = new SessionPage(page);
    await session.waitForLoad();
    const chat = session.activeChat();
    const warning = chat.getByTestId("send-now-failed-warning");
    await expect(warning).toBeVisible({ timeout: 30_000 });
    await expect(warning).toContainText(WARNING_TITLE);
    await expect(warning).toContainText(WARNING_BODY);
    await expect(chat.getByText(RAW_BACKEND_ERROR)).toHaveCount(0);

    const chip = chat.getByTestId("queue-chip");
    await expect(chip).toBeVisible({ timeout: 15_000 });
    if (mobile) await chip.tap();
    else await chip.click();
    const panel = chat.getByTestId("queued-ghost-list");
    const row = panel.getByTestId("queue-entry");
    await expect(row).toHaveCount(1);
    await expect(row).toContainText(QUEUE_TEXT);
    if (!mobile) await row.hover();
    const sendNow = row.getByTestId("queue-entry-send-now");
    await expect(sendNow).toBeVisible();
    await expect(sendNow).toBeEnabled();
    if (mobile) {
      const box = await sendNow.boundingBox();
      expect(box).not.toBeNull();
      expect(Math.round(box!.width)).toBeGreaterThanOrEqual(44);
      expect(Math.round(box!.height)).toBeGreaterThanOrEqual(44);
      await assertNoDocumentHorizontalOverflow(page, `Send Now failed warning ${state}`);
    }
    return { chat, warning, panel, sendNow };
  };

  await page.goto(`/t/${task.id}`);
  await assertNoticeAndQueue("before reload");
  if (mobile) {
    await expect(page.locator("[data-testid='mobile-task-layout']:visible")).toBeVisible();
  }
  await prCapture?.screenshot("send-now-failed-warning", {
    caption: mobile
      ? "Phone: a failed Send Now attempt keeps the message queued and shows a localized warning."
      : "Desktop: a failed Send Now attempt keeps the message queued and shows a localized warning.",
  });

  await page.reload();
  await assertNoticeAndQueue("after reload");
}
