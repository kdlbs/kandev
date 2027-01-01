import { openPhoneTaskContext } from "./phone-task-navigation";
import { startContinuityProvider } from "./remote-continuity-agentctl";
import { expect, type TestInfo } from "@playwright/test";
import type { BackendContext } from "../fixtures/backend";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import type { PrAssetCapture } from "./pr-asset-capture";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import { SessionPage } from "../pages/session-page";
import {
  activeLunaSummary,
  cleanupContinuityRestartFixture,
  healthySummary,
  LUNA_ATTACHMENT,
  LUNA_DRAFT,
  OPUS_DRAFT,
  queueSnapshot,
  readContinuityInventory,
  readContinuityOwnership,
  seedContinuityRestartFixture,
  readRetainedWorkspaceHash,
  stoppedResumeSummary,
  type ContinuityRestartFixture,
} from "./remote-continuity-restart-fixture";
import {
  installRecoveryTransport,
  type RecoveryTransport,
} from "./remote-continuity-restart-transport";
import {
  activate,
  activeEditor,
  activeSubmit,
  activeSummary,
  attachDraftFile,
  captureSurface,
  expectDesktopIndicator,
  expectMobilePillIndicator,
  expectMobileRowIndicator,
  inspectRecoveryDetails,
  switchToSession,
  verifyCloudFacts,
  verifyStalledMarker,
  type ContinuityUiContext,
} from "./remote-continuity-restart-ui";

type RestartJourneyContext = ContinuityUiContext & {
  apiClient: ApiClient;
  backend: BackendContext;
  testInfo: TestInfo;
  fixture: ContinuityRestartFixture;
  transport: RecoveryTransport;
  provider: Awaited<ReturnType<typeof startContinuityProvider>>;
};

type RestartEvidence = {
  wakeTransitions: number;
  initialLunaMessageIds: string[];
  initialOpusMessageIds: string[];
  finalLunaMessageIds: string[];
  queueBefore: unknown;
  queueAfterRestart: unknown;
  queueAfterRecovery: unknown;
  fileHashBefore: string;
  fileHashAfterRestart: string;
  ownershipMatchedAfterRestart: boolean;
};

async function verifyBeforeRestart(
  apiClient: ApiClient,
  fixture: ContinuityRestartFixture,
): Promise<void> {
  for (const session of [fixture.opus, fixture.luna]) {
    const { session: current } = await apiClient.getTaskSession(session.id);
    expect(current.name).toBe(session.name);
    expect(current.recovery_summary?.connection).toBe("connected");
    expect(current.recovery_summary?.history_integrity).toBe("verified");
    expect(current.recovery_summary?.output_recovery).toBe("journaled");
  }
  expect(queueSnapshot(await apiClient.getQueueStatus(fixture.luna.queueIdentity))).toEqual(
    queueSnapshot(fixture.queueBefore),
  );
}

async function verifyAfterRestart(
  apiClient: ApiClient,
  backend: BackendContext,
  fixture: ContinuityRestartFixture,
  evidence: RestartEvidence,
): Promise<void> {
  for (const session of [fixture.opus, fixture.luna]) {
    expect(readContinuityInventory(backend, session.id)).toEqual(session.inventory.rows);
    const messages = await apiClient.listSessionMessages(session.id);
    const projected = messages.messages
      .filter((message) => message.type === "message")
      .map((message) => ({ id: message.id, content: message.content }));
    expect(projected).toEqual(session.inventory.rows);
  }
  expect(readContinuityOwnership(backend, fixture.taskId)).toBe(fixture.ownershipBefore);
  evidence.ownershipMatchedAfterRestart = true;
  const fileHashAfter = readRetainedWorkspaceHash(backend, fixture);
  expect(fileHashAfter).toBe(fixture.fileHashBefore);
  evidence.fileHashAfterRestart = fileHashAfter;
  const queueAfter = queueSnapshot(await apiClient.getQueueStatus(fixture.luna.queueIdentity));
  expect(queueAfter).toEqual(queueSnapshot(fixture.queueBefore));
  evidence.queueAfterRestart = queueAfter;
  for (const session of [fixture.opus, fixture.luna]) {
    const { session: current } = await apiClient.getTaskSession(session.id);
    expect(current.recovery_summary?.connection).not.toBe("connected");
  }
}

