import { expect, type Page, type TestInfo } from "@playwright/test";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";
import { firstSessionId } from "./session";
import { activeSessionId, seedClarificationSession } from "./clarification";
import { SessionPage } from "../pages/session-page";
import type { PrAssetCapture } from "./pr-asset-capture";

export async function commandJourney(
  { page, api, seed }: Pick<Fixture, "page" | "api" | "seed">,
  profile: string,
  info: TestInfo,
  finishTurn?: () => void,
  prCapture?: PrAssetCapture,
) {
  const phone = info.project.name === "mobile-chrome";
  await page.setViewportSize(phone ? { width: 390, height: 844 } : { width: 1280, height: 800 });
  const capture = async (name: string) => {
    const path = info.outputPath(name + ".png");
    await page.screenshot({ path, animations: "disabled" });
    await info.attach(name, { path, contentType: "image/png" });
  };
  const task = await api.createTaskWithAgent(seed.workspaceId, "OpenCode command waits", profile, {
    description: "/opencode-background-fixture wait",
    repository_ids: [seed.repositoryId],
    workflow_id: seed.workflowId,
    workflow_step_id: seed.startStepId,
  });
  const id = await firstSessionId(api, task.id);
  const session = new SessionPage(page);
  await page.goto("/t/" + task.id);
  await session.waitForLoad();
  const read = async () => (await api.getTaskSession(id)).session;
  const chip = page.getByTestId("background-work-chip");
  const publish = async (job: string, phase: string) => {
    const response = await page.request.post(
      new URL("/api/v1/e2e/agent-runtime/command-wait/" + id + "/" + job + "/" + phase, page.url())
        .href,
    );
    expect(response.status()).toBe(204);
  };
  const check = async (phase: string | undefined, active = 0) => {
    await expect
      .poll(
        async () => {
          const wait = (await read()).command_wait;
          return [wait?.phase, wait?.active ?? 0];
        },
        { timeout: phase === "inspect" ? 75000 : 15000 },
      )
      .toEqual([phase, active]);
  };
  const fixture = {
    page,
    api,
    seed,
    session,
    id,
    check,
    publish,
    capture,
    read,
    chip,
    phone,
    prCapture,
  };
  if (finishTurn) await publishBeforeCompletion(fixture, task.id, finishTurn);
  await expect.poll(async () => (await read()).state, { timeout: 30000 }).toBe("WAITING_FOR_INPUT");
  if (finishTurn) return exerciseTakeover(fixture);
  await expect(chip).toHaveCount(0);
  await capture("unsupported");
  return exerciseRecovery(fixture);
}

type Fixture = {
  page: Page;
  api: ApiClient;
  seed: SeedData;
  session: SessionPage;
  id: string;
  check: (phase?: string, active?: number) => Promise<void>;
  publish: (job: string, phase: string) => Promise<void>;
  capture: (name: string) => Promise<void>;
  read: () => Promise<import("../../lib/types/http").TaskSession>;
  chip: import("@playwright/test").Locator;
  phone: boolean;
  prCapture?: PrAssetCapture;
};

async function publishBeforeCompletion(
  { api, seed, id, publish, read, chip }: Fixture,
  taskId: string,
  finish: () => void,
) {
  const { steps } = await api.listWorkflowSteps(seed.workflowId);
  const review = steps.find((s) => s.name === "Review")!;
  const progress = steps.find((s) => s.name === "In Progress")!;
  const step = async () => (await api.getTask(taskId)).workflow_step_id;
  await expect.poll(step).toBe(progress.id);
  await expect
    .poll(async () =>
      (await api.listBackgroundWorkloads(id)).workloads.some((w) => w.work_id === "explicit"),
    )
    .toBe(true);
  await publish("timeout", "live");
  await expect
    .poll(
      async () =>
        (await api.listBackgroundWorkloads(id)).workloads.find((w) => w.work_id === "timeout")
          ?.state,
    )
    .toBe("running");
  expect((await read()).state).toBe("RUNNING");
  expect(await step()).toBe(progress.id);
  finish();
  await expect.poll(step, { timeout: 30000 }).toBe(review.id);
  await expect(chip).toHaveText("1 background");
}

