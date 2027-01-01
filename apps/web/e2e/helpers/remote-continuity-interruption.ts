import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { expect, test, type Page, type TestInfo } from "@playwright/test";
import { DatabaseSync } from "./node-sqlite";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { PrAssetCapture } from "./pr-asset-capture";
import type { ApiClient } from "./api-client";
import { createDelayedResumeProfile } from "./session-resume-prompt-queue";
import { SessionPage } from "../pages/session-page";
import { attachGatewayTrafficCapture } from "./ws-traffic";
import { verifyNativeResumeClearsRecoveryNotice } from "./native-resume-notice";
import {
  observeAgentRuntimeAvailability,
  waitForAgentRuntimeReplacement,
} from "./agent-runtime-availability";
import type { TaskSession } from "../../lib/types/http";

type RuntimeStoreWindow = Window & {
  __KANDEV_E2E_STORE__?: {
    getState: () => { agentRuntime: { status: string; runtime_epoch?: number } | null };
  };
};

type MockACPTraceEvent = {
  event: string;
  session_id: string;
  prompt?: string;
};

type InterruptionEvent = {
  phase: string;
  at: number;
  sessionIdentity: {
    taskId: string;
    sessionId: string;
    state: string;
    attemptId?: string;
    executionId?: string;
    queueIncarnationId?: string;
    runtime?: string;
    errorMessage?: string;
  };
  deliveryRecovery: {
    sessionId?: string;
    executionId?: string;
    phase?: string;
    submissionId?: string;
    streamId?: string;
    incarnationId?: string;
    harnessGeneration?: number;
  } | null;
  deliveryBlocks: Array<{
    id: string;
    reason: string;
    consumerReference?: string;
    submissionId?: string;
    streamId?: string;
    incarnationId: string;
    generation: number;
  }>;
  recoveryStatus?: string;
  recoveryDetailsAvailable?: boolean;
  recoveryStatusText?: string;
  detailsExpanded?: boolean;
};

type LocalExecutorProfile = { executor_id: string; executor_profile_id: string };

function assignSessionExecutorProfile(
  backend: BackendContext,
  sessionId: string,
  executorId: string,
  profileId: string,
) {
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const result = database
      .prepare(
        `UPDATE task_sessions
         SET executor_id = ?, executor_profile_id = ?, execution_profile_id = agent_profile_id
         WHERE id = ?`,
      )
      .run(executorId, profileId, sessionId);
    if (result.changes !== 1) {
      throw new Error(`expected to update session ${sessionId} with remote executor metadata`);
    }
  } finally {
    database.close();
  }
}

function assignSessionRuntime(backend: BackendContext, sessionId: string, runtime: string) {
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"));
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    const result = database
      .prepare("UPDATE executors_running SET runtime = ? WHERE session_id = ?")
      .run(runtime, sessionId);
    if (result.changes !== 1) {
      throw new Error(`expected to update session ${sessionId} with runtime ${runtime}`);
    }
  } finally {
    database.close();
  }
}

function optionalString(value: unknown): string | undefined {
  return typeof value === "string" ? value : undefined;
}

function interruptionSessionIdentity(session: TaskSession, backend: BackendContext) {
  return {
    taskId: session.task_id,
    sessionId: session.id,
    state: session.state,
    attemptId: optionalString(session.metadata?.agent_start_attempt_id),
    executionId: session.agent_execution_id,
    queueIncarnationId: session.queue_incarnation_id,
    runtime: readSessionRuntime(backend, session.id),
    errorMessage: session.error_message,
  };
}

function interruptionDeliveryRecovery(value: unknown): InterruptionEvent["deliveryRecovery"] {
  if (!value || typeof value !== "object") return null;
  const recovery = value as Record<string, unknown>;
  return {
    sessionId: optionalString(recovery.session_id),
    executionId: optionalString(recovery.agent_execution_id),
    phase: optionalString(recovery.phase),
    submissionId: optionalString(recovery.submission_id),
    streamId: optionalString(recovery.stream_id),
    incarnationId: optionalString(recovery.incarnation_id),
    harnessGeneration:
      typeof recovery.harness_generation === "number" ? recovery.harness_generation : undefined,
  };
}