async function prepareSummaries(
  apiClient: ApiClient,
  fixture: ContinuityRestartFixture,
  transport: RecoveryTransport,
): Promise<void> {
  for (const session of [fixture.opus, fixture.luna]) {
    const { session: current } = await apiClient.getTaskSession(session.id);
    if (!current.recovery_summary) throw new Error(`No persisted summary for ${session.name}`);
    transport.setBase(session.id, current.recovery_summary);
  }
  transport.bump(fixture.opus.id, healthySummary());
  transport.bump(
    fixture.luna.id,
    activeLunaSummary({ last_progress_at: new Date().toISOString() }),
  );
}

async function reloadWithCurrentSummaries(
  ctx: RestartJourneyContext,
  fixture: ContinuityRestartFixture,
): Promise<void> {
  const generation = ctx.transport.connectionGeneration();
  await ctx.page.reload();
  await ctx.session.waitForLoad();
  await ctx.transport.waitForConnection(generation);
  ctx.transport.sendCurrent();
  await expect(ctx.session.activeChat().getByTestId("chat-input-area")).toBeVisible();
  await switchToSession(ctx, fixture.luna);
}

async function expectQuietProgress(ctx: RestartJourneyContext, message: string) {
  const cloud = ctx.page.getByTestId("executor-settings-button").filter({ visible: true });
  await expect(cloud).toHaveCount(1);
  await expect(ctx.page.getByTestId("executor-recovery-progress")).toHaveText(message);
  await expect(cloud.getByTestId("executor-settings-button-spinner")).toBeVisible();
  await expect(activeSummary(ctx)).toHaveCount(0);
  await expect(ctx.session.activeChat().getByTestId("session-recovery-card")).toHaveCount(0);
}

async function verifyCheckingDraftAndWake(ctx: RestartJourneyContext): Promise<void> {
  const { fixture, mobile } = ctx;
  await expectQuietProgress(ctx, "Checking saved messages");
  if (!mobile) {
    const cloud = ctx.page
      .getByTestId("executor-settings-button")
      .filter({ visible: true })
      .first();
    await ctx.page.mouse.move(0, 0);
    await cloud.focus();
    await ctx.page.keyboard.press("Enter");
    await expect(ctx.page.getByTestId("remote-continuity-detail-stage")).toContainText(
      "Checking saved messages",
    );
    await expect(ctx.page.getByTestId("executor-settings-popover")).toBeFocused();
    await ctx.page.keyboard.press("Escape");
    await expect(ctx.page.getByTestId("executor-settings-popover")).toBeHidden();
    await expect(cloud).toBeFocused();
  }
  await expect(activeSubmit(ctx)).toBeDisabled();
  await expect(activeEditor(ctx)).toHaveAttribute("contenteditable", "true");
  await expect(ctx.session.activeChat().getByText(fixture.quotaHistoryText)).toBeVisible();
  if (mobile) {
    await expectMobilePillIndicator(ctx, fixture.luna, "progress");
    await expectMobilePillIndicator(ctx, fixture.opus, null);
    await openPhoneTaskContext(ctx.page);
    await expectMobileRowIndicator(ctx, fixture.luna, "progress");
    await expectMobileRowIndicator(ctx, fixture.opus, null);
    await ctx.page.getByTestId(`mobile-session-row-${fixture.luna.id}`).tap();
  } else {
    await expectDesktopIndicator(ctx, fixture.luna, "progress");
    await expectDesktopIndicator(ctx, fixture.opus, null);
  }
  await captureSurface(
    ctx,
    "checking",
    "Only Luna shows a session check. The conversation remains in place.",
  );
  await activeEditor(ctx).fill(LUNA_DRAFT);
  await activeEditor(ctx).press("Control+Enter");
  expect(ctx.transport.messageAdds).toHaveLength(0);
  await expect(activeEditor(ctx)).toHaveText(LUNA_DRAFT);
  // Routine checking refuses without a notice.
  await expect(refusedSendToast(ctx)).toHaveCount(0);
  await attachDraftFile(ctx, LUNA_ATTACHMENT, "preserved attachment bytes\n");
  await expect(activeSubmit(ctx)).toBeDisabled();

  ctx.transport.bump(
    fixture.luna.id,
    activeLunaSummary({ stage: "waking", last_progress_at: new Date().toISOString() }),
  );

  await expectQuietProgress(ctx, "Waking Sprite");
  await captureSurface(
    ctx,
    "waking",
    "One shared foreground check moves from checking to waking Sprite.",
  );

  ctx.transport.bump(
    fixture.luna.id,
    activeLunaSummary({
      stage: "checking",
      last_progress_at: new Date(Date.now() - 16_000).toISOString(),
    }),
  );
  await expectQuietProgress(ctx, "Still checking saved messages");
  await captureSurface(
    ctx,
    "slow",
    "After 15 seconds without progress the cloud explains the delay.",
  );
  await assertNoDocumentHorizontalOverflow(ctx.page, "recovery restart slow");
}

