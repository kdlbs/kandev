import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import {
  LONG_PROFILE_NAME,
  PROVIDER_MESSAGE,
  seedHandedOffSession,
  seedHandoffMessages,
} from "../../helpers/usage-limit";
import { SessionPage } from "../../pages/session-page";

const FIRST = `${LONG_PROFILE_NAME} reached its usage limit. Continued with Codex.`;
const SECOND = "Codex was rate limited. Retried automatically.";

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.6
// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.7
test("shows each automatic handoff as one quiet row", async ({
  testPage,
  apiClient,
  seedData,
}, testInfo) => {
  const { task } = await seedHandedOffSession(apiClient, seedData);
  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  const chat = session.activeChat();
  const rows = chat.getByTestId("automatic-handoff-row");

  const expectRows = async () => {
    await expect(rows).toHaveCount(2);
    await expect(rows.nth(0)).toContainText(FIRST);
    await expect(rows.nth(1)).toContainText(SECOND);
    await expect(chat.getByTestId("session-recovery-card")).toHaveCount(0);
    await expect(chat.getByTestId("session-recovery-history")).toHaveCount(0);
    await expect(chat.locator('[contenteditable="true"]')).toBeVisible();
  };
  await expectRows();

  const details = rows.nth(0).getByTestId("automatic-handoff-details");
  await expect(details).toHaveCount(0);
  const toggle = rows.nth(0).getByTestId("automatic-handoff-toggle");
  await toggle.click();
  await expect(details).toHaveText(PROVIDER_MESSAGE);
  await expect(rows.nth(1).getByTestId("automatic-handoff-details")).toHaveCount(0);
  await testPage.screenshot({ path: testInfo.outputPath("handoff-row-desktop.png") });
  await toggle.press("Enter");
  await expect(details).toHaveCount(0);

  await testPage.reload();
  await session.waitForLoad();
  await expectRows();
  await assertNoDocumentHorizontalOverflow(testPage, "automatic handoff row");
});

// @covers AC-AGENTS-DYNAMIC-PROFILE-RECOVERY-001.6
test("keeps the conversation usable after a handoff", async ({ testPage, apiClient, seedData }) => {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    "Handoff conversation",
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );
  const sessionState = async () => {
    const { sessions } = await apiClient.listTaskSessions(task.id);
    return sessions[0];
  };
  await expect
    .poll(async () => (await sessionState())?.state, { timeout: 30_000 })
    .toBe("WAITING_FOR_INPUT");
  await seedHandoffMessages(apiClient, (await sessionState()).id);

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await expect(session.activeChat().getByTestId("automatic-handoff-row")).toHaveCount(2);
  await session.sendMessage("Continue after the handoff");
  await expect(session.activeChat()).toContainText("Continue after the handoff");
  await expect(session.activeChat().getByTestId("automatic-handoff-row")).toHaveCount(2);
});
