import { type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { waitForActiveSessionForegroundActivity } from "../../helpers/session-store";
import { typeWhileBusy } from "../../helpers/type-while-busy";
import { SessionPage } from "../../pages/session-page";

async function seedTaskAndWaitForIdle(
  testPage: Page,
  apiClient: ApiClient,
  seedData: SeedData,
  title: string,
): Promise<SessionPage> {
  const task = await apiClient.createTaskWithAgent(
    seedData.workspaceId,
    title,
    seedData.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    },
  );

  await testPage.goto(`/t/${task.id}`);
  const session = new SessionPage(testPage);
  await session.waitForLoad();
  await session.waitForChatIdle({ timeout: 30_000 });
  return session;
}

test.describe("Coarse RUNNING busy signal", () => {
  test.describe.configure({ retries: 1 });

  test("held-open background turn remains busy across input and reload", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);

    const session = await seedTaskAndWaitForIdle(
      testPage,
      apiClient,
      seedData,
      "Coarse busy signal",
    );

    await session.sendMessage("/background 30s");
    await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByText("Kicking off background work")).toBeVisible({
      timeout: 15_000,
    });
    // No wait is needed between the marker text and the assertions below, and
    // the 500ms sleep that used to sit here was covering nothing.
    //
    // Measured: by the time the marker text is visible, BOTH
    // `session.activity_changed` frames for this turn have already been
    // received, and no further one arrives in the next 8s. The original comment
    // here claimed the foreground-idle frame "follows this text"; it does not.
    // So the assertions below already run against the post-transition state,
    // and `waitForActiveSessionForegroundActivity` is itself the real check:
    // if a regression let the idle frame downgrade the public contract, it
    // would time out waiting for "generating" rather than pass silently.

    // The private tracker may identify background work, but the public
    // contract remains coarse for the entire RUNNING turn.
    await waitForActiveSessionForegroundActivity(testPage, "generating");
    await expect(session.idleInput()).not.toBeVisible();
    await expect(testPage.locator('[data-placeholder^="Queue"]')).toBeVisible({
      timeout: 20_000,
    });

    const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
    await typeWhileBusy(testPage, editor, "queue this follow-up");
    await testPage.getByTestId("submit-message-button").click();
    await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });

    await testPage.reload();
    await session.waitForLoad();
    await expect(session.agentStatus()).toBeVisible();
    await waitForActiveSessionForegroundActivity(testPage, "generating");
    await expect(session.idleInput()).not.toBeVisible();
    // The queued draft is restored into the editor after reload, so the
    // contenteditable no longer renders its empty-state placeholder. The
    // queue chip is the stable post-reload contract for the queued state.
    await expect(testPage.getByTestId("queue-chip")).toBeVisible({
      timeout: 20_000,
    });

    // Do not leave a live background turn for the next test to inherit.
    await session.waitForChatIdle({ timeout: 60_000 });
  });

  test("foreground generation continues to queue input", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(60_000);

    const session = await seedTaskAndWaitForIdle(
      testPage,
      apiClient,
      seedData,
      "Coarse busy foreground",
    );

    await session.sendMessage("/slow 10s");
    await expect(session.agentStatus()).toBeVisible({ timeout: 15_000 });
    await waitForActiveSessionForegroundActivity(testPage, "generating");

    const editor = session.activeChat().locator(".tiptap.ProseMirror:visible");
    await typeWhileBusy(testPage, editor, "queue foreground follow-up");
    await testPage.getByTestId("submit-message-button").click();
    await expect(testPage.getByTestId("queue-chip")).toBeVisible({ timeout: 10_000 });
  });
});

test.describe.serial("Running input and detached background work", () => {
  test.describe.configure({ retries: 1 });

  test("accepts direct input after an async subagent launch settles its turn", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const session = await seedTaskAndWaitForIdle(
      testPage,
      apiClient,
      seedData,
      "Async subagent settled input",
    );

    await session.sendMessage("/async-subagent-lifecycle 30s");
    await expect(testPage.getByText("Foreground response after async launch.")).toBeVisible({
      timeout: 20_000,
    });
    await waitForActiveSessionForegroundActivity(testPage, null);
    await expect(session.idleInput()).toBeVisible({ timeout: 20_000 });

    const foregroundGeneration = waitForActiveSessionForegroundActivity(testPage, "generating");
    await Promise.all([session.sendMessage("/slow 2s"), foregroundGeneration]);
    await expect(
      session.activeChat().getByTestId("user-message-bubble").filter({ hasText: "/slow 2s" }),
    ).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByTestId("queue-chip")).not.toBeVisible();
    await expect(session.idleInput()).toBeVisible({ timeout: 15_000 });
  });

  test("detached work leaves a settled session promptable across reload", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    test.setTimeout(120_000);
    const session = await seedTaskAndWaitForIdle(
      testPage,
      apiClient,
      seedData,
      "Detached background settled promptability",
    );

    await session.sendMessage("/detached-background 20s");
    await expect(
      testPage.getByText("Launching detached background work; this foreground turn is complete."),
    ).toBeVisible({ timeout: 20_000 });
    await expect(session.idleInput()).toBeVisible({ timeout: 20_000 });
    await expect(testPage.getByTestId("background-work-chip")).toBeVisible({ timeout: 20_000 });

    await testPage.reload();
    await session.waitForLoad();
    await session.waitForChatIdle({ timeout: 30_000 });
    await expect(session.idleInput()).toBeVisible();
    await expect(testPage.getByTestId("background-work-chip")).toBeVisible({ timeout: 20_000 });

    await session.sendMessage("/slow 2s");
    await expect(
      session.activeChat().getByTestId("user-message-bubble").filter({ hasText: "/slow 2s" }),
    ).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByTestId("queue-chip")).not.toBeVisible();
    await waitForActiveSessionForegroundActivity(testPage, "generating");
  });
});