async function verifyReloadAndHealthySibling(
  ctx: RestartJourneyContext,
  evidence: RestartEvidence,
): Promise<void> {
  const { fixture, mobile } = ctx;
  await reloadWithCurrentSummaries(ctx, fixture);
  await expectQuietProgress(ctx, "Still checking saved messages");
  await expect(activeEditor(ctx)).toHaveText(LUNA_DRAFT);
  await expect(ctx.session.activeChat().getByText(LUNA_ATTACHMENT, { exact: false })).toBeVisible();
  expect(ctx.transport.messageAdds).toHaveLength(0);
  await expect(activeSubmit(ctx)).toBeDisabled();

  await switchToSession(ctx, fixture.opus);
  await expect(activeSummary(ctx)).toHaveCount(0);
  await expect(activeEditor(ctx)).toHaveAttribute("contenteditable", "true");
  await activeEditor(ctx).fill(OPUS_DRAFT);
  await expect(activeEditor(ctx)).toHaveText(OPUS_DRAFT);
  await expect(activeSubmit(ctx)).toBeEnabled();
  if (mobile) await expectMobilePillIndicator(ctx, fixture.opus, null);
  else await expectDesktopIndicator(ctx, fixture.opus, null);
  await switchToSession(ctx, fixture.luna);
  await expect(activeEditor(ctx)).toHaveText(LUNA_DRAFT);
  await expect(ctx.session.activeChat().getByText(LUNA_ATTACHMENT, { exact: false })).toBeVisible();
  expect(ctx.transport.messageAdds).toHaveLength(0);
  evidence.initialLunaMessageIds = fixture.luna.inventory.rows.map((row) => row.id);
  evidence.initialOpusMessageIds = fixture.opus.inventory.rows.map((row) => row.id);
}

function refusedSendToast(ctx: RestartJourneyContext) {
  return ctx.page.getByTestId("toast-message").filter({ hasText: "Message not sent" });
}

