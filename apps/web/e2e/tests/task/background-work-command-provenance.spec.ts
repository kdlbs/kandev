import { writeFile } from "node:fs/promises";
import type { Page } from "@playwright/test";
import { expect, test } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { prepareLayoutTask } from "../../helpers/dockview-resize";
import { SessionPage } from "../../pages/session-page";

const WORK_ID = "command-provenance-shell";
const FIRST_RUN_ID = "command-provenance-first-run";
const NEXT_RUN_ID = "command-provenance-next-run";
const EXACT_COMMAND = "  npm run build --watch --filter=@kandev/web  ";
const SUCCESSOR_COMMAND = "  npm run verify -- --mode=release  ";

async function readWorkload(page: Page, baseUrl: string, sessionId: string) {
  const response = await page.request.get(
    `${baseUrl}/api/v1/task-sessions/${sessionId}/background-work/${WORK_ID}`,
  );
  expect(response.ok()).toBe(true);
  return (await response.json()).workload as {
    command?: string;
    run_id?: string;
    title: string;
    revision: number;
  };
}

test("command copy stays with its run through metadata refresh and API reload", async ({
  testPage: page,
  apiClient,
  seedData,
  backend,
}, info) => {
  test.setTimeout(120_000);
  const task = await prepareLayoutTask(apiClient, seedData, "Background command run provenance");
  const ws = watchWs(page);
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForDockviewReady();

  const firstObservation = ws.waitForEvent("session.background_work.updated");
  await apiClient.recordBackgroundWorkload(task.session_id, {
    work_id: WORK_ID,
    run_id: FIRST_RUN_ID,
    kind: "shell",
    state: "running",
    title: "First build execution",
    command: EXACT_COMMAND,
    revision: 1,
  });
  await firstObservation;

  const chip = page.getByTestId("background-work-chip");
  await chip.click();
  const summary = page.getByTestId("background-work-summary-list");
  await summary.getByRole("button", { name: /First build execution/ }).click();
  const detail = page.getByTestId(`background-work-detail-${WORK_ID}`);
  await expect(detail.getByTestId("background-work-detail-command-preview")).toContainText(
    "npm run build",
  );
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await detail.getByRole("button", { name: "Copy command" }).click();
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(EXACT_COMMAND);

  const sameRunUpdate = ws.waitForEvent("session.background_work.updated");
  await apiClient.recordBackgroundWorkload(task.session_id, {
    work_id: WORK_ID,
    run_id: FIRST_RUN_ID,
    kind: "shell",
    state: "waiting",
    title: "First build execution refreshed",
    revision: 2,
  });
  await sameRunUpdate;
  await expect(detail.getByTestId("background-work-detail-command-preview")).toContainText(
    "npm run build",
  );
  await expect(detail.getByRole("status")).toHaveText("Command copied");
  expect(await readWorkload(page, backend.baseUrl, task.session_id)).toMatchObject({
    run_id: FIRST_RUN_ID,
    command: EXACT_COMMAND,
    revision: 2,
  });

  const replacementUpdate = ws.waitForEvent("session.background_work.updated");
  await apiClient.recordBackgroundWorkload(task.session_id, {
    work_id: WORK_ID,
    run_id: NEXT_RUN_ID,
    kind: "shell",
    state: "running",
    title: "Replacement build execution",
    revision: 3,
  });
  await replacementUpdate;
  await expect(detail.getByTestId("background-work-detail-title")).toHaveText(
    "Replacement build execution",
  );
  await expect(detail.getByRole("button", { name: "Copy command" })).toHaveCount(0);
  expect(await readWorkload(page, backend.baseUrl, task.session_id)).toMatchObject({
    run_id: NEXT_RUN_ID,
    title: "Replacement build execution",
    revision: 3,
  });
  expect((await readWorkload(page, backend.baseUrl, task.session_id)).command).toBeUndefined();

  await page.reload();
  await session.waitForDockviewReady();
  await session.clickSessionChatTab();
  await expect(page.getByTestId("background-work-chip")).toBeVisible();
  await page.getByTestId("background-work-chip").click();
  await expect(page.getByTestId("background-work-summary-list")).toBeVisible();
  await page.getByTestId(`background-work-open-button-${WORK_ID}`).click();
  const reloadedDetail = page.getByTestId(`background-work-detail-${WORK_ID}`);
  await expect(reloadedDetail.getByTestId("background-work-detail-title")).toHaveText(
    "Replacement build execution",
  );
  await expect(reloadedDetail.getByRole("button", { name: "Copy command" })).toHaveCount(0);
  await expect(reloadedDetail.getByRole("button", { name: "Show command" })).toHaveCount(0);

  const delayedOldRun = ws.waitForEvent("session.background_work.updated");
  await apiClient.recordBackgroundWorkload(task.session_id, {
    work_id: WORK_ID,
    run_id: FIRST_RUN_ID,
    kind: "shell",
    state: "completed",
    title: "Delayed first build execution",
    command: EXACT_COMMAND,
    revision: 4,
  });
  await delayedOldRun;
  await expect(reloadedDetail.getByTestId("background-work-detail-title")).toHaveText(
    "Replacement build execution",
  );
  await expect(reloadedDetail.getByRole("button", { name: "Copy command" })).toHaveCount(0);
  expect(await readWorkload(page, backend.baseUrl, task.session_id)).toMatchObject({
    run_id: NEXT_RUN_ID,
    title: "Replacement build execution",
    revision: 3,
  });
  expect((await readWorkload(page, backend.baseUrl, task.session_id)).command).toBeUndefined();

  await page.screenshot({
    path: info.outputPath("replacement-run-command-hidden-after-reload.png"),
    animations: "disabled",
  });
  await writeFile(
    info.outputPath("command-provenance.json"),
    JSON.stringify(
      {
        firstRun: FIRST_RUN_ID,
        replacementRun: NEXT_RUN_ID,
        sameRunCommandPreserved: true,
        replacementCommand: (await readWorkload(page, backend.baseUrl, task.session_id)).command,
        replacementCopyActions: await reloadedDetail
          .getByRole("button", { name: "Copy command" })
          .count(),
      },
      null,
      2,
    ),
  );
});

