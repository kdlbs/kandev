import fs from "node:fs";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import type { PrAssetCapture } from "../../helpers/pr-asset-capture";
import { readMockACPTrace } from "../../helpers/transient-turn-runtime-continuity";
import { typeWhileBusy, waitForComposerQueueMode } from "../../helpers/type-while-busy";
import { SessionPage } from "../../pages/session-page";
import { openBackgroundWorkViewer } from "./background-work-process-end.helpers";

/**
 * Browser coverage for Oh My Pi background jobs. The mock agent runs as
 * `omp-acp`, so the adapter, projection, WebSocket path and viewer are
 * production code. Its frames are synthetic and follow the OMP 19.8.11 source.
 * See apps/backend/cmd/mock-agent/omp_background_fixture.go.
 */
export const OMP_MOCK_ENV = { KANDEV_E2E_MOCK_OMP: "true" };

const BUILD_COMMAND = "pnpm run build --mode production\npnpm run test:coverage --reporter=dot";
const BUILD_STARTED = "The production build and coverage run are in the background.";
const BUILD_WAKE = "The build passed and coverage is 91.4%.";
const QUEUED_PROMPT = "/e2e:simple-message";
const QUEUED_REPLY = "This is a simple mock response for e2e testing.";

type Context = {
  page: Page;
  apiClient: ApiClient;
  backend: BackendContext;
  seedData: SeedData;
};

type OMPFixture = {
  session: SessionPage;
  sessionId: string;
  agentEvents: () => string[];
  finishJobs: () => void;
  dispose: () => Promise<void>;
};

export async function startOMPJobs(
  { page, apiClient, backend, seedData }: Context,
  title: string,
  prompt: string,
): Promise<OMPFixture> {
  const suffix = Date.now().toString(36);
  const releaseFile = path.join(backend.tmpDir, `omp-${suffix}.release`);
  const tracePath = path.join(backend.tmpDir, `omp-${suffix}.jsonl`);
  const { agents } = await apiClient.listAgents();
  const omp = agents.find((agent) => agent.name === "omp-acp");
  if (!omp) throw new Error("omp-acp is unavailable after enabling KANDEV_E2E_MOCK_OMP");
  const profile = await apiClient.createAgentProfile(omp.id, `OMP ${suffix}`, {
    model: "mock-fast",
    env_vars: [
      { key: "E2E_MOCK_AGENT_OMP_RELEASE_FILE", value: releaseFile },
      { key: "E2E_MOCK_AGENT_ACP_TRACE_FILE", value: tracePath },
    ],
  });
  let taskId = "";
  const dispose = async () => {
    if (taskId) await apiClient.deleteTask(taskId);
    await apiClient.deleteAgentProfile(profile.id, true);
    for (const file of [releaseFile, tracePath]) fs.rmSync(file, { force: true });
  };
  try {
    const task = await apiClient.createTaskWithAgent(seedData.workspaceId, title, profile.id, {
      description: prompt,
      workflow_id: seedData.workflowId,
      workflow_step_id: seedData.startStepId,
      repository_ids: [seedData.repositoryId],
    });
    taskId = task.id;
    if (!task.session_id) throw new Error("The OMP task did not start a session");
    await page.goto(`/t/${task.id}`);
    const session = new SessionPage(page);
    await session.waitForLoad();
    return {
      session,
      sessionId: task.session_id,
      // Prompts the agent received and the wake it sent, in the agent's order.
      agentEvents: () =>
        readMockACPTrace(tracePath).flatMap(({ event, prompt }) => {
          if (event === "omp_wake_sent") return ["wake"];
          if (event !== "prompt") return [];
          return [prompt?.includes(QUEUED_PROMPT) ? "queued prompt" : "launch prompt"];
        }),
      finishJobs: () => fs.writeFileSync(releaseFile, ""),
      dispose,
    };
  } catch (error) {
    await dispose();
    throw error;
  }
}

/** A row in the open Background Work overview, found by the title the user sees. */
export function jobRow(page: Page, title: string): Locator {
  return page.getByTestId(/^background-workload-card-/).filter({ hasText: title });
}

export async function expectNoJobControls(page: Page, detail: Locator): Promise<void> {
  await expect(detail).toBeVisible();
  await expect(page.getByTestId("stop-workload-button")).toHaveCount(0);
  await expect(page.getByTestId("interrupt-workload-button")).toHaveCount(0);
  await expect(detail.getByPlaceholder("Input...")).toHaveCount(0);
}

/**
 * One bash job from launch to delivery of a message queued while it ran.
 * Desktop and phone share the outcome and differ in how the job is opened.
 */
