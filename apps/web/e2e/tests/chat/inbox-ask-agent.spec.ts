// @covers AC-UI-INBOX-TRIAGE-004.1, AC-UI-INBOX-TRIAGE-004.2, AC-UI-INBOX-TRIAGE-004.3
import { expect, test } from "../../fixtures/test-base";
import { routeMainWebSocketWithMessageAddResponseDrop } from "../../helpers/ws-drop";
import { waitForSessionState } from "../../helpers/session";
import { seedFixableInboxPRAttention } from "./inbox-ask-agent.helpers";
import type { Page } from "@playwright/test";

async function rejectNextMessageAdd(page: Page) {
  let armed = false;
  let rejected = 0;
  await page.routeWebSocket(/\/ws$/, (ws) => {
    const server = ws.connectToServer();
    ws.onMessage((message) => {
      if (typeof message !== "string" || !armed) {
        server.send(message);
        return;
      }
      const forwarded: string[] = [];
      for (const part of message.split("\n")) {
        let frame: Record<string, unknown> | null = null;
        try {
          frame = JSON.parse(part) as Record<string, unknown>;
        } catch {
          forwarded.push(part);
          continue;
        }
        if (
          frame.type === "request" &&
          frame.action === "message.add" &&
          typeof frame.id === "string"
        ) {
          armed = false;
          rejected += 1;
          ws.send(
            JSON.stringify({
              type: "error",
              id: frame.id,
              action: frame.action,
              payload: { code: "INTERNAL_ERROR", message: "Injected message admission failure" },
            }),
          );
          continue;
        }
        forwarded.push(part);
      }
      const next = forwarded.join("\n");
      if (next.trim()) server.send(next);
    });
    server.onMessage((message) => ws.send(message));
  });
  return {
    failNext: () => {
      armed = true;
    },
    rejected: () => rejected,
  };
}

test("asks the task session once after the first message response is dropped", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  test.setTimeout(120_000);
  const wsDrop = await routeMainWebSocketWithMessageAddResponseDrop(testPage);
  const { task, attention } = await seedFixableInboxPRAttention(apiClient, seedData);
  expect(attention.tasks.find((row) => row.task_id === task.id)?.fix_session_id).toBe(
    task.session_id,
  );
  if (!task.session_id) throw new Error("fixable PR fixture has no task session");

  await testPage.goto("/needs-you-inbox");
  const row = testPage
    .locator('[data-kind="pull_request"]')
    .filter({ hasText: "Inbox PR review task" });
  await expect(row).toHaveCount(1, { timeout: 30_000 });
  await expect(row).toContainText("Merge conflict");
  await expect(row).toContainText("Checks failed");
  await prCapture.screenshot("desktop-ask-agent-to-fix", {
    caption: "Desktop Inbox PR row offers Ask agent to fix",
  });

  wsDrop.dropNextMessageAddResponse();
  await row.getByTestId("inbox-ask-agent").click();
  await expect
    .poll(wsDrop.droppedCount, {
      message: "expected the test proxy to drop the correlated message.add response",
      timeout: 20_000,
    })
    .toBeGreaterThan(0);

  const askButton = row.getByTestId("inbox-ask-agent");
  const asked = row.getByTestId("inbox-agent-asked");
  const askState = async (): Promise<"asked" | "left" | "retry" | "sending" | "unavailable"> => {
    if (await asked.count()) return "asked";
    if (!(await row.count())) return "left";
    if (!(await askButton.count())) return "unavailable";
    if ((await askButton.textContent())?.trim() === "Try again") return "retry";
    return "sending";
  };
  await expect.poll(askState, { timeout: 30_000 }).not.toBe("sending");
  const currentAskState = await askState();
  if (currentAskState === "retry") {
    await expect(askButton).toHaveText("Try again");
    await askButton.click();
    await expect(asked).toBeVisible();
  } else if (currentAskState === "asked") {
    await expect(asked).toBeVisible();
  } else {
    expect(currentAskState).toBe("left");
    await expect(row).toHaveCount(0);
  }
  await expect(row.getByTestId("inbox-ask-agent-error")).toHaveCount(0);

  await expect
    .poll(async () => {
      const messages = await apiClient.listSessionMessages(task.session_id!);
      return messages.messages.filter(
        (message) => message.author_type === "user" && message.content.startsWith("Please fix"),
      ).length;
    })
    .toBe(1);
  const stored = await apiClient.listSessionMessages(task.session_id);
  const prompt = stored.messages.find(
    (message) => message.author_type === "user" && message.content.startsWith("Please fix"),
  );
  expect(prompt?.content).toContain("- testorg/");
  expect(prompt?.content).toContain("#21: Merge conflict");
  expect(prompt?.content).toContain("#22: Checks failed");
  prCapture.flush();
});

