import type { StoreApi } from "zustand";
import type { AppState } from "@/lib/state/store";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { waitForFiniteAnimations } from "../../helpers/animations";
import fs from "node:fs";
import path from "node:path";
import { expect, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { firstSessionId } from "../../helpers/session";
import { SessionPage } from "../../pages/session-page";

export const WAKEUP_HOLD_DRAFT = "Keep this draft while wakeups are paused";
export const WAKEUP_HOLD_SIGNAL_ENV = "E2E_MOCK_AGENT_WAKEUP_HOLD_SIGNAL_FILE";
export const WAKEUP_HOLD_PROMPT = "/e2e:wakeup-hold";
export const WAKEUP_HOLD_COMMANDS_PROMPT = "/e2e:wakeup-hold-commands";

export type WakeupHoldFixture = {
  taskId: string;
  sessionId: string;
  signalFile: string;
  readyFile: string;
  doneFile: string;
  promptDoneFile: string;
  restoreWorkflowPolicy?: () => Promise<void>;
};

export function createWakeupHoldSignalFiles(backend: BackendContext, suffix: string) {
  const signalFile = path.join(backend.tmpDir, `wakeup-hold-${suffix}.signal`);
  const readyFile = `${signalFile}.ready`;
  const doneFile = `${signalFile}.done`;
  const promptDoneFile = `${signalFile}.prompt-done`;
  fs.rmSync(signalFile, { force: true });
  fs.rmSync(readyFile, { force: true });
  fs.rmSync(doneFile, { force: true });
  fs.rmSync(promptDoneFile, { force: true });
  return { signalFile, readyFile, doneFile, promptDoneFile };
}

export async function createWakeupHoldFixture(
  apiClient: ApiClient,
  seedData: SeedData,
  signalFile: string,
  title: string,
  prompt = WAKEUP_HOLD_PROMPT,
): Promise<WakeupHoldFixture> {
  const { agents } = await apiClient.listAgents();
  const agentId = agents.find((agent) => agent.name === "mock-agent")?.id;
  if (!agentId) throw new Error("The generic mock ACP agent is not registered");

  const { steps } = await apiClient.listWorkflowSteps(seedData.workflowId);
  const startStep = steps.find((step) => step.id === seedData.startStepId);
  if (!startStep) throw new Error("The wakeup hold workflow start step is missing");
  const originalCancelPolicy = startStep.cancel_triggers_turn_complete ?? false;
  const restoreWorkflowPolicy = originalCancelPolicy
    ? async () => {
        await apiClient.updateWorkflowStep(startStep.id, {
          cancel_triggers_turn_complete: originalCancelPolicy,
        });
      }
    : undefined;
  await apiClient.updateWorkflowStep(startStep.id, {
    cancel_triggers_turn_complete: false,
  });
  const { steps: updatedSteps } = await apiClient.listWorkflowSteps(seedData.workflowId);
  if (
    updatedSteps.find((step) => step.id === startStep.id)?.cancel_triggers_turn_complete !== false
  ) {
    await restoreWorkflowPolicy?.();
    throw new Error("The wakeup hold fixture could not disable cancellation completion");
  }

  try {
    const profile = await apiClient.createAgentProfile(agentId, `Wakeup hold ${Date.now()}`, {
      model: "mock-fast",
      env_vars: [{ key: WAKEUP_HOLD_SIGNAL_ENV, value: signalFile }],
    });
    const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, profile.id, {
      description: prompt,
      repository_ids: [seedData.repositoryId],
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
    });
    const sessionId = task.session_id ?? (await firstSessionId(apiClient, task.id));
    return {
      taskId: task.id,
      sessionId,
      signalFile,
      readyFile: `${signalFile}.ready`,
      doneFile: `${signalFile}.done`,
      promptDoneFile: `${signalFile}.prompt-done`,
      restoreWorkflowPolicy,
    };
  } catch (error) {
    await restoreWorkflowPolicy?.();
    throw error;
  }
}