export async function expectOMPBashJobLifecycle(
  context: Context,
  prCapture: PrAssetCapture,
  mobile: boolean,
): Promise<void> {
  const { page, apiClient } = context;
  const press = (target: Locator) => (mobile ? target.tap() : target.click());
  const detail = mobile
    ? page.getByTestId("background-work-drawer-detail")
    : page.getByTestId(/^background-work-detail-[0-9a-f]{8}-/);
  // The desktop Files panel shows the workspace path, so capture only the job.
  const captured = mobile ? undefined : detail;
  const fixture = await startOMPJobs(context, "Check the release build", "/omp-background-fixture");
  const { session, sessionId } = fixture;
  try {
    const chat = session.activeChat();
    await expect(chat.getByText(BUILD_STARTED)).toBeVisible({ timeout: 30_000 });

    // The launch card is finished although its job still runs.
    const launch = chat.getByTestId("tool-execute-command").filter({ hasText: "test:coverage" });
    const activity = chat.getByTestId("activity-toggle").first();
    if ((await launch.count()) === 0) await press(activity);
    await expect(launch).toBeVisible();
    const launchStatus = async () => {
      const { messages } = await apiClient.listSessionMessages(sessionId);
      return messages.find((message) => message.content.includes("test:coverage"))?.metadata
        ?.status;
    };
    await expect.poll(launchStatus).toBe("complete");
    await expect(chat.getByLabel("Command running")).toHaveCount(0);

    // The running job opens from the chip and shows its full command.
    const chip = page.getByTestId("background-work-chip");
    await expect(chip).toHaveAccessibleName("1 Background Job");
    await press(chip);
    await press(page.getByTestId(/^background-work-open-button-/));
    await expect(detail.getByTestId(/^background-work-state-/)).toHaveText("Running");
    if (!mobile) await detail.getByRole("button", { name: "Show command" }).click();
    // toHaveText would normalize the line break.
    await expect
      .poll(() => detail.getByTestId("background-work-detail-command").textContent())
      .toBe(BUILD_COMMAND);
    await expectNoJobControls(page, detail);
    await prCapture.screenshot("omp-job-running", {
      caption: `${mobile ? "Phone" : "Desktop"}: a running OMP bash job with its full command`,
      locator: captured,
    });
    if (mobile) {
      // The running list stays open under the job. Closing it restores the chip.
      await page.getByTestId("background-work-drawer-close").tap();
      await page.getByTestId("background-work-summary-close").tap();
    } else {
      await session.clickSessionChatTab();
    }

    // A message sent now waits in the queue. It neither reaches the agent nor
    // ends the turn that owns the job.
    await waitForComposerQueueMode(page);
    const editor = chat.locator(".tiptap.ProseMirror");
    await typeWhileBusy(page, editor, QUEUED_PROMPT);
    if (mobile) await session.tapSubmitWhenReady();
    else await session.submitMessageWithKeyboard(editor);
    await expect(chat.getByTestId("queue-chip")).toBeVisible();
    await expect(chip).toHaveAccessibleName("1 Background Job");
    await expect.poll(launchStatus).toBe("complete");
    expect(fixture.agentEvents()).toEqual(["launch prompt"]);

    fixture.finishJobs();
    await expect(chat.getByText(BUILD_WAKE)).toBeVisible({ timeout: 30_000 });
    await expect(chat.getByText(QUEUED_REPLY)).toBeVisible({ timeout: 30_000 });
    await expect(chat.getByTestId("queue-chip")).toHaveCount(0);
    await expect(chip).toHaveCount(0);
    expect(fixture.agentEvents()).toEqual(["launch prompt", "wake", "queued prompt"]);

    // The wake belongs to the launching turn, and the queued message to the next.
    const { messages } = await apiClient.listSessionMessages(sessionId);
    const turnOf = (text: string) =>
      messages.find((message) => message.type === "message" && message.content.includes(text))
        ?.turn_id;
    expect(turnOf(BUILD_STARTED)).toBeTruthy();
    expect(turnOf(BUILD_WAKE)).toBe(turnOf(BUILD_STARTED));
    expect(turnOf(QUEUED_REPLY)).toBeTruthy();
    expect(turnOf(QUEUED_REPLY)).not.toBe(turnOf(BUILD_STARTED));

    await openBackgroundWorkViewer(page);
    await expect(page.getByTestId("background-work-tab-history")).toHaveAttribute(
      "data-state",
      "active",
    );
    const row = jobRow(page, "pnpm run build");
    await expect(row).toHaveCount(1);
    await expect(row.getByTestId(/^background-work-state-/)).toHaveText("Completed");
    await press(row.getByRole("button"));
    await expect(detail).toContainText("Tests: 128 passed");
    await expect(detail).toContainText("Coverage: 91.4%");
    await expectNoJobControls(page, detail);
    await prCapture.screenshot("omp-job-finished", {
      caption: `${mobile ? "Phone" : "Desktop"}: the finished OMP job with its result text`,
      locator: captured,
    });
  } finally {
    await fixture.dispose();
  }
}