function interruptionDeliveryBlocks(session: TaskSession): InterruptionEvent["deliveryBlocks"] {
  return (session.session_recovery_blocks ?? []).map((block) => ({
    id: block.id,
    reason: block.reason,
    consumerReference: block.consumer_reference,
    submissionId: block.delivery_submission_id,
    streamId: block.delivery_stream_id,
    incarnationId: block.incarnation_id,
    generation: block.expected_generation,
  }));
}

function readSessionExecutorProfile(backend: BackendContext, sessionId: string) {
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"), { readOnly: true });
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    return database
      .prepare("SELECT executor_id, executor_profile_id FROM task_sessions WHERE id = ?")
      .get(sessionId) as { executor_id: string; executor_profile_id: string } | undefined;
  } finally {
    database.close();
  }
}

function readSessionRuntime(backend: BackendContext, sessionId: string) {
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"), { readOnly: true });
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    return (
      database
        .prepare("SELECT runtime FROM executors_running WHERE session_id = ?")
        .get(sessionId) as { runtime: string } | undefined
    )?.runtime;
  } finally {
    database.close();
  }
}

function readSessionRuntimeIdentity(backend: BackendContext, sessionId: string) {
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"), { readOnly: true });
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    return database
      .prepare("SELECT agent_execution_id, runtime FROM executors_running WHERE session_id = ?")
      .get(sessionId) as { agent_execution_id: string; runtime: string } | undefined;
  } finally {
    database.close();
  }
}

function readSubmissionState(backend: BackendContext, submissionId: string) {
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"), { readOnly: true });
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    return (
      database
        .prepare("SELECT state FROM agent_delivery_submissions WHERE id = ?")
        .get(submissionId) as { state: string } | undefined
    )?.state;
  } finally {
    database.close();
  }
}

function readDeliveryRecoveryAction(backend: BackendContext, submissionId: string) {
  const database = new DatabaseSync(path.join(backend.tmpDir, "kandev.db"), { readOnly: true });
  try {
    database.exec("PRAGMA busy_timeout = 10000");
    return database
      .prepare(
        `SELECT state, authorized_action
         FROM session_recovery_blocks
         WHERE delivery_submission_id = ?
         ORDER BY created_at DESC
         LIMIT 1`,
      )
      .get(submissionId) as { state: string; authorized_action: string } | undefined;
  } finally {
    database.close();
  }
}

function readACPTrace(tracePath: string): MockACPTraceEvent[] {
  if (!fs.existsSync(tracePath)) return [];
  return fs
    .readFileSync(tracePath, "utf8")
    .split("\n")
    .filter(Boolean)
    .map((line) => JSON.parse(line) as MockACPTraceEvent);
}

async function recordEvent(
  events: InterruptionEvent[],
  api: ApiClient,
  backend: BackendContext,
  sessionId: string,
  event: Omit<
    InterruptionEvent,
    "at" | "sessionIdentity" | "deliveryRecovery" | "deliveryBlocks" | "recoveryStatus"
  >,
) {
  const { session } = await api.getTaskSession(sessionId);
  const deliveryRecovery = interruptionDeliveryRecovery(session.metadata?.agent_delivery_recovery);
  events.push({
    ...event,
    at: Date.now(),
    sessionIdentity: interruptionSessionIdentity(session, backend),
    deliveryRecovery,
    deliveryBlocks: interruptionDeliveryBlocks(session),
    recoveryStatus: deliveryRecovery?.phase ?? undefined,
  });
  return events.at(-1)!;
}