export async function openWakeupHoldFixture(
  page: Page,
  fixture: WakeupHoldFixture,
  waitForRunning = true,
): Promise<SessionPage> {
  const session = new SessionPage(page);
  await page.goto(`/t/${fixture.taskId}`);
  await session.waitForLoad();
  if (waitForRunning) {
    await expect(session.cancelAgentButton()).toBeVisible({ timeout: 30_000 });
  }
  await expect
    .poll(() => fs.existsSync(fixture.readyFile), {
      message: "the mock shell fixture should reach its ready barrier",
      timeout: 30_000,
    })
    .toBe(true);
  await expect(session.activeChat()).toContainText("Background shell is waiting to finish.", {
    timeout: 30_000,
  });
  return session;
}

export async function fillWakeupHoldDraft(session: SessionPage): Promise<void> {
  const editor = session.activeChat().locator(".tiptap.ProseMirror");
  await expect(editor).toBeEditable();
  await editor.fill(WAKEUP_HOLD_DRAFT);
  await expect(editor).toHaveText(WAKEUP_HOLD_DRAFT);
}

export async function readWakeupHoldState(
  apiClient: ApiClient,
  sessionId: string,
): Promise<string> {
  const { session } = await apiClient.getTaskSession(sessionId);
  const metadata = session.metadata as Record<string, unknown> | null | undefined;
  const hold = metadata?.wakeup_hold as { state?: unknown } | undefined;
  return typeof hold?.state === "string" ? hold.state : "none";
}

export async function readWakeupHoldReportedWorkload(apiClient: ApiClient, sessionId: string) {
  const snapshot = await apiClient.listBackgroundWorkloads(sessionId);
  const workload = snapshot.workloads.find(
    (item) => item.source_call_id === "wakeup-hold-reported-shell",
  );
  if (!workload) throw new Error("The reported process-group fixture workload is missing");
  return { workload, processGroups: snapshot.turn_process_groups };
}

export async function expectWakeupHoldState(
  apiClient: ApiClient,
  sessionId: string,
  state: string,
): Promise<void> {
  await expect
    .poll(() => readWakeupHoldState(apiClient, sessionId), {
      message: `wakeup hold should reach ${state}`,
      timeout: 30_000,
    })
    .toBe(state);
}

export async function releaseWakeupHoldFixture(
  fixture: WakeupHoldFixture,
  signal: "finish" | "cancel",
): Promise<void> {
  fs.writeFileSync(fixture.signalFile, signal, { mode: 0o600 });
}

export async function waitForWakeupHoldFixture(fixture: WakeupHoldFixture): Promise<void> {
  await expect
    .poll(() => fs.existsSync(fixture.doneFile), {
      message: "the mock shell fixture should finish its signal handling",
      timeout: 10_000,
    })
    .toBe(true);
}

export async function waitForWakeupHoldPromptDone(fixture: WakeupHoldFixture): Promise<void> {
  await expect
    .poll(() => fs.existsSync(fixture.promptDoneFile), {
      message: "the mock agent prompt should finish cancellation before the shell wakes it",
      timeout: 10_000,
    })
    .toBe(true);
}

export async function cleanupWakeupHoldFixture(fixture: WakeupHoldFixture): Promise<void> {
  try {
    if (fs.existsSync(fixture.readyFile) && !fs.existsSync(fixture.doneFile)) {
      if (!fs.existsSync(fixture.signalFile)) {
        fs.writeFileSync(fixture.signalFile, "cancel", { mode: 0o600 });
      }
      await expect
        .poll(() => fs.existsSync(fixture.doneFile), {
          message: "the mock shell worker should stop during fixture cleanup",
          timeout: 3_000,
        })
        .toBe(true);
    }
    fs.rmSync(fixture.signalFile, { force: true });
    fs.rmSync(fixture.readyFile, { force: true });
    fs.rmSync(fixture.doneFile, { force: true });
    fs.rmSync(fixture.promptDoneFile, { force: true });
  } finally {
    await fixture.restoreWorkflowPolicy?.();
  }
}

export function recordHoldJob(
  api: ApiClient,
  id: string,
  workId: string,
  state: "running" | "ended" = "running",
) {
  return api.recordBackgroundWorkload(id, {
    work_id: workId,
    title: workId,
    kind: "shell",
    state,
    revision: state === "running" ? 1 : 2,
  });
}

