import { test, expect, type Page } from "@playwright/test";
import path from "node:path";
import type { ApiClient } from "./api-client";
import type { SeedData } from "../fixtures/test-base";
import { assertDeliveryRecoveryGeometry } from "./delivery-recovery-controls";
import { SessionPage } from "../pages/session-page";
import {
  findOpenInterruptedPrompt,
  seedInterruptedPrompt,
  readRecovery,
  expectJournalRetirement,
  withDatabase,
} from "./interrupted-prompt-recovery";

import {
  seedAbsentPromptsAndCheckAdmission,
  expectAbsentPromptsRetired,
} from "./undelivered-prompt-recovery";

type NativeResumeScenario = boolean | "readiness" | "cancelled" | "unproven" | "absent";
type NativeResumeContext = {
  page: Page;
  api: ApiClient;
  taskId: string;
  sessionId: string;
  session: SessionPage;
};
type NativeResumeOptions = {
  legacy: NativeResumeScenario;
  agentProfileId?: string;
  useExistingRecovery?: boolean;
  resumeViaUI?: boolean;
  checkOnly?: boolean;
  skipStopAfterBeforeStop?: boolean;
  beforeStop?: (context: NativeResumeContext) => Promise<void>;
  beforeResumeClick?: (context: NativeResumeContext) => Promise<void>;
  afterResumeClick?: (context: NativeResumeContext) => Promise<void>;
};

function resumeScenario(options: NativeResumeScenario | NativeResumeOptions) {
  if (typeof options !== "object") {
    return {
      legacy: options,
      beforeStop: async () => {},
      beforeResumeClick: async () => {},
      afterResumeClick: async () => {},
    };
  }
  return {
    ...options,
    beforeStop: options.beforeStop ?? (async () => {}),
    beforeResumeClick: options.beforeResumeClick ?? (async () => {}),
    afterResumeClick: options.afterResumeClick ?? (async () => {}),
  };
}

// The legacy mutations reuse an older fence shape. "unproven" keeps the real
// journal history and only changes the SQL completion label.
function changesLegacyFence(scenario: NativeResumeScenario) {
  return (
    scenario === true ||
    scenario === "readiness" ||
    scenario === "cancelled" ||
    scenario === "absent"
  );
}

function seedLegacyFence(
  tmpDir: string,
  sessionId: string,
  seeded: ReturnType<typeof seedInterruptedPrompt>,
  recoveryBlockId: string,
  scenario: NativeResumeScenario,
) {
  withDatabase(tmpDir, (db) => {
    db.prepare(
      "UPDATE agent_delivery_submissions SET state = 'dispatching', outcome = 'dispatching' WHERE id = ?",
    ).run(seeded.submissionId);
    if (scenario === "cancelled" || scenario === "absent") {
      db.prepare("UPDATE session_recovery_blocks SET delivery_stream_id = '' WHERE id = ?").run(
        recoveryBlockId,
      );
      db.prepare(
        "UPDATE agent_delivery_submissions SET state = 'interrupted_unknown', outcome = 'prompt_dispatch_failed' WHERE id = ?",
      ).run(seeded.submissionId);
    } else {
      db.prepare(
        "UPDATE session_recovery_blocks SET reason = 'unresolved_durable_work', delivery_submission_id = '', delivery_stream_id = '' WHERE id = ?",
      ).run(recoveryBlockId);
    }
    const row = db.prepare("SELECT metadata FROM task_sessions WHERE id = ?").get(sessionId) as {
      metadata: string;
    };
    const metadata = JSON.parse(row.metadata);
    delete metadata.agent_delivery_recovery;
    delete metadata.last_agent_error;
    // Keep the identity-less fence on the explicit Resume path. Startup silent
    // restore owns identity-less restart fences, so mark this seeded incident as
    // an interrupted startup round that the automatic recovery path skips.
    metadata.startup_recovery = { phase: "interrupted" };
    db.prepare(
      "UPDATE task_sessions SET metadata = ?, state = 'WAITING_FOR_INPUT', error_message = '' WHERE id = ?",
    ).run(JSON.stringify(metadata), sessionId);
  });
}

