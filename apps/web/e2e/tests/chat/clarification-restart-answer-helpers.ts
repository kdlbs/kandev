import { expect, type Page } from "@playwright/test";
import fs from "node:fs";
import path from "node:path";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { waitForSessionState } from "../../helpers/session";
import { readSessionRuntimeIdentity } from "../../helpers/session-resume-prompt-queue";
import type { ClarificationRequestMetadata } from "@/lib/types/http-agents";

const QUESTION_TITLE = "Inbox restart clarification";
const ANSWER_LABEL = "PostgreSQL";
const RESUME_DELAY_MS = 8_000;
const RECOVERY_MESSAGE =
  "The agent session needs recovery. Your answer is kept. Open the task to recover it, then try again.";

type TraceEvent = { event: string; session_id: string; prompt?: string };

function readACPTrace(tracePath: string): TraceEvent[] {
  if (!fs.existsSync(tracePath)) return [];
  return fs
    .readFileSync(tracePath, "utf8")
    .split("\n")
    .filter(Boolean)
    .flatMap((line) => {
      try {
        return [JSON.parse(line) as TraceEvent];
      } catch {
        return [];
      }
    });
}

async function createClarificationProfile(
  api: ApiClient,
  name: string,
  tracePath: string,
  environment: Array<{ key: string; value: string }>,
) {
  const { agents } = await api.listAgents();
  const owner = agents.find((agent) => agent.name === "mock-agent");
  if (!owner) throw new Error("mock-agent profile owner is missing");
  return api.createAgentProfile(owner.id, name, {
    model: "mock-fast",
    auto_fallback: false,
    env_vars: [{ key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath }, ...environment],
  });
}

async function createBlockedClarification(
  api: ApiClient,
  seed: SeedData,
  profileId: string,
  title: string,
) {
  const task = await api.createTaskWithAgent(seed.workspaceId, title, profileId, {
    description: "/e2e:clarification",
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
    repository_ids: [seed.repositoryId],
  });
  if (!task.session_id) throw new Error("restart clarification fixture has no session");
  await waitForSessionState(api, {
    taskId: task.id,
    sessionId: task.session_id,
    expectedState: "WAITING_FOR_INPUT",
    message: "The restart fixture should wait on its clarification before the backend restarts",
    timeout: 60_000,
  });
  const identity = await readSessionRuntimeIdentity(api, task.id, task.session_id);
  return { taskId: task.id, sessionId: task.session_id, nativeSessionId: identity.acpSessionId };
}

function isClarificationResponse(requestUrl: string, method: string): boolean {
  return method === "POST" && /\/api\/v1\/clarification\/[^/]+\/respond(?:\?|$)/.test(requestUrl);
}

