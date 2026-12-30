import { expect } from "../../fixtures/test-base";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { createSessionAuthenticationRecoveryFixture } from "../../helpers/session-authentication-recovery";
import { formatEnvironmentLabel } from "../../../lib/environment-label";
import type { SessionAuthenticationRecoveryFixture } from "../../helpers/session-authentication-recovery";
import type { Locator, Page } from "@playwright/test";
import {
  addQuickChatRepository,
  openQuickChatSetup,
  selectAgentIfNeeded,
} from "./quick-chat-helpers";

type QuickChatAuthRecoveryFlow = {
  fixture: SessionAuthenticationRecoveryFixture;
  dispose(): Promise<void>;
  apiClient: ApiClient;
  dialog: Locator;
  freshStartButton: Locator;
  sessionId: string;
};

const SUCCESSFUL_SESSION_STATES = new Set(["IDLE", "WAITING_FOR_INPUT", "COMPLETED"]);

export async function beginQuickChatAuthenticationRecovery({
  testPage,
  apiClient,
  backend,
  seedData,
  title,
  mobile = false,
}: {
  testPage: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  title: string;
  mobile?: boolean;
}): Promise<QuickChatAuthRecoveryFlow> {
  const fixture = await createSessionAuthenticationRecoveryFixture(
    apiClient,
    backend,
    seedData,
    title,
  );
  try {
    const dialog = await openQuickChatSetup(testPage);
    await selectAgentIfNeeded(dialog, testPage, fixture.agentName);
    await addQuickChatRepository(dialog, testPage, seedData.repositoryId, mobile);
    await expect(dialog.getByTestId("quick-chat-environment")).toHaveCount(0);
    await expect(dialog.getByTestId("quick-chat-environment-notice")).toContainText(
      "A repository was added, so this chat will use an isolated Worktree.",
    );
    const openingMessage = "Please start the requested work.";

    const startedResponse = testPage.waitForResponse(
      (response) =>
        response.request().method() === "POST" &&
        new URL(response.url()).pathname.endsWith("/quick-chat"),
    );
    await dialog.getByTestId("task-description-input").fill(openingMessage);
    await expect(dialog.getByTestId("quick-chat-send")).toBeEnabled();
    await dialog.getByTestId("quick-chat-send").click();
    const started = (await (await startedResponse).json()) as {
      task_id: string;
      session_id: string;
    };

    await expect
      .poll(
        async () => {
          const [{ session }, { messages }] = await Promise.all([
            apiClient.getTaskSession(started.session_id),
            apiClient.listSessionMessages(started.session_id),
          ]);
          const error = session.metadata?.last_agent_error as
            | { causes?: Array<{ code?: string }> }
            | undefined;
          const authenticationRequired =
            error?.causes?.some((cause) => cause.code === "authentication_required") ?? false;
          // The failure is persisted in steps: error metadata, then its recovery
          // message, then the session leaves its starting states.
          const recoveryMessagePersisted = messages.some(
            (message) => message.metadata?.recovery_actions === true,
          );
          const settled = session.state !== "STARTING" && session.state !== "RUNNING";
          return authenticationRequired && recoveryMessagePersisted && settled;
        },
        { timeout: 60_000 },
      )
      .toBe(true);

    const freshStartButton = dialog
      .getByTestId("recovery-fresh-button")
      .or(dialog.getByTestId("recovery-restart-button"));
    await expect(freshStartButton).toBeVisible();
    await expect(freshStartButton).toBeEnabled();
    const { sessions } = await apiClient.listTaskSessionDetails(started.task_id);
    const session = sessions.find((candidate) => candidate.id === started.session_id);
    expect(
      session,
      "the Quick Chat session remains in its persisted session projection",
    ).toBeTruthy();
    const environmentLabel = formatEnvironmentLabel(
      session?.executor_name,
      session?.executor_profile_name,
    );
    expect(
      environmentLabel,
      `the Quick Chat session projection retains executor names (${session?.executor_name ?? "missing"} · ${session?.executor_profile_name ?? "missing"})`,
    ).toBeTruthy();
    await expect(dialog).toContainText(
      `Sign in to the provider on ${environmentLabel}, then retry.`,
    );

    return {
      fixture,
      async dispose() {
        fixture.releaseHeldSessionStart();
        await fixture.dispose();
      },
      apiClient,
      dialog,
      freshStartButton,
      sessionId: started.session_id,
    };
  } catch (error) {
    await fixture.dispose();
    throw error;
  }
}

export async function completeQuickChatAuthenticationRecovery(flow: QuickChatAuthRecoveryFlow) {
  flow.fixture.completeLogin();
  flow.fixture.holdNextSessionStart();
  await expect(flow.freshStartButton).toBeVisible({ timeout: 15_000 });
  await expect(flow.freshStartButton).toBeEnabled();
  await flow.freshStartButton.click({ timeout: 15_000 });
  await flow.fixture.waitForHeldSessionStart();
  flow.fixture.releaseHeldSessionStart();
  await expect
    .poll(
      async () => {
        const [{ session }, { messages }] = await Promise.all([
          flow.apiClient.getTaskSession(flow.sessionId),
          flow.apiClient.listSessionMessages(flow.sessionId),
        ]);
        return {
          sessionState: session.state,
          successfulSessionState: SUCCESSFUL_SESSION_STATES.has(session.state),
          authenticatedStart: flow.fixture.loginObservations().includes(true),
          promptRequestCount: flow.fixture.promptRequestCount(),
          responsePersisted: messages.some(
            (message) =>
              message.author_type === "agent" &&
              message.content.includes("Authenticated ACP fixture is ready"),
          ),
        };
      },
      { timeout: 60_000 },
    )
    .toMatchObject({
      successfulSessionState: true,
      authenticatedStart: true,
      promptRequestCount: 1,
      responsePersisted: true,
    });
  await expect(flow.dialog).toContainText("Authenticated ACP fixture is ready");
  await expect(flow.dialog.page().locator('[data-sonner-toast][data-type="error"]')).toHaveCount(0);
}
