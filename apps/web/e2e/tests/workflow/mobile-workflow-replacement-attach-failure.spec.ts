import { openPhoneTaskContext } from "../../helpers/phone-task-navigation";
import { expect, test } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { SessionPage } from "../../pages/session-page";
import { rememberSessionForEntry } from "../../helpers/session-entry";

const SOURCE_NOTICE = "The next step couldn't start. Workspace attachment failed.";
const BACKEND_FALLBACK = "Backend fallback: the replacement workspace was refused.";
const REPLACEMENT_HISTORY =
  "Agent startup failed: The replacement workspace could not be attached.";

test.describe("Workflow replacement attach failure", () => {
  test("shows the failed switch in the source chat on desktop and phone", async ({
    testPage,
    desktopTestPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const task = await apiClient.createTask(seedData.workspaceId, "Replacement attach failure", {
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      agent_profile_id: seedData.agentProfileId,
      repository_ids: [seedData.repositoryId],
    });
    const source = await apiClient.seedTaskSession(task.id, {
      state: "WAITING_FOR_INPUT",
      agentProfileId: seedData.agentProfileId,
    });
    const occurredAt = new Date().toISOString();
    const destination = await apiClient.seedTaskSession(task.id, {
      sessionId: "workflow-replacement-attach-destination",
      state: "FAILED",
      completedAt: occurredAt,
      agentProfileId: seedData.agentProfileId,
      errorMessage: "The replacement workspace could not be attached.",
      metadata: {
        last_agent_error: {
          message: "The replacement workspace could not be attached.",
          stamp: "workflow-replacement-attach-failure",
          scope: "session",
          phase: "bootstrap",
          code: "generic_launch_failure",
          occurred_at: occurredAt,
        },
      },
    });
    await apiClient.setPrimarySession(source.session_id);
    await rememberSessionForEntry(desktopTestPage, task.id, source.session_id);
    await rememberSessionForEntry(testPage, task.id, source.session_id);
    await apiClient.seedSessionMessage(destination.session_id, {
      type: "status",
      content: REPLACEMENT_HISTORY,
      createdAt: occurredAt,
      metadata: {
        variant: "error",
        scope: "session",
        phase: "bootstrap",
        error_stamp: "workflow-replacement-attach-failure",
      },
    });

    const desktopWs = watchWs(desktopTestPage);
    const desktopNoticeAdded = desktopWs.waitForEvent("session.message.added", {
      timeout: 60_000,
      where: (payload) => payload.session_id === source.session_id,
    });
    await desktopTestPage.goto(`/t/${task.id}`);
    const desktopSession = new SessionPage(desktopTestPage);
    await desktopSession.waitForLoad();
    await expect(desktopSession.activeChat()).toHaveAttribute("data-session-id", source.session_id);

    const phoneWs = watchWs(testPage);
    const phoneNoticeAdded = phoneWs.waitForEvent("session.message.added", {
      timeout: 60_000,
      where: (payload) => payload.session_id === source.session_id,
    });
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expect(session.activeChat()).toHaveAttribute("data-session-id", source.session_id);

    await apiClient.seedSessionMessage(source.session_id, {
      type: "status",
      content: BACKEND_FALLBACK,
      createdAt: new Date().toISOString(),
      metadata: {
        kind: "workflow_replacement_attach_failed",
        variant: "warning",
        status: "failed",
        destination_session_id: destination.session_id,
      },
    });
    await desktopNoticeAdded;
    await phoneNoticeAdded;

    await expect(desktopSession.activeChat().getByText(SOURCE_NOTICE)).toBeVisible();
    await expect(desktopSession.activeChat().getByText(BACKEND_FALLBACK)).toHaveCount(0);
    await expect(session.activeChat().getByText(SOURCE_NOTICE)).toBeVisible();
    await expect(session.activeChat().getByText(BACKEND_FALLBACK)).toHaveCount(0);
    const sourceComposer = await session.composerReady();
    await expect(sourceComposer).toBeEditable();

    const focusedEditable = await testPage.evaluate(() => {
      const active = document.activeElement;
      return active instanceof HTMLElement && active.matches("input, textarea, [contenteditable]");
    });
    expect(focusedEditable, "the notice must not open the keyboard").toBe(false);
    await assertNoDocumentHorizontalOverflow(testPage, "workflow replacement notice on phone");

    await desktopTestPage.reload();
    await desktopSession.waitForLoad();
    await expect(desktopSession.activeChat().getByText(SOURCE_NOTICE)).toBeVisible();
    await testPage.reload();
    await session.waitForLoad();
    await expect(session.activeChat().getByText(SOURCE_NOTICE)).toBeVisible();

    await desktopSession.sessionTabBySessionId(destination.session_id).click();
    await expect(desktopSession.activeChat()).toHaveAttribute(
      "data-session-id",
      destination.session_id,
    );
    await expect(desktopSession.activeChat().getByText(REPLACEMENT_HISTORY)).toBeVisible();
    await expect(desktopSession.activeChat().getByText(SOURCE_NOTICE)).toHaveCount(0);

    await openPhoneTaskContext(testPage);
    await testPage.getByTestId(`mobile-session-row-${destination.session_id}`).tap();
    await expect(session.activeChat()).toHaveAttribute("data-session-id", destination.session_id);
    await expect(session.activeChat().getByText(REPLACEMENT_HISTORY)).toBeVisible();
    await expect(session.activeChat().getByText(SOURCE_NOTICE)).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage, "replacement session history on phone");
  });
});
