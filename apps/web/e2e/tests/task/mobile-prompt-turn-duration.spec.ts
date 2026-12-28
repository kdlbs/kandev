import { expect } from "@playwright/test";
import { test } from "../../fixtures/test-base";
import { randomUUID } from "node:crypto";
import path from "node:path";
import { writeFile } from "node:fs/promises";
import { SessionPage } from "../../pages/session-page";

const DONE_STATES = ["COMPLETED", "WAITING_FOR_INPUT"];

test.describe("Prompt turn duration on mobile", () => {
  test("keeps the settled prompt duration visible and contained", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    const prompt = "Mobile prompt turn duration seeded prompt";
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile prompt duration task",
      seedData.agentProfileId,
      {
        description: prompt,
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    if (!task.session_id) throw new Error("Mobile prompt duration task did not create a session");
    await expect
      .poll(
        async () => {
          const { sessions } = await apiClient.listTaskSessions(task.id);
          return DONE_STATES.includes(sessions[0]?.state ?? "");
        },
        { timeout: 45_000 },
      )
      .toBe(true);

    let messageId: string | null = null;
    await expect
      .poll(async () => {
        const { messages } = await apiClient.listSessionMessages(task.session_id!);
        messageId =
          messages.find((message) => message.author_type === "user" && message.content === prompt)
            ?.id ?? null;
        return messageId;
      })
      .not.toBeNull();

    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    const row = session.activeChat().locator(`#msg-${messageId!}`);
    await expect(row).toHaveCount(1);
    await row.getByTestId("user-message-bubble").tap();
    const duration = row.getByTestId("message-turn-duration");
    const actions = duration.locator("xpath=..");
    await expect(duration).toBeVisible();
    await expect(actions).toHaveCSS("opacity", "1");
    await expect(duration).toHaveCSS("white-space", "nowrap");
    const durationBox = await duration.boundingBox();
    const actionsBox = await actions.boundingBox();
    const fits = await actions.evaluate(
      (action) => (action as HTMLElement).scrollWidth <= (action as HTMLElement).clientWidth,
    );
    const contained =
      !!durationBox &&
      !!actionsBox &&
      durationBox.x >= actionsBox.x &&
      durationBox.x + durationBox.width <= actionsBox.x + actionsBox.width;
    expect({ fits, contained }).toEqual({ fits: true, contained: true });
    await prCapture.screenshot("phone-turn-duration", {
      caption: "Elapsed time remains visible beside a completed prompt on a phone.",
    });

    await testPage.setViewportSize({ width: 700, height: 800 });
    await testPage.reload();
    await session.waitForLoad();
    expect(await testPage.evaluate(() => window.matchMedia("(pointer: coarse)").matches)).toBe(
      true,
    );

    const tabletRow = session.activeChat().locator(`#msg-${messageId!}`);
    await expect(tabletRow).toHaveCount(1);
    const tabletDuration = tabletRow.getByTestId("message-turn-duration");
    await expect(tabletDuration.locator("xpath=..")).toHaveCSS("opacity", "1");
  });

  test("keeps live Working text adjacent to elapsed time at phone widths", async ({
    testPage,
    apiClient,
    seedData,
    backend,
    prCapture,
  }) => {
    test.setTimeout(90_000);
    const release = path.join(backend.tmpDir, randomUUID());
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Mobile live activity layout",
      seedData.agentProfileId,
      {
        description: [
          'e2e:message("Activity can be interrupted.")',
          'e2e:shell_result("ls docs","guides")',
          `e2e:await_file(${JSON.stringify(release)})`,
        ].join("\n"),
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );

    try {
      await testPage.goto(`/t/${task.id}`);
      const session = new SessionPage(testPage);
      await session.waitForLoad();
      const chat = session.activeChat();
      const header = chat.getByTestId("activity-header-row");
      const description = header.getByTestId("activity-description");
      const elapsed = header.getByTestId("turn-elapsed-time");
      await expect(description).toHaveText(/Working/, { timeout: 45_000 });
      await expect(elapsed).toBeVisible();
      const measurements: Array<{
        width: number;
        textRight: number;
        timerLeft: number;
        gap: number;
      }> = [];

      for (const viewport of [
        { width: 390, height: 844 },
        { width: 951, height: 669 },
      ]) {
        await testPage.setViewportSize(viewport);
        const geometry = await header.evaluate((element) => {
          const label = element.querySelector<HTMLElement>('[data-testid="activity-description"]');
          const timer = element.querySelector<HTMLElement>('[data-testid="turn-elapsed-time"]');
          if (!label || !timer) return null;
          const range = document.createRange();
          range.selectNodeContents(label);
          return {
            textRight: range.getBoundingClientRect().right,
            timerLeft: timer.getBoundingClientRect().left,
          };
        });
        expect(geometry, `missing Working geometry at ${viewport.width}px`).not.toBeNull();
        if (!geometry) continue;
        const gap = geometry.timerLeft - geometry.textRight;
        measurements.push({ width: viewport.width, ...geometry, gap });
        await test.info().attach(`working-gap-${viewport.width}`, {
          body: JSON.stringify({ ...viewport, ...geometry, gap }, null, 2),
          contentType: "application/json",
        });
        await prCapture.screenshot(`phone-working-${viewport.width}`, {
          caption: `Live Working label and elapsed time at ${viewport.width}px phone width.`,
        });
      }
      expect(
        measurements.every(({ gap }) => gap >= 0 && gap <= 16),
        `text-to-timer gaps must remain within 16px: ${JSON.stringify(measurements)}`,
      ).toBe(true);
    } finally {
      await writeFile(release, "release");
    }
  });
});