// Only the synthetic submission should lack terminal evidence when the owner stops.
async function waitForSettledSetupPrompt(tmpDir: string, sessionId: string) {
  await expect
    .poll(
      () =>
        withDatabase(tmpDir, (db) =>
          db
            .prepare(
              "SELECT fully_settled_at IS NOT NULL AS settled FROM agent_delivery_submissions WHERE session_id = ? ORDER BY created_at DESC LIMIT 1",
            )
            .get(sessionId),
        ),
      { timeout: 30_000, message: "Waiting for the setup prompt to settle before interruption" },
    )
    .toMatchObject({ settled: 1 });
}

function seedUnprovenCompletion(tmpDir: string, submissionId: string) {
  withDatabase(tmpDir, (db) => {
    db.prepare(
      "UPDATE agent_delivery_submissions SET state = 'completed', outcome = 'completed', terminal_stream_id = '', terminal_sequence = 0, terminal_turn_id = '', fully_settled_at = NULL, payload_pruned_at = NULL WHERE id = ?",
    ).run(submissionId);
  });
}

async function expectDeliveryProjectionSettled(tmpDir: string, streamId: string) {
  await expect
    .poll(
      () =>
        withDatabase(tmpDir, (db) => {
          const cursor = db
            .prepare(
              "SELECT received_sequence, projected_sequence, remote_high_water FROM agent_delivery_cursors WHERE stream_id = ?",
            )
            .get(streamId) as
            | {
                received_sequence: number;
                projected_sequence: number;
                remote_high_water: number;
              }
            | undefined;
          return (
            !!cursor &&
            cursor.received_sequence === cursor.projected_sequence &&
            cursor.received_sequence >= cursor.remote_high_water
          );
        }),
      {
        timeout: 15_000,
        message:
          "delivery cursor must be fully projected before simulating an unproven SQL completion",
      },
    )
    .toBe(true);
}

type NativeResumeTrigger = {
  page: Page;
  api: ApiClient;
  taskId: string;
  sessionId: string;
  tmpDir: string;
  recoveryBlockId: string;
  submissionId: string;
  legacyFence: boolean;
  useRecoveryButton: boolean;
  afterResumeClick: (context: NativeResumeContext) => Promise<void>;
};

async function triggerNativeResume(input: NativeResumeTrigger) {
  try {
    if (input.legacyFence || input.useRecoveryButton) {
      const banner = input.page.getByTestId("failed-session-banner");
      await expect(banner).toBeVisible();
      if (input.legacyFence) {
        await expect(input.page.getByTestId("recovery-retry-connection-button")).toBeVisible();
        await expect(banner).toContainText(
          "Resume checks the saved conversation without sending the previous prompt again.",
        );
      }
      await assertDeliveryRecoveryGeometry(input.page, "recovery-resume-button");
      const resume = input.page.getByTestId("recovery-resume-button");
      if (test.info().project.name === "mobile-chrome") await resume.tap();
      else await resume.click();
      await input.afterResumeClick({
        page: input.page,
        api: input.api,
        taskId: input.taskId,
        sessionId: input.sessionId,
        session: new SessionPage(input.page),
      });
      await expect
        .poll(() => readRecovery(input.tmpDir, input.recoveryBlockId, input.submissionId).block, {
          timeout: 60_000,
        })
        .toMatchObject({ state: "resolved", authorized_action: "resume" });
      return;
    }
    await input.api.wsRequest("session.recover", {
      task_id: input.taskId,
      session_id: input.sessionId,
      action: "resume",
    });
  } catch (error) {
    await test.info().attach("native-resume-backend-log", {
      path: path.join(input.tmpDir, ".kandev/logs/backend-logs.log"),
      contentType: "text/plain",
    });
    await test.info().attach("native-resume-session", {
      body: JSON.stringify(await input.api.getTaskSession(input.sessionId)),
      contentType: "application/json",
    });
    throw error;
  }
}

