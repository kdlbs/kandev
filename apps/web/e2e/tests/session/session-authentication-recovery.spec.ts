import { expect, test } from "../../fixtures/test-base";
import { waitForFiniteAnimations } from "../../helpers/pr-capture";
import {
  createSessionAuthenticationRecoveryFixture,
  SESSION_AUTHENTICATION_PRIVACY_SENTINEL,
} from "../../helpers/session-authentication-recovery";
import { SessionPage } from "../../pages/session-page";
import { openRecoveryTechnicalDetails, recoveryNoticeAction } from "../../helpers/recovery-notice";

test("retains ACP authentication evidence and retries after fixture login", async ({
  testPage,
  apiClient,
  backend,
  seedData,
  prCapture,
}) => {
  test.setTimeout(180_000);
  const fixture = await createSessionAuthenticationRecoveryFixture(
    apiClient,
    backend,
    seedData,
    `Session authentication recovery ${Date.now()}`,
  );
  try {
    await testPage.context().grantPermissions(["clipboard-read", "clipboard-write"]);
    const first = await fixture.currentFailure();
    expect(first.causes).toContainEqual(
      expect.objectContaining({ code: "authentication_required" }),
    );
    const beforeLogin = await apiClient.wsRequest<{ acp_session_id?: string }>(
      "task.session.status",
      { task_id: fixture.taskId, session_id: fixture.sessionId },
    );
    expect(beforeLogin.acp_session_id).toBeUndefined();
    const executionHostName = await recordedExecutorName(apiClient, fixture.sessionId);

    await testPage.goto(`/t/${fixture.taskId}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await expectAuthenticationCard(session, executionHostName);
    if (prCapture.capturing) {
      const recovery = session.activeChat().getByTestId("session-recovery-card");
      await waitForFiniteAnimations(recovery);
      await prCapture.screenshot("desktop-authentication-recovery", {
        caption: "Provider sign-in guidance, safe retry choices, and copy-only terminal command",
        fullPage: true,
      });
    }

    const recoveryCard = session.activeChat().getByTestId("session-recovery-card");
    await expect(recoveryCard.locator("details")).toHaveCount(0);
    await openRecoveryTechnicalDetails(testPage, recoveryCard);
    const details = recoveryCard.locator("details").first();
    await expect(details).toContainText("Cause: authentication_required");
    await expect(session.activeChat().getByTestId("session-recovery-card")).not.toContainText(
      SESSION_AUTHENTICATION_PRIVACY_SENTINEL,
    );
    await details.getByRole("button", { name: "Copy details" }).click();
    await expect
      .poll(() => testPage.evaluate(() => navigator.clipboard.readText()))
      .toContain("Cause: authentication_required");

    await testPage.goto("/settings");
    await testPage.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await testPage.reload();
    await session.waitForLoad();
    await expectAuthenticationCard(session, executionHostName);

    fixture.completeLogin();
    const retry = session.activeChat().getByTestId("session-recovery-card");
    await (await recoveryNoticeAction(testPage, retry, "recovery-fresh-button")).click();
    await expect.poll(() => fixture.loginObservations(), { timeout: 30_000 }).toContain(true);
    await expect.poll(() => fixture.promptRequestCount(), { timeout: 30_000 }).toBeGreaterThan(0);
    await expect
      .poll(
        async () => {
          const { messages } = await apiClient.listSessionMessages(fixture.sessionId);
          return messages.some(
            (message) =>
              message.author_type === "agent" &&
              message.content.includes("Authenticated ACP fixture is ready"),
          );
        },
        { timeout: 60_000 },
      )
      .toBe(true);
    await expect(session.activeChat()).toContainText("Authenticated ACP fixture is ready");
    await expect(session.activeChat().getByTestId("session-recovery-card")).toBeHidden();
    const afterLogin = await apiClient.wsRequest<{ acp_session_id?: string }>(
      "task.session.status",
      { task_id: fixture.taskId, session_id: fixture.sessionId },
    );
    expect(afterLogin.acp_session_id).toBe("cursor-auth-fixture-session");
    const workspaces = fixture.startedWorkspaces();
    expect(workspaces.length).toBeGreaterThanOrEqual(2);
    expect(new Set(workspaces).size).toBe(1);

    const durableData = await fixture.durableRecoveryData();
    expect(durableData).not.toContain(SESSION_AUTHENTICATION_PRIVACY_SENTINEL);
    await expect(testPage.locator("body")).not.toContainText(
      SESSION_AUTHENTICATION_PRIVACY_SENTINEL,
    );
  } finally {
    await fixture.dispose();
  }
});

async function recordedExecutorName(
  apiClient: {
    getTaskSession: (id: string) => Promise<unknown>;
    listExecutors: () => Promise<{ executors: Array<{ id: string; name: string }> }>;
  },
  sessionId: string,
) {
  const result = (await apiClient.getTaskSession(sessionId)) as {
    session?: { executor_id?: string; executor_snapshot?: Record<string, unknown> | null };
  };
  const snapshotName = result.session?.executor_snapshot?.executor_name;
  if (typeof snapshotName === "string" && snapshotName.trim()) return snapshotName;
  const executorId = result.session?.executor_id;
  if (!executorId) throw new Error(`session ${sessionId} has no recorded executor ID`);
  const { executors } = await apiClient.listExecutors();
  const executor = executors.find((candidate) => candidate.id === executorId);
  if (!executor?.name.trim()) throw new Error(`executor ${executorId} has no name`);
  return executor.name;
}

async function expectAuthenticationCard(session: SessionPage, executionHostName: string) {
  const card = session.activeChat().getByTestId("session-recovery-card");
  await expect(card.getByRole("heading", { name: "Sign in to Cursor" })).toBeVisible();
  await expect(card).toContainText(
    `Run this command on ${executionHostName}, then restart the session.`,
  );
  await expect(card).not.toContainText("Cursor authentication is required.");
  await expect(card).not.toContainText("Cursor CLI login");
  await expect(card).not.toContainText("cursor_login");
  await expect(card).not.toContainText("cursor_cli_login");
  await session.checkRecoveryAction("recovery-fresh-button", (action) =>
    expect(action).toContainText("Restart session"),
  );
  await expect(card.getByTestId("recovery-resume-button")).toHaveCount(0);
  await session.checkRecoveryAction("recovery-restore-workspace-button", (action) =>
    expect(action).toBeVisible(),
  );
  await expect(card.getByRole("button", { name: "Open terminal" })).toHaveCount(0);
  await expect(card).toContainText("cursor-agent login");
  await expect(card.getByRole("button", { name: "Copy command" })).toBeVisible();
  await expect(card.getByRole("button", { name: "Run in terminal" })).toHaveCount(0);
}
