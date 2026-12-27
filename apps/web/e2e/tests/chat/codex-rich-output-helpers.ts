import { expect, type Page } from "@playwright/test";
import type { BackendContext } from "../../fixtures/backend";
import type { SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { expectImageDialogContained } from "./rich-output-image-helpers";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";

export async function checkCodexRichOutput(
  page: Page,
  backend: BackendContext,
  apiClient: ApiClient,
  seedData: SeedData,
  capture: (state: "preview" | "unavailable") => Promise<void>,
) {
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
    const delivered = ws.waitForEvent("session.message.added", {
      where: (payload) =>
        payload.session_id === task.session_id &&
        typeof payload.content === "string" &&
        payload.content.includes("show_rich_output_kandev"),
    });
    await session.sendMessageViaButton("/e2e:codex-rich-output-update-first");
    await delivered;
    for (const reload of [false, true]) {
      if (reload) {
        await page.reload();
        await session.waitForLoad();
      }
      const report = session.activeChat().getByTestId("rich-output");
      await expect(report).toHaveCount(1, { timeout: 30_000 });
      await expect(report).toContainText("Codex update-first preview");
      const image = report.locator("img");
      await expect(
        report.getByTestId("rich-output-file").filter({ hasText: "Unavailable mockup" }),
      ).toContainText("Preview unavailable");
      await expect(image).toBeVisible();
      await expect
        .poll(() => image.evaluate((img: HTMLImageElement) => img.naturalWidth))
        .toBe(160);
      expect(
        await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth),
      ).toBe(true);
    }
    await checkFailedPreview(page, session);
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

async function checkFailedPreview(page: Page, session: SessionPage) {
  await session.waitForDirectInput(30_000);
  await session.sendMessageViaButton("/e2e:codex-rich-output-update-first-failure");
  const chat = session.activeChat();
  const error = chat.getByTestId("rich-output-error-trigger");
  await expect(error).toBeVisible({ timeout: 15_000 });
  await expect(chat.getByTestId("rich-output")).toHaveCount(1);

  await page.reload();
  await session.waitForLoad();
  await expect(error).toBeVisible();
  await expect(chat.getByTestId("rich-output")).toHaveCount(1);
}