function prepareReadinessFence(tmpDir: string, sessionId: string, recoveryBlockId: string) {
  const message = "The previous agent attempt ended before session readiness was confirmed.";
  const occurredAt = new Date().toISOString();
  return withDatabase(tmpDir, (db) => {
    const row = db.prepare("SELECT metadata FROM task_sessions WHERE id = ?").get(sessionId) as {
      metadata: string;
    };
    const metadata = JSON.parse(row.metadata) as Record<string, unknown>;
    metadata.last_agent_error = {
      message,
      stamp: "native-resume-readiness",
      scope: "session",
      phase: "resume",
      code: "generic_launch_failure",
      occurred_at: occurredAt,
    };
    db.prepare(
      "UPDATE task_sessions SET metadata = ?, state = 'FAILED', error_message = ? WHERE id = ?",
    ).run(JSON.stringify(metadata), message, sessionId);
    const block = db
      .prepare("SELECT id FROM session_recovery_blocks WHERE id = ? AND state = 'open'")
      .get(recoveryBlockId) as { id: string } | undefined;
    if (!block) throw new Error(`readiness recovery block ${recoveryBlockId} is not open`);
    return block.id;
  });
}

async function sendRecoveryInstruction(
  page: Page,
  session: SessionPage,
  useRetainedDraft: boolean,
) {
  if (!useRetainedDraft) {
    await session.sendMessageViaButton("/slow 1s");
    return;
  }
  const draft = session.activeChat().locator(".tiptap.ProseMirror:visible").first();
  await expect(draft).toContainText("/slow 1s");
  if (test.info().project.name === "mobile-chrome") await session.tapSubmitWhenReady();
  else await session.clickSubmitWhenReady();
}

async function createNativeResumeTask(api: ApiClient, seed: SeedData, agentProfileId?: string) {
  return api.createTaskWithAgent(
    seed.workspaceId,
    "Native resume clears interrupted notice",
    agentProfileId ?? seed.agentProfileId,
    {
      description: "/e2e:simple-message",
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      repository_ids: [seed.repositoryId],
      executor_profile_id: seed.worktreeExecutorProfileId,
    },
  );
}

type NativeRecoveryFixture = {
  seeded: NonNullable<ReturnType<typeof seedInterruptedPrompt>>;
  recoveryBlockId: string;
  absentIds: string[];
  originalMessages: Awaited<ReturnType<ApiClient["listSessionMessages"]>>["messages"];
};

async function prepareNativeRecoveryFixture({
  api,
  tmpDir,
  taskId,
  sessionId,
  executionId,
  legacy,
  legacyFence,
  unproven,
  useExistingRecovery,
}: {
  api: ApiClient;
  tmpDir: string;
  taskId: string;
  sessionId: string;
  executionId: string;
  legacy: NativeResumeScenario;
  legacyFence: boolean;
  unproven: boolean;
  useExistingRecovery: boolean;
}): Promise<NativeRecoveryFixture> {
  const seeded = useExistingRecovery
    ? await waitForOpenInterruptedPrompt(tmpDir, sessionId)
    : seedInterruptedPrompt(tmpDir, sessionId, executionId);
  if (!seeded)
    throw new Error(`session ${sessionId} has no open interrupted prompt recovery block`);
  let recoveryBlockId = seeded.blockId;
  if (legacyFence) seedLegacyFence(tmpDir, sessionId, seeded, recoveryBlockId, legacy);
  const absentIds = await seedAbsentPromptsAndCheckAdmission(
    api,
    tmpDir,
    { taskId, sessionId, sourceId: seeded.submissionId, blockId: recoveryBlockId },
    legacy === "absent",
  );
  const originalMessages = (await api.listSessionMessages(sessionId)).messages;
  if (unproven) {
    await expectDeliveryProjectionSettled(tmpDir, seeded.submission.stream_id);
    seedUnprovenCompletion(tmpDir, seeded.submissionId);
  }
  if (legacy === "readiness") {
    recoveryBlockId = prepareReadinessFence(tmpDir, sessionId, recoveryBlockId);
  }
  return { seeded, recoveryBlockId, absentIds, originalMessages };
}