test("shows the retry state after a rejected request and succeeds on retry", async ({
  testPage,
  apiClient,
  seedData,
  prCapture,
}) => {
  const failure = await rejectNextMessageAdd(testPage);
  const { task } = await seedFixableInboxPRAttention(apiClient, seedData);
  if (!task.session_id) throw new Error("fixable PR fixture has no task session");

  await testPage.goto("/needs-you-inbox");
  const row = testPage
    .locator('[data-kind="pull_request"]')
    .filter({ hasText: "Inbox PR review task" });
  await expect(row).toHaveCount(1, { timeout: 30_000 });
  const askButton = row.getByTestId("inbox-ask-agent");
  failure.failNext();
  await askButton.click();
  await expect(row.getByTestId("inbox-ask-agent-error")).toBeVisible();
  await expect(askButton).toHaveText("Try again");
  await prCapture.screenshot("desktop-ask-agent-failed", {
    caption: "Desktop Inbox PR row explains a failed repair request and offers retry",
  });

  await askButton.click();
  await expect(row.getByTestId("inbox-agent-asked")).toBeVisible();
  await expect(row.getByTestId("inbox-ask-agent-error")).toHaveCount(0);
  await prCapture.screenshot("desktop-ask-agent-asked", {
    caption: "Desktop Inbox PR row shows the repair request was sent",
  });
  expect(failure.rejected()).toBe(1);
  await expect
    .poll(async () => {
      const messages = await apiClient.listSessionMessages(task.session_id!);
      return messages.messages.filter(
        (message) => message.author_type === "user" && message.content.startsWith("Please fix"),
      ).length;
    })
    .toBe(1);
  prCapture.flush();
});

test("asks only the current primary session and offers the action again after it ran", async ({
  testPage,
  apiClient,
  seedData,
}) => {
  test.setTimeout(120_000);
  const { task } = await seedFixableInboxPRAttention(apiClient, seedData);
  const demoted = task.session_id!;
  let staleBody: string | null = null;
  let serveStale = true;
  await testPage.route("**/api/v1/github/inbox-attention?*", async (route) => {
    if (!serveStale || new URL(route.request().url()).searchParams.get("view") === "hidden") {
      return route.continue();
    }
    staleBody ??= await (await route.fetch()).text();
    return route.fulfill({ contentType: "application/json", body: staleBody });
  });
  await testPage.goto("/needs-you-inbox");
  const row = testPage
    .locator('[data-kind="pull_request"]')
    .filter({ hasText: "Inbox PR review task" });
  const ask = row.getByTestId("inbox-ask-agent");
  await expect(ask).toBeVisible({ timeout: 30_000 });

  const { session_id: primary } = await apiClient.launchSession({
    task_id: task.id,
    agent_profile_id: seedData.agentProfileId,
    intent: "prepare",
  });
  await apiClient.setPrimarySession(primary);
  const requests = async (sessionId: string) =>
    (await apiClient.listSessionMessages(sessionId)).messages.filter(
      (message) => message.author_type === "user" && message.content.startsWith("Please fix"),
    ).length;

  serveStale = false;
  await ask.click();
  await expect(ask).toHaveText("Ask agent to fix");
  await expect(row.getByTestId("inbox-ask-agent-error")).toHaveCount(0);
  expect(await requests(demoted)).toBe(0);
  expect(await requests(primary)).toBe(0);

  await ask.click();
  await expect.poll(() => requests(primary)).toBe(1);
  expect(await requests(demoted)).toBe(0);
  await waitForSessionState(apiClient, {
    taskId: task.id,
    sessionId: primary,
    expectedState: "WAITING_FOR_INPUT",
    message: "the asked session should finish its turn",
    timeout: 60_000,
  });
  await testPage.evaluate(() => document.dispatchEvent(new Event("visibilitychange")));
  await expect(ask).toHaveText("Ask agent to fix", { timeout: 70_000 });
  expect(await requests(primary)).toBe(1);
});