test("successor command starts collapsed without prior copy feedback", async ({
  testPage: page,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const task = await prepareLayoutTask(
    apiClient,
    seedData,
    "Background successor command controls",
  );
  const ws = watchWs(page);
  await page.goto(`/t/${task.id}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  await session.waitForDockviewReady();

  const firstObservation = ws.waitForEvent("session.background_work.updated");
  await apiClient.recordBackgroundWorkload(task.session_id, {
    work_id: WORK_ID,
    run_id: FIRST_RUN_ID,
    kind: "shell",
    state: "running",
    title: "First command",
    command: EXACT_COMMAND,
    revision: 1,
  });
  await firstObservation;

  await page.getByTestId("background-work-chip").click();
  const summary = page.getByTestId("background-work-summary-list");
  await summary.getByRole("button", { name: /First command/ }).click();
  const detail = page.getByTestId(`background-work-detail-${WORK_ID}`);
  const showCommand = detail.getByRole("button", { name: "Show command" });
  await showCommand.click();
  await expect(detail.getByRole("button", { name: "Hide command" })).toBeVisible();
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);
  await detail.getByRole("button", { name: "Copy command" }).click();
  await expect(detail.getByRole("status")).toHaveText("Command copied");
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe(EXACT_COMMAND);

  const commandlessSuccessor = ws.waitForEvent("session.background_work.updated");
  await apiClient.recordBackgroundWorkload(task.session_id, {
    work_id: WORK_ID,
    run_id: NEXT_RUN_ID,
    kind: "shell",
    state: "running",
    title: "Successor without command",
    revision: 2,
  });
  await commandlessSuccessor;
  await expect(detail.getByRole("button", { name: "Copy command" })).toHaveCount(0);
  await expect(detail.getByRole("status")).toHaveCount(0);

  const successorCommand = ws.waitForEvent("session.background_work.updated");
  await apiClient.recordBackgroundWorkload(task.session_id, {
    work_id: WORK_ID,
    run_id: NEXT_RUN_ID,
    kind: "shell",
    state: "running",
    title: "Successor command ready",
    command: SUCCESSOR_COMMAND,
    revision: 3,
  });
  await successorCommand;
  await expect(detail.getByTestId("background-work-detail-command-preview")).toContainText(
    "npm run verify",
  );
  await expect(detail.getByRole("button", { name: "Show command" })).toBeVisible();
  await expect(detail.getByRole("button", { name: "Hide command" })).toHaveCount(0);
  await expect(detail.getByRole("status")).toHaveCount(0);
  await prCapture.screenshot("background-work-successor-command-before-copy", {
    caption: "A successor run starts collapsed without prior copy feedback",
  });

  await detail.getByRole("button", { name: "Copy command" }).click();
  await expect(detail.getByRole("status")).toHaveText("Command copied");
  await expect
    .poll(() => page.evaluate(() => navigator.clipboard.readText()))
    .toBe(SUCCESSOR_COMMAND);
});
