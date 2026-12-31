import { expect, type Locator, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { expectImageDialogContained } from "./rich-output-image-helpers";
import { RICH_OUTPUT_MISSING_MESSAGE } from "./rich-output-helpers";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";

type CodexRichOutputOptions = {
  page: Page;
  backend: BackendContext;
  apiClient: ApiClient;
  seedData: SeedData;
  capture: (state: string) => Promise<void>;
  noEcho?: boolean;
};

export async function checkCodexRichOutput({
  page,
  backend,
  apiClient,
  seedData,
  capture,
  noEcho = false,
}: CodexRichOutputOptions) {
  let profileId = "";
  let taskId = "";
  try {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
    const { agents } = await apiClient.listAgents();
    const agent = agents.find((candidate) => candidate.name === "codex-acp");
    if (!agent) throw new Error("Codex mock provider is unavailable");
    const profile = await apiClient.createAgentProfile(agent.id, "Codex image regression", {
      model: "mock-fast",
      auto_fallback: false,
    });
    profileId = profile.id;
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Codex rich output",
      profile.id,
      {
        description: 'e2e:message("Codex fixture ready.")',
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    taskId = task.id;
    const ws = watchWs(page);
    const subscribed = ws.waitForResponse("session.conversation.subscribe", {
      requestWhere: (payload) => payload.session_id === task.session_id,
    });
    await page.goto(`/t/${task.id}`);
    const session = new SessionPage(page);
    await session.waitForLoad();
    await subscribed;
    await session.waitForDirectInput(30_000);
    await session.sendMessageViaButton(
      noEcho ? "/e2e:codex-rich-output-no-echo" : "/e2e:codex-rich-output-update-first",
    );
    for (const reload of [false, true]) {
      if (reload) {
        await page.reload();
        await session.waitForLoad();
      }
      const report = session.activeChat().getByTestId("rich-output");
      await expect(report).toHaveCount(1, { timeout: 30_000 });
      await expect(report).toContainText("Codex update-first preview");
      if (noEcho) {
        const before = session.activeChat().getByText("Before publication.", { exact: true });
        const after = session.activeChat().getByText("After publication.", { exact: true });
        await expect(after).toBeAttached();
        await expectOrderedPair(before, report);
        await expectOrderedPair(report, after);
      }
      const image = report
        .getByTestId("rich-output-file")
        .filter({ hasText: "Generated mockup" })
        .locator("img");
      if (reload) {
        await expect(
          report.getByTestId("rich-output-file").filter({ hasText: "Unavailable mockup" }),
        ).toContainText(RICH_OUTPUT_MISSING_MESSAGE);
      }
      await expect(image).toBeVisible();
      await expect
        .poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth))
        .toBe(160);
      await capture(richOutputCaptureState(noEcho, reload));
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      ).toBe(true);
    }
    if (noEcho) return;
    await checkFailedPreview(page, session);
    await capture("error");
    const cards = session.activeChat().getByTestId("rich-output-file");
    await cards.filter({ hasText: "Generated mockup" }).scrollIntoViewIfNeeded();
    await capture("preview");
    await cards.filter({ hasText: "Unavailable mockup" }).scrollIntoViewIfNeeded();
    await capture("unavailable");
    await session
      .activeChat()
      .getByRole("button", { name: "Open Generated mockup", exact: true })
      .click();
    const dialog = page.getByRole("dialog", { name: "Image preview" });
    await expect(dialog).toBeVisible();
    const close =
      page.viewportSize()!.width < 768
        ? await expectImageDialogContained(page)
        : dialog.getByRole("button", { name: "Close", exact: true });
    await capture("reopened");
    await close.click();
    await expect(page.getByRole("dialog", { name: "Image preview" })).toHaveCount(0);
  } finally {
    try {
      if (taskId) await apiClient.deleteTask(taskId);
      if (profileId) await apiClient.deleteAgentProfile(profileId, true);
    } finally {
      await backend.restart();
    }
  }
}

function richOutputCaptureState(noEcho: boolean, reload: boolean) {
  if (noEcho) return reload ? "ordered-reloaded" : "ordered-live";
  return reload ? "replay" : "task-live";
}

async function expectOrderedPair(first: Locator, last: Locator) {
  expect(
    await first.evaluate(
      (node, other) =>
        Boolean(node.compareDocumentPosition(other) & Node.DOCUMENT_POSITION_FOLLOWING),
      await last.elementHandle(),
    ),
  ).toBe(true);
}

async function checkFailedPreview(page: Page, session: SessionPage) {
  await session.waitForDirectInput(30_000);
  await session.sendMessageViaButton("/e2e:codex-rich-output-update-first-failure");
  const chat = session.activeChat();
  const error = chat.getByTestId("rich-output-error-trigger");
  await expect(error).toBeVisible({ timeout: 15_000 });
  await expect(chat.getByTestId("rich-output")).toHaveCount(1);
  await error.click();
  const errorDialog = page.getByRole("dialog", { name: "Visual output error" });
  await expect(errorDialog).toContainText("Codex preview fixture rejected.");
  await errorDialog.getByRole("button", { name: "Close", exact: true }).click();
  await expect(errorDialog).toBeHidden();

  await page.reload();
  await session.waitForLoad();
  const restoredChat = session.activeChat();
  const restoredError = restoredChat.getByTestId("rich-output-error-trigger");
  await expect(restoredError).toBeVisible();
  await expect(restoredChat.getByTestId("rich-output")).toHaveCount(1);
  await restoredError.click();
  const restoredErrorDialog = page.getByRole("dialog", { name: "Visual output error" });
  await expect(restoredErrorDialog).toContainText("Codex preview fixture rejected.");
  await restoredErrorDialog.getByRole("button", { name: "Close", exact: true }).click();
  await expect(restoredErrorDialog).toBeHidden();
  await expect(restoredChat.getByTestId("rich-output")).toHaveCount(1);
}