test("uses row navigation keys without stealing typing or menu input", async ({
  testPage,
  apiClient,
  seedData,
  backend,
  prCapture,
}) => {
  test.setTimeout(150_000);
  const { seedInboxTriageAllKinds } = await import("./inbox-triage.helpers");
  await seedInboxTriageAllKinds(apiClient, seedData, backend);
  await testPage.goto("/needs-you-inbox");
  const list = testPage.getByTestId("inbox-item-list");
  const question = list.locator('[data-kind="question"]');
  const waitingPR = list.locator('[data-kind="pull_request"]');
  await expect(question).toHaveCount(1, { timeout: 30_000 });
  await expect(waitingPR).toHaveCount(1);

  const rowKinds = await list
    .locator("[data-inbox-row]")
    .evaluateAll((rows) => rows.map((row) => row.getAttribute("data-kind") ?? ""));
  const focusInboxRow = async () => {
    await testPage.getByRole("tab", { name: /Needs you/ }).click();
    let focusedKind: string | null = null;
    for (let attempt = 0; attempt < 30; attempt += 1) {
      await testPage.keyboard.press("Tab");
      focusedKind = await testPage.evaluate(() => {
        const active = document.activeElement;
        const row = active?.closest<HTMLElement>("[data-inbox-row]");
        return row && active === row ? (row.dataset.kind ?? null) : null;
      });
      if (focusedKind !== null) break;
    }
    expect(focusedKind).not.toBeNull();
    const index = rowKinds.indexOf(focusedKind ?? "");
    expect(index).toBeGreaterThanOrEqual(0);
    return index;
  };
  let focusedIndex = await focusInboxRow();
  await prCapture.screenshot("desktop-inbox-keyboard-focus", {
    caption: "Desktop Inbox places a visible focus ring on the active row",
  });
  const firstMove = focusedIndex < rowKinds.length - 1 ? "j" : "k";
  await testPage.keyboard.press(firstMove);
  focusedIndex = firstMove === "j" ? focusedIndex + 1 : focusedIndex - 1;
  await expect
    .poll(() =>
      testPage.evaluate(() => {
        const row = document.activeElement?.closest<HTMLElement>("[data-inbox-row]");
        return row && document.activeElement === row ? row.dataset.kind : null;
      }),
    )
    .toBe(rowKinds[focusedIndex]);
  await testPage.keyboard.press(firstMove === "j" ? "k" : "j");
  focusedIndex = firstMove === "j" ? focusedIndex - 1 : focusedIndex + 1;
  await expect
    .poll(() =>
      testPage.evaluate(() => {
        const row = document.activeElement?.closest<HTMLElement>("[data-inbox-row]");
        return row && document.activeElement === row ? row.dataset.kind : null;
      }),
    )
    .toBe(rowKinds[focusedIndex]);
  const firstDuration = testPage.getByRole("menuitem", { name: "1 hour", exact: true });
  await testPage.keyboard.press("s");
  await expect(firstDuration).toBeFocused();
  await testPage.keyboard.press("j");
  await expect(firstDuration).toBeVisible();
  await testPage.keyboard.press("Escape");
  await expect(testPage.getByRole("menu")).toHaveCount(0);

  focusedIndex = await focusInboxRow();
  const failedIndex = rowKinds.indexOf("failed");
  const failedStep = focusedIndex < failedIndex ? "j" : "k";
  for (let index = focusedIndex; index !== failedIndex; index += failedStep === "j" ? 1 : -1) {
    await testPage.keyboard.press(failedStep);
  }
  const failedRow = list.locator('[data-kind="failed"]');
  await expect(failedRow).toBeFocused();
  await testPage.keyboard.press("s");
  await expect(firstDuration).toBeFocused();
  await testPage.keyboard.press("Enter");
  await expect(failedRow).toHaveCount(0, { timeout: 30_000 });
  const kindsAfterSnooze = rowKinds.filter((kind) => kind !== "failed");
  const expectedFocusAfterSnooze =
    kindsAfterSnooze[Math.min(failedIndex, kindsAfterSnooze.length - 1)];
  await expect
    .poll(() =>
      testPage.evaluate(() => {
        const row = document.activeElement?.closest<HTMLElement>("[data-inbox-row]");
        return row && document.activeElement === row ? row.dataset.kind : null;
      }),
    )
    .toBe(expectedFocusAfterSnooze);
  focusedIndex = kindsAfterSnooze.indexOf(expectedFocusAfterSnooze ?? "");
  const questionIndexAfterSnooze = kindsAfterSnooze.indexOf("question");

  const step = focusedIndex < questionIndexAfterSnooze ? "j" : "k";
  for (
    let index = focusedIndex;
    index !== questionIndexAfterSnooze;
    index += step === "j" ? 1 : -1
  ) {
    await testPage.keyboard.press(step);
  }
  await testPage.keyboard.press("Enter");
  await expect(question).toBeVisible();
  await expect(question.getByTestId("inbox-quick-answer").first()).toBeFocused();

  await testPage.keyboard.press("Enter");
  await expect(question).toHaveCount(0, { timeout: 30_000 });
  const remainingKinds = await list
    .locator("[data-inbox-row]")
    .evaluateAll((rows) => rows.map((row) => row.getAttribute("data-kind") ?? ""));
  const expectedFocusKind =
    remainingKinds[Math.min(questionIndexAfterSnooze, remainingKinds.length - 1)];
  await expect
    .poll(() =>
      testPage.evaluate(() => {
        const row = document.activeElement?.closest<HTMLElement>("[data-inbox-row]");
        return row && document.activeElement === row ? row.dataset.kind : null;
      }),
    )
    .toBe(expectedFocusKind);

  const answerQuestion = list.locator('[data-kind="unanswered"]');
  await expect(answerQuestion).toHaveCount(1);
  await answerQuestion.getByTestId("inbox-unanswered-answer").click();
  const textEntry = answerQuestion.locator("textarea:visible").last();
  await expect(textEntry).toBeVisible();
  await textEntry.fill("");
  await testPage.keyboard.press("j");
  await testPage.keyboard.press("k");
  await testPage.keyboard.press("s");
  await testPage.keyboard.press("o");
  await expect(textEntry).toHaveValue("jkso");
  await expect(testPage.getByRole("menu")).toHaveCount(0);
  prCapture.flush();
});