async function expectEmptyHold(
  page: Page,
  api: ApiClient,
  id: string,
  action: () => Promise<unknown>,
) {
  await Promise.all([
    page.waitForResponse(async (res) => {
      if (
        !res.ok() ||
        new URL(res.url()).pathname !== `/api/v1/task-sessions/${id}/background-work`
      )
        return false;
      const snapshot = await res.json().catch(() => null);
      return Boolean(snapshot?.turn_process_groups?.hold_revision);
    }),
    action(),
  ]);
  await expectWakeupHoldState(api, id, "held");
  const { session } = await api.getTaskSession(id);
  const revision = (session.metadata?.wakeup_hold as { revision?: string } | undefined)?.revision;
  if (!revision) throw new Error("Missing held revision");
  await page.waitForFunction(
    ({ id, revision }) => {
      const store = (window as Window & { __KANDEV_E2E_STORE__?: StoreApi<AppState> })
        .__KANDEV_E2E_STORE__;
      if (!store) return false;
      const { taskSessions, backgroundWork: work } = store.getState();
      const hold = taskSessions.items[id]?.metadata?.wakeup_hold;
      return (
        hold?.state === "held" &&
        hold.revision === revision &&
        work.loadingBySessionId[id] === false &&
        work.turnProcessGroupsBySessionId[id]?.hold_revision === revision
      );
    },
    { id, revision },
  );
  await expect(page.getByTestId("background-work-chip")).toHaveCount(0);
  await expect(page.getByTestId("wakeup-hold-held")).toHaveCount(0);
}

export async function cancelWithoutJobs(
  page: Page,
  api: ApiClient,
  id: string,
  session: SessionPage,
  phone = false,
) {
  const cancel = session.cancelAgentButton();
  await expectEmptyHold(page, api, id, () => (phone ? cancel.tap() : cancel.click()));
  await expect(session.activeChat().locator(".tiptap.ProseMirror")).toHaveText(WAKEUP_HOLD_DRAFT);
  await expectEmptyHold(page, api, id, () => page.reload());
}

export async function exerciseLastJob(
  page: Page,
  api: ApiClient,
  id: string,
  session: SessionPage,
  { capture, phone }: { capture: PrAssetCapture; phone: boolean },
) {
  const count = page.getByTestId("background-work-chip");
  const held = page.getByTestId("wakeup-hold-held");
  const editor = session.activeChat().locator(".tiptap.ProseMirror");
  const overlay = page.getByTestId(phone ? "wakeup-hold-drawer" : "wakeup-hold-popover");
  await recordHoldJob(api, id, "first");
  await recordHoldJob(api, id, "second");
  await expect(count).toHaveAccessibleName("2 Background Jobs");
  if (phone) await session.cancelAgentButton().tap();
  else await session.cancelAgentButton().click();
  await expectWakeupHoldState(api, id, "held");
  await expect(held).toBeVisible();
  await recordHoldJob(api, id, "first", "ended");
  await expect(count).toHaveAccessibleName("1 Background Job");
  if (phone) await held.tap();
  else await held.click();
  await expect(overlay).toBeVisible();
  await expect(overlay).toContainText("Background jobs keep running");
  await waitForFiniteAnimations(overlay);
  await capture.screenshot("last-job-open");
  await recordHoldJob(api, id, "second", "ended");
  await expect(held).toHaveCount(0);
  await expect(count).toHaveCount(0);
  await expect(overlay).toHaveCount(0);
  await expectWakeupHoldState(api, id, "held");
  await expect(editor).toHaveText(WAKEUP_HOLD_DRAFT);
  if (phone) {
    await expect(editor).not.toBeFocused();
    await editor.tap();
  }
  await expect(editor).toBeFocused();
  await capture.screenshot("last-job-finished");
  await expectEmptyHold(page, api, id, () => page.reload());
  await recordHoldJob(api, id, "late");
  await expect(held).toBeVisible();
  await expect(overlay).toHaveCount(0);
  await capture.screenshot("late-job");
}