async function waitForOpenInterruptedPrompt(tmpDir: string, sessionId: string) {
  let seeded: ReturnType<typeof findOpenInterruptedPrompt>;
  let lastError: unknown;
  try {
    await expect
      .poll(
        () => {
          try {
            seeded = findOpenInterruptedPrompt(tmpDir, sessionId);
            return seeded?.submission.state ?? false;
          } catch (error) {
            lastError = error;
            return false;
          }
        },
        {
          timeout: 30_000,
          message: "stopped live prompt should settle into an open interrupted recovery block",
        },
      )
      .toBe("interrupted_unknown");
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    throw new Error(`${message}; latest recovery read: ${String(lastError)}`, { cause: error });
  }
  if (!seeded) {
    throw new Error(`session ${sessionId} recovery was not readable: ${String(lastError)}`);
  }
  return seeded;
}

async function verifyNativeRecoverySettled({
  page,
  api,
  session,
  sessionId,
  native,
  tmpDir,
  recoveryBlockId,
  seeded,
  absentIds,
  originalMessages,
  legacy,
  legacyFence,
  unproven,
}: {
  page: Page;
  api: ApiClient;
  session: SessionPage;
  sessionId: string;
  native: unknown;
  tmpDir: string;
  recoveryBlockId: string;
  seeded: NonNullable<ReturnType<typeof seedInterruptedPrompt>>;
  absentIds: string[];
  originalMessages: Awaited<ReturnType<ApiClient["listSessionMessages"]>>["messages"];
  legacy: NativeResumeScenario;
  legacyFence: boolean;
  unproven: boolean;
}): Promise<void> {
  if (!legacyFence)
    await expect
      .poll(async () => {
        const { session: current } = await api.getTaskSession(sessionId);
        return (current.metadata?.agent_delivery_recovery as { phase?: string } | undefined)?.phase;
      })
      .toBe("restored");
  await page.reload();
  await session.waitForLoad();
  await expect
    .poll(async () => (await api.getTaskSession(sessionId)).session.state, {
      timeout: 60_000,
      message: "native Resume should leave the recovered session ready for input",
    })
    .toBe("WAITING_FOR_INPUT");
  await expect(page.getByTestId("failed-session-banner")).toHaveCount(0);
  await expect(page.getByTestId("delivery-recovery-result")).toHaveCount(0);
  expect((await api.getTaskSession(sessionId)).session.metadata?.acp).toEqual(native);
  expect(readRecovery(tmpDir, recoveryBlockId, seeded.submissionId)).toMatchObject({
    block: { state: "resolved", authorized_action: "resume" },
    submission: { state: unproven ? "completed" : "interrupted_unknown" },
  });
  await expectJournalRetirement(seeded.journalPath, seeded.submission);
  await expectAbsentPromptsRetired(tmpDir, seeded.journalPath, seeded.submission, absentIds);
  expect(
    (await api.listSessionMessages(sessionId)).messages
      .filter((item) => item.author_type === "user")
      .map((item) => item.id),
  ).toEqual(originalMessages.filter((item) => item.author_type === "user").map((item) => item.id));
  await expect(session.chat.getByText("simple mock response", { exact: false })).toHaveCount(1);
  await sendRecoveryInstruction(page, session, legacy === "readiness" || unproven);
  await expect(
    session.chat.getByText("Slow response complete after 1s.", { exact: false }),
  ).toBeVisible({ timeout: 30_000 });
}

async function prepareRecoveryDraft(
  session: SessionPage,
  scenario: NativeResumeScenario,
  tmpDir: string,
  sessionId: string,
) {
  if (scenario === "readiness" || scenario === "unproven") await session.fillMessage("/slow 1s");
  if (scenario === "unproven") await waitForSettledSetupPrompt(tmpDir, sessionId);
}