export async function remoteContinuityInterruptionScenario(options: {
  page: Page;
  apiClient: ApiClient;
  seedData: SeedData;
  backend: BackendContext;
  testInfo: TestInfo;
  prCapture: PrAssetCapture;
}) {
  const { page, apiClient, seedData, backend, testInfo, prCapture } = options;
  const mobile = testInfo.project.name === "mobile-chrome";
  const suffix = `${testInfo.project.name}-${process.pid}-${Date.now()}`;
  const tracePath = path.join(os.tmpdir(), `remote-continuity-interruption-${suffix}.jsonl`);
  fs.rmSync(tracePath, { force: true });

  const events: InterruptionEvent[] = [];
  let delayedProfileId = "";
  let remoteExecutorId = "";
  let remoteExecutorProfileId = "";
  let localExecutorProfile: LocalExecutorProfile | undefined;
  let taskId = "";
  let sessionId = "";
  let nativeSessionId = "";
  let interruptedPromptSubmissionId = "";
  let initialAttemptId = "";
  let initialExecutionId = "";
  let automaticResumeCount = 0;
  let localRuntime = "";
  let runtimeKill: { killed: boolean; process_id: number; runtime_epoch: number } | undefined;
  const releaseEnv = await backend.useEnv({ KANDEV_FEATURES_AGENT_SURVIVAL: "true" });
  try {
    const executor = await apiClient.createExecutor(
      `Interruption Sprite metadata ${suffix}`,
      "sprites",
    );
    remoteExecutorId = executor.id;
    const executorProfile = await apiClient.createExecutorProfile(executor.id, {
      name: `Interruption Sprite metadata ${suffix}`,
      config: { offline_budget_minutes: "15" },
      env_vars: [{ key: "SPRITES_API_TOKEN", value: "e2e-token" }],
      prepare_script: "",
      cleanup_script: "",
    });
    remoteExecutorProfileId = executorProfile.id;
    delayedProfileId = await createDelayedResumeProfile(apiClient, "40s");
    await apiClient.updateAgentProfile(delayedProfileId, {
      env_vars: [
        { key: "E2E_MOCK_AGENT_RESUME_DELAY", value: "40s" },
        { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
      ],
    });
    const traffic = attachGatewayTrafficCapture(page);
    const session = new SessionPage(page);
    await test.step("interrupt a live prompt by stopping its AgentCtl runtime", async () => {
      let baselineUserMessageIds: string[] = [];

      await verifyNativeResumeClearsRecoveryNotice(page, apiClient, seedData, backend.tmpDir, {
        legacy: false,
        agentProfileId: delayedProfileId,
        useExistingRecovery: true,
        // This scenario keeps the recovery block open for delayed automatic native restore.
        // Explicit UI Resume and no-resend coverage runs in both undelivered-prompt specs.
        checkOnly: true,
        skipStopAfterBeforeStop: true,
        beforeStop: async ({ api, taskId: currentTaskId, sessionId: currentSessionId }) => {
          taskId = currentTaskId;
          sessionId = currentSessionId;
          const initialSession = (await api.getTaskSession(currentSessionId)).session;
          initialAttemptId = String(initialSession.metadata?.agent_start_attempt_id ?? "");
          expect(initialAttemptId).toBeTruthy();
          initialExecutionId = initialSession.agent_execution_id ?? "";
          expect(initialExecutionId).toBeTruthy();
          localExecutorProfile = readSessionExecutorProfile(backend, currentSessionId);
          expect(localExecutorProfile?.executor_id).toBeTruthy();
          expect(localExecutorProfile?.executor_profile_id).toBeTruthy();
          localRuntime = readSessionRuntime(backend, currentSessionId) ?? "";
          expect(localRuntime).toBeTruthy();
          const native = initialSession.metadata?.acp;
          nativeSessionId = String(
            (native as Record<string, unknown> | undefined)?.session_id ?? "",
          );
          expect(nativeSessionId).toBeTruthy();
          const prompt = "/slow 120";
          await session.sendMessageViaButton(prompt);
          let submissionId = "";
          await expect
            .poll(
              async () => {
                const messages = (await api.listSessionMessages(currentSessionId)).messages;
                const message = messages.find(
                  (item) => item.author_type === "user" && item.content.trim() === prompt,
                );
                if (!message) return { submissionState: false, promptObserved: false };
                submissionId = `prompt:${message.id}`;
                interruptedPromptSubmissionId = submissionId;
                return {
                  submissionState: readSubmissionState(backend, submissionId) ?? false,
                  promptObserved: readACPTrace(tracePath).some(
                    (event) =>
                      event.event === "prompt" &&
                      event.session_id === nativeSessionId &&
                      event.prompt === prompt,
                  ),
                };
              },
              {
                timeout: 30_000,
                message:
                  "the mock agent should receive the long prompt while its submission remains in flight",
              },
            )
            .toEqual({ submissionState: "dispatching", promptObserved: true });
          await expect(
            session.activeChat().getByText("Running slow response", { exact: false }),
          ).toBeVisible({ timeout: 30_000 });
          expect(readSubmissionState(backend, submissionId)).toBe("dispatching");
          const messages = await api.listSessionMessages(currentSessionId);
          baselineUserMessageIds = messages.messages
            .filter((message) => message.author_type === "user")
            .map((message) => message.id);
          const runtime = await page.evaluate(
            () => (window as RuntimeStoreWindow).__KANDEV_E2E_STORE__?.getState().agentRuntime,
          );
          if (!runtime || runtime.status !== "available" || runtime.runtime_epoch === undefined) {
            throw new Error("local runtime is not available before the interruption");
          }
          const bootID = await api.getBackendBootID();
          await observeAgentRuntimeAvailability(page);
          expect(readSubmissionState(backend, submissionId)).toBe("dispatching");
          expect(
            readACPTrace(tracePath).filter(
              (event) =>
                event.event === "prompt" &&
                event.session_id === nativeSessionId &&
                event.prompt === prompt,
            ),
          ).toHaveLength(1);
          runtimeKill = await api.killLocalAgentRuntimeChild();
          expect(runtimeKill.killed).toBe(true);
          expect(runtimeKill.runtime_epoch).toBe(runtime.runtime_epoch);
          await waitForAgentRuntimeReplacement(page, runtime.runtime_epoch, bootID);
          await expect
            .poll(async () => {
              const { session: current } = await api.getTaskSession(currentSessionId);
              return (current.metadata?.agent_delivery_recovery as { phase?: string } | undefined)
                ?.phase;
            })
            .toBe("uncertain");
          expect(readSubmissionState(backend, submissionId)).toBe("interrupted_unknown");
          await expect
            .poll(
              () => {
                const runtimeIdentity = readSessionRuntimeIdentity(backend, currentSessionId);
                return Boolean(
                  runtimeIdentity?.agent_execution_id &&
                  runtimeIdentity.agent_execution_id !== initialExecutionId,
                );
              },
              {
                timeout: 30_000,
                message:
                  "the replacement runtime must publish its execution row before fixture metadata changes",
              },
            )
            .toBe(true);
          await recordEvent(events, api, backend, currentSessionId, {
            phase: "agent-runtime-killed",
          });
          assignSessionExecutorProfile(
            backend,
            currentSessionId,
            remoteExecutorId,
            remoteExecutorProfileId,
          );
          assignSessionRuntime(backend, currentSessionId, "sprites");
        },
        beforeResumeClick: async ({ api, sessionId: currentSessionId }) => {
          assignSessionExecutorProfile(
            backend,
            currentSessionId,
            remoteExecutorId,
            remoteExecutorProfileId,
          );
          assignSessionRuntime(backend, currentSessionId, "sprites");
          await expect(page.getByTestId("failed-session-banner")).toContainText(
            "Kandev cannot confirm whether the agent processed your message.",
          );
          const interrupted = await recordEvent(events, api, backend, currentSessionId, {
            phase: "interrupted-before-resume",
            recoveryDetailsAvailable: true,
          });
          expect(interrupted.sessionIdentity.sessionId).toBe(currentSessionId);
          expect(interrupted.sessionIdentity.taskId).toBe(taskId);
          expect(interrupted.sessionIdentity.state).not.toBe("RUNNING");
          expect(interrupted.sessionIdentity.attemptId).toBeTruthy();
          expect(interrupted.sessionIdentity.attemptId).not.toBe(initialAttemptId);
          expect(interrupted.sessionIdentity.executionId).not.toBe(initialExecutionId);
          expect(interrupted.deliveryRecovery?.executionId).toBe(initialExecutionId);
          expect(interrupted.sessionIdentity.runtime).toBe("sprites");
          const interruptedBlock = interrupted.deliveryBlocks.find(
            (block) => block.consumerReference === "agent_delivery",
          );
          expect(interruptedBlock).toMatchObject({
            reason: "unknown_prompt_outcome",
            submissionId: interruptedPromptSubmissionId,
            incarnationId: expect.any(String),
            generation: expect.any(Number),
          });
          expect(interruptedPromptSubmissionId).toBeTruthy();
          expect(readSubmissionState(backend, interruptedPromptSubmissionId)).toBe(
            "interrupted_unknown",
          );
          const remoteSession = (await api.getTaskSession(currentSessionId)).session;
          expect(readSessionExecutorProfile(backend, currentSessionId)).toEqual({
            executor_id: remoteExecutorId,
            executor_profile_id: remoteExecutorProfileId,
          });
          expect(remoteSession.recovery_summary).toBeDefined();
          const details = page.getByTestId("remote-continuity-details");
          await expect(page.getByTestId("recovery-resume-button")).toBeVisible();
          await expect(details).toBeVisible();
          if (mobile) await details.tap();
          else await details.click();
          const panel = page.getByTestId("remote-continuity-details-panel");
          await expect(panel).toBeVisible();
          if (mobile) await panel.getByRole("button", { name: "Close", exact: true }).tap();
          else await page.keyboard.press("Escape");
          await expect(panel).toBeHidden();
          await expect
            .poll(
              () =>
                readACPTrace(tracePath).filter(
                  (event) => event.event === "resume" && event.session_id === nativeSessionId,
                ).length,
            )
            .toBe(1);
          await page.reload();
          await session.waitForLoad();
          await expect(page.getByTestId("failed-session-banner")).toContainText(
            "Kandev cannot confirm whether the agent processed your message.",
          );
          const duringAutomaticResumeReload = await recordEvent(
            events,
            api,
            backend,
            currentSessionId,
            {
              phase: "interrupted-during-automatic-resume-reload",
              recoveryDetailsAvailable: true,
            },
          );
          expect(duringAutomaticResumeReload.sessionIdentity.state).not.toBe("WAITING_FOR_INPUT");
          await prCapture.screenshot(
            `remote-interruption-during-auto-resume-${testInfo.project.name}`,
            {
              caption:
                "The interrupted prompt warning survives reload while native restore is pending.",
            },
          );
          await expect
            .poll(async () => (await api.getTaskSession(currentSessionId)).session.state, {
              timeout: 60_000,
              message: "the delayed automatic native restore should settle after the reload",
            })
            .toBe("WAITING_FOR_INPUT");
          await expect
            .poll(() => readDeliveryRecoveryAction(backend, interruptedPromptSubmissionId), {
              timeout: 30_000,
              message: "automatic native restore should resolve the recovery block",
            })
            .toMatchObject({ state: "resolved", authorized_action: "silent_restart_restore" });
          expect(readSubmissionState(backend, interruptedPromptSubmissionId)).toBe(
            "interrupted_unknown",
          );
          automaticResumeCount = 1;
        },
      });

      expect(sessionId).toBeTruthy();
      const finalMessages = await apiClient.listSessionMessages(sessionId);
      const finalUserMessages = finalMessages.messages.filter(
        (message) => message.author_type === "user",
      );
      expect(
        finalUserMessages.filter((message) => message.content.trim() === "/slow 120"),
      ).toHaveLength(1);
      expect(
        finalUserMessages.map((message) => message.id).slice(0, baselineUserMessageIds.length),
      ).toEqual(baselineUserMessageIds);
      const trace = readACPTrace(tracePath);
      expect(
        trace.filter((event) => event.event === "resume" && event.session_id === nativeSessionId),
      ).toHaveLength(automaticResumeCount);
      expect(
        trace.filter(
          (event) =>
            event.event === "prompt" &&
            event.session_id === nativeSessionId &&
            event.prompt === "/slow 120",
        ),
      ).toHaveLength(1);
      expect(
        traffic.frames.filter(
          (frame) =>
            frame.direction === "sent" &&
            frame.action === "session.recover" &&
            frame.sessionId === sessionId,
        ),
      ).toHaveLength(0);
      expect(runtimeKill?.killed).toBe(true);
      const backendLogPath = path.join(backend.tmpDir, ".kandev/logs/backend-logs.log");
      const backendLog = fs.readFileSync(backendLogPath, "utf8");
      expect(backendLog).not.toContain("failed to reconnect sprite");
      await test.info().attach("real-transport-interruption-events.json", {
        body: JSON.stringify(
          {
            runtimeKill,
            snapshots: events,
            automaticRecoveryAction: readDeliveryRecoveryAction(
              backend,
              interruptedPromptSubmissionId,
            ),
            messageIdsBeforeResume: baselineUserMessageIds,
            messageIdsAfterResume: finalUserMessages.map((message) => message.id),
            recoverRequestCount: traffic.frames.filter(
              (frame) =>
                frame.direction === "sent" &&
                frame.action === "session.recover" &&
                frame.sessionId === sessionId,
            ).length,
            acpTrace: trace,
            remoteContinuitySummaryAvailable: events.some(
              (event) => event.recoveryDetailsAvailable === true,
            ),
            recoveryDetailsAvailableDuringResume: events
              .filter((event) => event.phase.includes("automatic-resume"))
              .map((event) => ({
                phase: event.phase,
                available: event.recoveryDetailsAvailable,
                statusText: event.recoveryStatusText,
                expanded: event.detailsExpanded,
              })),
          },
          null,
          2,
        ),
        contentType: "application/json",
      });
      await test.info().attach("real-transport-interruption-acp-trace.jsonl", {
        path: tracePath,
        contentType: "application/x-ndjson",
      });
    });
  } catch (error) {
    await test
      .info()
      .attach("real-transport-interruption-events-partial.json", {
        body: JSON.stringify({ runtimeKill, taskId, sessionId, snapshots: events }, null, 2),
        contentType: "application/json",
      })
      .catch(() => undefined);
    await test
      .info()
      .attach("real-transport-interruption-backend-log", {
        path: path.join(backend.tmpDir, ".kandev/logs/backend-logs.log"),
        contentType: "text/plain",
      })
      .catch(() => undefined);
    throw error;
  } finally {
    if (sessionId && localExecutorProfile) {
      assignSessionExecutorProfile(
        backend,
        sessionId,
        localExecutorProfile.executor_id,
        localExecutorProfile.executor_profile_id,
      );
      if (localRuntime) assignSessionRuntime(backend, sessionId, localRuntime);
    }
    if (taskId) await apiClient.deleteTask(taskId).catch(() => undefined);
    if (remoteExecutorProfileId)
      await apiClient.deleteExecutorProfile(remoteExecutorProfileId).catch(() => undefined);
    if (remoteExecutorId) await apiClient.deleteExecutor(remoteExecutorId).catch(() => undefined);
    if (delayedProfileId)
      await apiClient.deleteAgentProfile(delayedProfileId, true).catch(() => undefined);
    await releaseEnv();
  }
}