async function exerciseTakeover({
  page,
  api,
  seed,
  session,
  id,
  check,
  publish,
  capture,
  read,
}: Fixture) {
  await check("live", 1);
  await session.sendMessageViaButton("/e2e:simple-message");
  await check(undefined);
  await expect.poll(async () => (await read()).state, { timeout: 30000 }).toBe("WAITING_FOR_INPUT");
  await publish("timeout", "lost");
  await expect
    .poll(
      async () =>
        (await api.listBackgroundWorkloads(id)).workloads.find((w) => w.work_id === "timeout")
          ?.state,
    )
    .toBe("unknown");
  await check(undefined);
  await publish("timeout", "confirmed");
  await check(undefined);
  await publish("timeout", "live");
  await check("live", 1);
  await expect(page.getByTestId("background-work-chip")).toHaveText("1 background");
  await session.sendMessageViaButton("/e2e:simple-message");
  await check(undefined);
  await expect.poll(async () => (await read()).state, { timeout: 30000 }).toBe("WAITING_FOR_INPUT");
  await publish("timeout", "exited");
  await expect
    .poll(
      async () =>
        (await api.listBackgroundWorkloads(id)).workloads.find((w) => w.work_id === "timeout")
          ?.state,
    )
    .toBe("completed");
  await check(undefined);
  await publish("stop", "live");
  await check("live", 1);
  await api.stopSession({ session_id: id, force: true });
  await check(undefined);
  const question = await seedClarificationSession(page, api, seed, "Question during a command", {
    scenario: "clarification",
  });
  await expect(question.clarificationOverlay()).toBeVisible();
  const questionID = await activeSessionId(page);
  expect(questionID).toBeTruthy();
  const res = await page.request.post(
    new URL("/api/v1/e2e/agent-runtime/command-wait/" + questionID + "/timeout/live", page.url())
      .href,
  );
  expect(res.status()).toBe(204);
  await expect
    .poll(async () =>
      (await api.listBackgroundWorkloads(questionID!)).workloads.some(
        (w) => w.work_id === "timeout",
      ),
    )
    .toBe(true);
  await expect(question.clarificationOverlay()).toBeVisible();
  expect((await api.getTaskSession(questionID!)).session.command_wait).toBeFalsy();

  await capture("question");
}

async function exerciseRecovery({
  page,
  session,
  check,
  publish,
  capture,
  chip,
  phone,
  prCapture,
}: Fixture) {
  await publish("timeout", "live");
  await check("live", 1);
  await publish("explicit", "live");
  await check("live", 2);
  await expect(chip).toHaveText("2 background");
  if (phone) expect((await chip.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  await capture("active");
  await page.reload();
  await session.waitForLoad();
  await expect(chip).toHaveText("2 background");
  await chip.focus();
  await chip.press("Enter");
  const details = page.getByTestId("background-work-summary-list");
  await expect(details).toContainText("OpenCode continues when they finish.");
  await expect(details).not.toContainText("command-wait-sentinel");
  if (phone) await expect(details.getByTestId("background-work-summary-close")).toBeVisible();
  await capture("details");
  await publish("explicit", "exited");
  await check("live", 1);
  await expect(details).toContainText("Failed");
  await publish("timeout", "lost");
  await check("lost");
  await expect(details).toContainText("Connection lost. Checking again.");
  await expect(chip).toHaveText("1 unconfirmed");
  await expect(details).toContainText("Last seen");
  await capture("unknown");
  await publish("timeout", "confirmed");
  await check("live", 1);
  await publish("timeout", "exited");
  await check("awaiting");
  await expect(details).toContainText("Waiting for OpenCode to continue.");
  await capture("grace");
  await check("inspect");
  await expect(details).toContainText("Send a message to carry on.");
  await expect(chip).toHaveText("1 failed");
  await capture("recovery");
  await prCapture?.screenshot("command-wait-failed-result", {
    caption: `${phone ? "Phone" : "Desktop"}: the command wait keeps its failed result and listed job`,
  });
  await details.getByRole("button", { name: "View all" }).click();
  await expect(details).toHaveCount(0);
  await expect(page.getByTestId("background-work-state-explicit")).toHaveText("Failed");
  await expect(page.getByTestId("background-work-state-timeout")).toHaveText("Completed");
  if (!phone) await page.getByText("Mock Fast", { exact: true }).click();
  await publish("explicit", "consumed");
  await publish("timeout", "consumed");
  await check(undefined);
  await page.reload();
  await session.waitForLoad();
  await expect(chip).toHaveCount(0);
  await capture("cleared");
}