async function stopSetupSession(page: Page, api: ApiClient, taskId: string, sessionId: string) {
  // The active task view keeps renewing the durable owner and holds the journal
  // lock needed by the interruption fixture. Leave it before stopping the owner.
  await page.goto("/");
  await api.stopSession({ session_id: sessionId, force: true });
  await expect
    .poll(
      async () =>
        (
          await api.wsRequest<{ is_agent_running: boolean }>("task.session.status", {
            task_id: taskId,
            session_id: sessionId,
          })
        ).is_agent_running,
    )
    .toBe(false);
}

// @covers AC-PLATFORM-DURABLE-RESTART-RECONCILIATION-001.4
export async function verifyNativeResumeClearsRecoveryNotice(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  tmpDir: string,
  options: NativeResumeScenario | NativeResumeOptions = false,
) {
  const {
    legacy,
    agentProfileId,
    useExistingRecovery = false,
    resumeViaUI = false,
    checkOnly = false,
    skipStopAfterBeforeStop = false,
    beforeStop,
    beforeResumeClick,
    afterResumeClick,
  } = resumeScenario(options);
  const unproven = legacy === "unproven";
  const legacyFence = changesLegacyFence(legacy);
  const task = await createNativeResumeTask(api, seed, agentProfileId);
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.expectChatResponseVisible("simple mock response", 0, { timeout: 30_000 });
  const active = (await api.listTaskSessions(task.id)).sessions.find((item) => item.is_primary);
  if (!active) throw new Error("created task has no primary session");
  await expect
    .poll(
      async () =>
        (await api.listTaskSessions(task.id)).sessions.find((item) => item.id === active.id)?.state,
    )
    .toBe("WAITING_FOR_INPUT");
  const native = (await api.getTaskSession(active.id)).session.metadata?.acp;
  expect(native).toMatchObject({ session_id: expect.any(String) });
  await beforeStop({
    page,
    api,
    taskId: task.id,
    sessionId: active.id,
    session,
  });
  await prepareRecoveryDraft(session, legacy, tmpDir, active.id);
  if (!skipStopAfterBeforeStop) await stopSetupSession(page, api, task.id, active.id);
  const executionId = active.agent_execution_id;
  if (!executionId) throw new Error(`session ${active.id} has no active execution identity`);
  const recoveryFixture = await prepareNativeRecoveryFixture({
    api,
    tmpDir,
    taskId: task.id,
    sessionId: active.id,
    executionId,
    legacy,
    legacyFence,
    unproven,
    useExistingRecovery,
  });
  const { seeded, recoveryBlockId, absentIds, originalMessages } = recoveryFixture;
  await page.goto(`/t/${task.id}`);
  await session.waitForLoad();
  if (legacy === "readiness") {
    await expect(session.activeChat().locator(".tiptap.ProseMirror:visible")).toHaveCount(0);
    expect(
      (await api.listSessionMessages(active.id)).messages
        .filter((item) => item.author_type === "user")
        .map((item) => item.id),
    ).toEqual(
      originalMessages.filter((item) => item.author_type === "user").map((item) => item.id),
    );
  }
  const failedSessionBanner = page.getByTestId("failed-session-banner");
  await expect(failedSessionBanner).toContainText(
    "Kandev cannot confirm whether the agent processed your message.",
  );
  await beforeResumeClick({ page, api, taskId: task.id, sessionId: active.id, session });
  if (unproven) {
    // Resume remains available for uncertain delivery; Retry and Stop stay
    // usable alongside it.
    await expect(page.getByTestId("recovery-resume-button")).toBeVisible();
    await expect(page.getByTestId("recovery-retry-connection-button")).toBeVisible();
    await expect(page.getByTestId("recovery-stop-button")).toBeVisible();
  }
  if (checkOnly) return;
  await triggerNativeResume({
    page,
    api,
    taskId: task.id,
    sessionId: active.id,
    tmpDir,
    recoveryBlockId,
    submissionId: seeded.submissionId,
    legacyFence,
    useRecoveryButton: resumeViaUI,
    afterResumeClick,
  });
  await verifyNativeRecoverySettled({
    page,
    api,
    session,
    sessionId: active.id,
    native,
    tmpDir,
    recoveryBlockId,
    seeded,
    absentIds,
    originalMessages,
    legacy,
    legacyFence,
    unproven,
  });
}