// @covers AC-PLATFORM-REMOTE-CONTINUITY-005.12
async function verifyRefusedSend(ctx: RestartJourneyContext, cause: string): Promise<void> {
  const send = activeSubmit(ctx);
  if (ctx.mobile) {
    expect((await send.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    // Playwright treats aria-disabled as disabled; force still delivers a real tap.
    await send.tap({ force: true });
  } else {
    await activeEditor(ctx).press("Control+Enter");
  }
  const toast = refusedSendToast(ctx);
  await expect(toast).toContainText(cause);
  await captureSurface(ctx, "refused-send", "A refused send says why and keeps the draft.");
  expect(ctx.transport.messageAdds).toHaveLength(0);
  await expect(activeEditor(ctx)).toHaveText(LUNA_DRAFT);
  await expect(ctx.session.activeChat().getByText(LUNA_ATTACHMENT, { exact: false })).toBeVisible();
}

async function verifyBlockedDetailsAndCloud(ctx: RestartJourneyContext): Promise<void> {
  const { fixture, mobile } = ctx;
  const summary = activeSummary(ctx);
  ctx.transport.bump(
    fixture.luna.id,
    activeLunaSummary({
      stage: "waking",
      reason: "provider_timeout",
      recheck_allowed: true,
      last_progress_at: new Date().toISOString(),
    }),
  );
  await expect(summary).toHaveAttribute("data-progress", "blocked");
  await expect(summary).toHaveAttribute("data-reason", "provider_timeout");
  await expect(summary).toHaveAttribute("data-send-blocked", "true");
  await expect(summary).toHaveClass(/amber/);
  await expect(summary.getByTestId("remote-continuity-warning")).toContainText(
    "The provider timed out.",
  );
  await expect(summary.getByTestId("remote-continuity-warning")).toContainText(
    "Select Check again to retry.",
  );
  await expect(
    summary.getByTestId("remote-continuity-warning").locator(".animate-spin"),
  ).toHaveCount(0);
  await expect(summary.getByTestId("remote-continuity-check-again")).toBeEnabled();
  await expect(activeSubmit(ctx)).toBeDisabled();
  await expect(activeEditor(ctx)).toHaveText(LUNA_DRAFT);
  await verifyRefusedSend(ctx, "The provider timed out.");
  if (mobile) {
    await expectMobilePillIndicator(ctx, fixture.luna, "attention");
    await expectMobileRowIndicatorAfterOpen(ctx, fixture, "attention");
  } else {
    await expectDesktopIndicator(ctx, fixture.luna, "attention");
    await expectDesktopIndicator(ctx, fixture.opus, null);
  }
  await captureSurface(
    ctx,
    "blocked",
    "A definitive blocker replaces the spinner with cause and next step.",
  );
  await inspectRecoveryDetails(ctx, fixture.luna.name, {
    stage: "The provider timed out.",
    "next-step": "Select Check again to retry.",
    connection: "Reconnecting",
    history: "Saved messages haven't been checked",
  });
  await verifyCloudFacts(ctx, fixture.luna.name);
  ctx.transport.bump(
    fixture.luna.id,
    activeLunaSummary({ reason: "missing_submission", recheck_allowed: true }),
  );
  await expect(summary.getByRole("button", { name: "Review session" })).toBeVisible();
  await expect(summary.getByTestId("remote-continuity-warning")).toContainText(
    "avoid sending it twice",
  );
  await expect(summary.getByTestId("remote-continuity-check-again")).toBeEnabled();
  await ctx.page.screenshot({ path: ctx.testInfo.outputPath("review-session.png") });
  await inspectRecoveryDetails(
    ctx,
    fixture.luna.name,
    {
      stage: "The last saved prompt could not be verified.",
      "next-step": "Review the session first to avoid sending it twice.",
    },
    ctx.testInfo.outputPath("review-details.png"),
  );
  await assertNoDocumentHorizontalOverflow(ctx.page, "recovery restart blocked");
}

async function expectMobileRowIndicatorAfterOpen(
  ctx: RestartJourneyContext,
  fixture: ContinuityRestartFixture,
  indicator: "progress" | "attention",
): Promise<void> {
  await openPhoneTaskContext(ctx.page);
  await expectMobileRowIndicator(ctx, fixture.luna, indicator);
  await expectMobileRowIndicator(ctx, fixture.opus, null);
  await ctx.page.getByTestId(`mobile-session-row-${fixture.luna.id}`).tap();
}

async function verifyRechecksAndRecovery(ctx: RestartJourneyContext): Promise<void> {
  const { fixture } = ctx;
  const summary = activeSummary(ctx);
  const checkAgain = summary.getByTestId("remote-continuity-check-again");
  await activate(ctx, checkAgain);
  await ctx.transport.waitForRequestCount(1);
  await expect(checkAgain).toBeDisabled();
  await expect(checkAgain).toHaveAttribute("aria-busy", "true");
  await expect(checkAgain).toContainText("Checking again...");
  await checkAgain.evaluate((element) => (element as HTMLButtonElement).click());
  expect(ctx.transport.requests).toHaveLength(1);
  ctx.provider.releaseFirst();
  await ctx.transport.waitForOutcome(0, "blocked");
  expect(ctx.provider.proofReads).not.toContain(fixture.luna.id);
  expect(ctx.provider.receipts).toHaveLength(0);
  expect(ctx.provider.wakeCount()).toBe(1);
  await expect
    .poll(
      async () => {
        const sibling = await ctx.apiClient.getTaskSession(fixture.opus.id);
        return sibling.session.recovery_summary?.connection;
      },
      { timeout: 20_000 },
    )
    .toBe("connected");
  await expect(checkAgain).toBeEnabled();
  await expect(checkAgain).toContainText("Check again");
  expect(ctx.transport.requests).toHaveLength(1);
  expect(ctx.transport.messageAdds).toHaveLength(0);

  ctx.provider.holdProof();
  await activate(ctx, checkAgain);
  await ctx.transport.waitForRequestCount(2);
  await expect(checkAgain).toBeDisabled();
  await switchToSession(ctx, fixture.opus);
  await expect(activeSummary(ctx)).toHaveCount(0);
  await expect(activeEditor(ctx)).toHaveText(OPUS_DRAFT);
  await expect(activeSubmit(ctx)).toBeEnabled();
  if (ctx.mobile) {
    await openPhoneTaskContext(ctx.page);
    await expectMobileRowIndicator(ctx, fixture.luna, "attention");
    await expectMobileRowIndicator(ctx, fixture.opus, null);
    await captureSurface(
      ctx,
      "healthy-sibling",
      "Opus remains interactive while Luna needs attention.",
    );
    await ctx.page.getByTestId(`mobile-session-row-${fixture.opus.id}`).tap();
  } else {
    await expectDesktopIndicator(ctx, fixture.luna, "attention");
    await expectDesktopIndicator(ctx, fixture.opus, null);
    await captureSurface(
      ctx,
      "healthy-sibling",
      "Opus remains interactive while Luna needs attention.",
    );
  }
  expect(ctx.provider.receipts).toHaveLength(0);
  expect(ctx.provider.proofReads).not.toContain(fixture.luna.id);
  ctx.provider.releaseProof();
  await ctx.transport.waitForOutcome(1, "attached");
  expect(ctx.transport.requests.map((request) => request.sessionId)).toEqual([
    fixture.luna.id,
    fixture.luna.id,
  ]);
  expect(ctx.provider.proofReads).toContain(fixture.luna.id);
  expect(ctx.provider.proofReads).toContain(fixture.opus.id);
  expect(ctx.provider.wakeCount()).toBe(1);
  expect(readRetainedWorkspaceHash(ctx.backend, fixture)).toBe(fixture.fileHashBefore);
  expect(readContinuityOwnership(ctx.backend, fixture.taskId)).toBe(fixture.ownershipBefore);
  const recovered = await ctx.apiClient.getTaskSession(fixture.luna.id);
  expect(recovered.session.recovery_summary?.connection).toBe("connected");
  expect(recovered.session.recovery_summary?.history_integrity).toBe("verified");
  ctx.transport.endPreview();
  await reloadWithCurrentSummaries(ctx, fixture);
  await switchToSession(ctx, fixture.opus);
  await expect(activeSummary(ctx)).toHaveCount(0);
  await expect(activeEditor(ctx)).toHaveText(OPUS_DRAFT);
  await expect(activeSubmit(ctx)).toBeEnabled();
  expect(ctx.transport.messageAdds).toHaveLength(0);

  await switchToSession(ctx, fixture.luna);
  await expect(activeSummary(ctx)).toHaveCount(0);
  await expect(activeEditor(ctx)).toHaveText(LUNA_DRAFT);
  await expect(ctx.session.activeChat().getByText(LUNA_ATTACHMENT, { exact: false })).toBeVisible();
  await expect(activeSubmit(ctx)).toBeEnabled();
  await expect(ctx.session.activeChat().getByText(fixture.quotaHistoryText)).toBeVisible();
  expect(ctx.transport.messageAdds).toHaveLength(0);
  if (ctx.mobile) await expectMobilePillIndicator(ctx, fixture.luna, null);
  else await expectDesktopIndicator(ctx, fixture.luna, null);
  await captureSurface(
    ctx,
    "restored",
    "Verified recovery clears the notice and restores the preserved draft.",
  );
  expect(readContinuityInventory(ctx.backend, fixture.luna.id)).toEqual(
    fixture.luna.inventory.rows,
  );
}

async function verifyExplicitSendAndStopped(
  ctx: RestartJourneyContext,
  evidence: RestartEvidence,
): Promise<void> {
  const { fixture, mobile } = ctx;
  const summary = activeSummary(ctx);
  const { session: current } = await ctx.apiClient.getTaskSession(fixture.luna.id);
  if (!current.recovery_summary) throw new Error("Missing attached session summary");
  ctx.transport.setBase(fixture.luna.id, current.recovery_summary);
  ctx.transport.bump(fixture.luna.id, stoppedResumeSummary());
  await expect(summary).toHaveAttribute("data-state", "stopped");
  await expect(summary).toContainText("Agent stopped.");
  const resume = summary.getByTestId("remote-continuity-resume");
  await expect(resume).toBeVisible();
  await expect(resume).toBeEnabled();
  await expect(summary.getByTestId("remote-continuity-check-again")).toHaveCount(0);
  if (mobile) {
    expect((await resume.boundingBox())?.height ?? 0).toBeGreaterThanOrEqual(44);
    await expectMobilePillIndicator(ctx, fixture.luna, "attention");
    await expectMobileRowIndicatorAfterOpen(ctx, fixture, "attention");
  } else {
    await expectDesktopIndicator(ctx, fixture.luna, "attention");
  }
  await expect(ctx.session.activeChat().getByText(fixture.quotaHistoryText)).toBeVisible();
  await captureSurface(
    ctx,
    "stopped",
    "Only a verified stopped session offers Resume in the composer.",
  );

  // Discard the presentation fixtures and use only server state for the explicit send.
  ctx.transport.endPreview();
  await reloadWithCurrentSummaries(ctx, fixture);
  await expect(summary).toHaveCount(0);
  await expect(activeEditor(ctx)).toHaveText(LUNA_DRAFT);
  await expect(activeSubmit(ctx)).toBeEnabled();
  if (mobile) await expectMobilePillIndicator(ctx, fixture.luna, null);
  else await expectDesktopIndicator(ctx, fixture.luna, null);

  await activate(ctx, activeSubmit(ctx));
  await expect.poll(() => ctx.transport.messageAdds.length, { timeout: 15_000 }).toBe(1);
  const sent = ctx.transport.messageAdds[0]!;
  expect(sent.sessionId).toBe(fixture.luna.id);
  expect(sent.content).toContain(LUNA_DRAFT);
  expect(sent.attachments).toHaveLength(1);
  expect(JSON.stringify(sent.attachments)).toContain(LUNA_ATTACHMENT);
  const bubble = ctx.session.activeChat().getByTestId("user-message-bubble").filter({
    hasText: LUNA_DRAFT,
  });
  await expect(bubble).toHaveCount(1);
  await expect(bubble).toBeVisible();
  await expect
    .poll(
      async () => {
        const messages = await ctx.apiClient.listSessionMessages(fixture.luna.id);
        return messages.messages.filter(
          (message) => message.author_type === "user" && message.content.includes(LUNA_DRAFT),
        ).length;
      },
      { timeout: 15_000 },
    )
    .toBe(1);
  expect(ctx.transport.messageAdds).toHaveLength(1);
  await expect.poll(() => ctx.provider.receipts.length, { timeout: 15_000 }).toBe(1);
  expect(ctx.provider.receipts[0]?.sessionId).toBe(fixture.luna.id);
  expect(ctx.provider.receipts[0]?.content).toContain(LUNA_DRAFT);
  const queueAfter = queueSnapshot(await ctx.apiClient.getQueueStatus(fixture.luna.queueIdentity));
  expect(queueAfter).toEqual(queueSnapshot(fixture.queueBefore));
  evidence.wakeTransitions = ctx.provider.wakeCount();
  expect(evidence.wakeTransitions).toBe(1);
  evidence.queueAfterRecovery = queueAfter;

  await switchToSession(ctx, fixture.opus);
  await expect(activeSummary(ctx)).toHaveCount(0);
  await expect(activeEditor(ctx)).toHaveText(OPUS_DRAFT);
  await expect(activeSubmit(ctx)).toBeEnabled();
  evidence.finalLunaMessageIds = (await ctx.apiClient.listSessionMessages(fixture.luna.id)).messages
    .filter((message) => message.type === "message")
    .map((message) => message.id);
  expect(evidence.finalLunaMessageIds.slice(0, evidence.initialLunaMessageIds.length)).toEqual(
    evidence.initialLunaMessageIds,
  );
  expect(evidence.finalLunaMessageIds).toHaveLength(evidence.initialLunaMessageIds.length + 1);
}

async function runRecoveryJourney(
  ctx: RestartJourneyContext,
  evidence: RestartEvidence,
): Promise<void> {
  await verifyCheckingDraftAndWake(ctx);
  await verifyReloadAndHealthySibling(ctx, evidence);
  await verifyStalledMarker(ctx, ctx.fixture.luna, ctx.transport);
  await ctx.page.screenshot({ path: ctx.testInfo.outputPath("stalled.png") });
  await verifyBlockedDetailsAndCloud(ctx);
  await verifyRechecksAndRecovery(ctx);
  await verifyExplicitSendAndStopped(ctx, evidence);
}

export async function verifyRemoteContinuityRestart(options: {
  page: RestartJourneyContext["page"];
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
  prCapture: PrAssetCapture;
  testInfo: TestInfo;
}): Promise<void> {
  const { page, apiClient, backend, seedData, prCapture, testInfo } = options;
  let fixture: ContinuityRestartFixture | null = null;
  let provider: RestartJourneyContext["provider"] | undefined;
  const partial: {
    taskId?: string;
    profileId?: string;
    executorId?: string;
    originalFile?: string;
  } = {};
  try {
    fixture = await seedContinuityRestartFixture({ apiClient, backend, seedData });
    partial.taskId = fixture.taskId;
    partial.profileId = fixture.profileId;
    partial.executorId = fixture.executorId;
    partial.originalFile = fixture.originalFile;
    await verifyBeforeRestart(apiClient, fixture);
    provider = await startContinuityProvider(backend, fixture);
    await backend.restart(provider.env);
    const evidence: RestartEvidence = {
      wakeTransitions: 0,
      initialLunaMessageIds: [],
      initialOpusMessageIds: [],
      finalLunaMessageIds: [],
      queueBefore: queueSnapshot(fixture.queueBefore),
      queueAfterRestart: null,
      queueAfterRecovery: null,
      fileHashBefore: fixture.fileHashBefore,
      fileHashAfterRestart: "",
      ownershipMatchedAfterRestart: false,
    };
    await verifyAfterRestart(apiClient, backend, fixture, evidence);
    const transport = await installRecoveryTransport(page, [fixture.opus.id, fixture.luna.id]);
    await prepareSummaries(apiClient, fixture, transport);
    const session = new SessionPage(page);
    const mobile = (page.viewportSize()?.width ?? 0) < 600;
    await page.setViewportSize(mobile ? { width: 390, height: 844 } : { width: 1280, height: 800 });
    await page.goto(`/t/${fixture.taskId}`);
    await session.waitForLoad();
    await transport.waitForConnection();
    transport.sendCurrent();
    const ctx: RestartJourneyContext = {
      page,
      mobile,
      session,
      prCapture,
      apiClient,
      backend,
      testInfo,
      fixture,
      transport,
      provider,
    };
    await switchToSession(ctx, fixture.luna);
    await runRecoveryJourney(ctx, evidence);
    await testInfo.attach("remote-continuity-restart-evidence.json", {
      body: JSON.stringify(
        {
          taskId: fixture.taskId,
          opusSessionId: fixture.opus.id,
          lunaSessionId: fixture.luna.id,
          transport: {
            requests: transport.requests.map(({ action, sessionId, outcome }) => ({
              action,
              sessionId,
              outcome,
            })),
            messageAdds: transport.messageAdds,
          },
          checks: evidence,
          proofReads: provider.proofReads,
          receipts: provider.receipts,
        },
        null,
        2,
      ),
      contentType: "application/json",
    });
  } finally {
    try {
      await cleanupContinuityRestartFixture(apiClient, fixture, partial);
    } finally {
      await provider?.close();
    }
  }
}