export async function exerciseRestartedClarificationAnswers(options: {
  page: Page;
  api: ApiClient;
  seed: SeedData;
  backend: BackendContext;
  capture: PrAssetCapture;
  phone: boolean;
}): Promise<void> {
  const { page, api, seed, backend, capture, phone } = options;
  const surface = phone ? "phone" : "desktop";
  const suffix = `${surface}-${Date.now()}`;

  const delayedTrace = path.join(backend.tmpDir, `clarification-resume-${suffix}.jsonl`);
  const delayedProfile = await createClarificationProfile(
    api,
    `Clarification delayed resume ${suffix}`,
    delayedTrace,
    [{ key: "E2E_MOCK_AGENT_RESUME_DELAY", value: "8s" }],
  );
  const delayed = await createBlockedClarification(
    api,
    seed,
    delayedProfile.id,
    `${QUESTION_TITLE} ${surface}`,
  );
  await page.goto("/needs-you-inbox");
  const delayedRow = page
    .getByTestId("needs-you-inbox-row")
    .filter({ hasText: `${QUESTION_TITLE} ${surface}` });
  await expect(delayedRow).toBeVisible({ timeout: 30_000 });
  await capture.screenshot(`clarification-resume-${surface}`, {
    caption: `${surface === "phone" ? "Phone" : "Desktop"} Inbox question before delayed session recovery`,
  });

  const previousLoads = readACPTrace(delayedTrace).filter(
    (event) => event.event === "session_load" && event.session_id === delayed.nativeSessionId,
  ).length;
  let resumeLoadObservedAt = 0;
  await backend.restart({
    E2E_MOCK_AGENT_ACP_TRACE_FILE: delayedTrace,
    E2E_MOCK_AGENT_RESUME_DELAY: "8s",
  });
  await expect
    .poll(
      () => {
        const loads = readACPTrace(delayedTrace).filter(
          (event) => event.event === "session_load" && event.session_id === delayed.nativeSessionId,
        ).length;
        if (loads > previousLoads && resumeLoadObservedAt === 0) resumeLoadObservedAt = Date.now();
        return loads;
      },
      { timeout: 15_000, message: "the restarted mock agent should begin its delayed ACP load" },
    )
    .toBeGreaterThan(previousLoads);

  let responseStarts = 0;
  let firstResponseStartedAt = 0;
  const observeResponseStart = (request: import("@playwright/test").Request) => {
    if (!isClarificationResponse(request.url(), request.method())) return;
    responseStarts += 1;
    if (responseStarts === 1) firstResponseStartedAt = Date.now();
  };
  page.on("request", observeResponseStart);
  try {
    const responsePromise = page.waitForResponse(
      (response) => isClarificationResponse(response.url(), response.request().method()),
      { timeout: 60_000 },
    );
    await delayedRow.getByTestId("inbox-quick-answer").filter({ hasText: ANSWER_LABEL }).click();
    const response = await responsePromise;
    expect(response.status()).toBe(200);
    expect(responseStarts).toBe(1);
    expect(firstResponseStartedAt - resumeLoadObservedAt).toBeLessThan(RESUME_DELAY_MS);
    await expect(delayedRow).toHaveCount(0, { timeout: 30_000 });
    await expect
      .poll(
        () =>
          readACPTrace(delayedTrace).filter(
            (event) =>
              event.event === "prompt" &&
              event.session_id === delayed.nativeSessionId &&
              event.prompt?.includes(ANSWER_LABEL),
          ).length,
        { timeout: 30_000, message: "the resumed agent should receive the answer once" },
      )
      .toBe(1);
    const answeredMessages = (await api.listSessionMessages(delayed.sessionId)).messages.filter(
      (message) =>
        message.type === "clarification_request" && message.metadata?.status === "answered",
    );
    expect(answeredMessages).toHaveLength(1);
  } finally {
    page.off("request", observeResponseStart);
  }

  const recoveryTrace = path.join(backend.tmpDir, `clarification-recovery-${suffix}.jsonl`);
  const recoveryProfile = await createClarificationProfile(
    api,
    `Clarification unsupported recovery ${suffix}`,
    recoveryTrace,
    [{ key: "E2E_MOCK_AGENT_DISABLE_SESSION_LOAD", value: "true" }],
  );
  const recovery = await createBlockedClarification(
    api,
    seed,
    recoveryProfile.id,
    `${QUESTION_TITLE} recovery ${surface}`,
  );
  await page.goto("/needs-you-inbox");
  const recoveryTitle = `${QUESTION_TITLE} recovery ${surface}`;
  const recoveryRow = page.getByTestId("needs-you-inbox-row").filter({ hasText: recoveryTitle });
  await expect(recoveryRow).toBeVisible({ timeout: 30_000 });
  const promptCountBeforeRestart = readACPTrace(recoveryTrace).filter(
    (event) => event.event === "prompt" && event.session_id === recovery.nativeSessionId,
  ).length;

  await backend.restart({
    E2E_MOCK_AGENT_ACP_TRACE_FILE: recoveryTrace,
    E2E_MOCK_AGENT_DISABLE_SESSION_LOAD: "true",
  });
  await expect
    .poll(
      async () =>
        (await api.getTaskSession(recovery.sessionId)).session.session_recovery_blocks?.some(
          (block) => block.consumer_reference === "agent_delivery",
        ) ?? false,
      { timeout: 30_000, message: "unsupported session load should publish its recovery block" },
    )
    .toBe(true);

  let recoveryResponseCount = 0;
  const observeRecoveryResponse = (request: import("@playwright/test").Request) => {
    if (isClarificationResponse(request.url(), request.method())) recoveryResponseCount += 1;
  };
  page.on("request", observeRecoveryResponse);
  try {
    const responsePromise = page.waitForResponse(
      (response) => isClarificationResponse(response.url(), response.request().method()),
      { timeout: 60_000 },
    );
    await recoveryRow.getByTestId("inbox-quick-answer").filter({ hasText: ANSWER_LABEL }).click();
    const response = await responsePromise;
    expect(response.status()).toBe(503);
    expect(await response.json()).toMatchObject({ code: "session_recovery_required" });
    await expect(recoveryRow.getByRole("alert")).toContainText(RECOVERY_MESSAGE);
    expect(recoveryResponseCount).toBe(1);

    const toggle = recoveryRow.getByTestId("needs-you-inbox-row-toggle");
    await toggle.click();
    await expect(recoveryRow.getByRole("alert")).toHaveCount(1);
    await expect(recoveryRow.getByRole("alert")).toContainText(RECOVERY_MESSAGE);
    await expect(recoveryRow.getByTestId("clarification-overlay")).toContainText(RECOVERY_MESSAGE);
    await capture.screenshot(`clarification-recovery-expanded-${surface}`, {
      caption: `${surface === "phone" ? "Phone" : "Desktop"} Inbox keeps one actionable recovery message in the expanded question`,
    });
    await toggle.click();

    const retry = recoveryRow.getByRole("button", { name: "Retry", exact: true });
    await expect(retry).toBeVisible();
    const answer = recoveryRow.getByTestId("inbox-quick-answer").filter({ hasText: ANSWER_LABEL });
    await expect(answer).toBeEnabled();
    if (phone) {
      const box = await retry.boundingBox();
      expect(box, "phone retry should have a visible touch target").not.toBeNull();
      expect(box!.height).toBeGreaterThanOrEqual(44);
      const alert = await recoveryRow.getByRole("alert").boundingBox();
      expect(alert!.height, "the touch target should not separate the lines").toBeLessThan(60);
      await assertNoDocumentHorizontalOverflow(page);
    }
    await capture.screenshot(`clarification-recovery-collapsed-${surface}`, {
      caption: `${surface === "phone" ? "Phone" : "Desktop"} Inbox keeps the recovery message and retry beside its quick answer`,
    });

    const { messages: recoveryMessages } = await api.listSessionMessages(recovery.sessionId);
    const recoveryQuestionMessage = recoveryMessages.find(
      (message) =>
        message.type === "clarification_request" && message.metadata?.status === "pending",
    );
    const recoveryMetadata = recoveryQuestionMessage?.metadata as
      | ClarificationRequestMetadata
      | undefined;
    const postgresOption = recoveryMetadata?.question.options.find(
      (option) => option.label === ANSWER_LABEL,
    );
    if (!recoveryMetadata || !postgresOption) {
      throw new Error("recovery question should include the selected PostgreSQL option");
    }
    const retryRequestPromise = page.waitForRequest(
      (candidate) => isClarificationResponse(candidate.url(), candidate.method()),
      { timeout: 60_000 },
    );
    const retryResponsePromise = page.waitForResponse(
      (candidate) => isClarificationResponse(candidate.url(), candidate.request().method()),
      { timeout: 60_000 },
    );
    await retry.click();
    const [retryRequest, retryResponse] = await Promise.all([
      retryRequestPromise,
      retryResponsePromise,
    ]);
    expect(retryResponse.status()).toBe(503);
    expect(retryRequest.postDataJSON()).toMatchObject({
      answers: [
        {
          question_id: recoveryMetadata.question.id,
          selected_options: [postgresOption.option_id],
        },
      ],
    });
    expect(recoveryResponseCount).toBe(2);
    await expect(recoveryRow.getByRole("alert")).toContainText(RECOVERY_MESSAGE);

    const { messages } = await api.listSessionMessages(recovery.sessionId);
    expect(
      messages.some(
        (message) =>
          message.type === "clarification_request" && message.metadata?.status === "pending",
      ),
    ).toBe(true);
    expect(
      readACPTrace(recoveryTrace).filter(
        (event) => event.event === "prompt" && event.session_id === recovery.nativeSessionId,
      ),
    ).toHaveLength(promptCountBeforeRestart);
  } finally {
    page.off("request", observeRecoveryResponse);
  }
}
