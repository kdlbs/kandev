import { randomUUID } from "node:crypto";
import path from "node:path";
import { writeFile } from "node:fs/promises";
import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { watchWs } from "../../helpers/causal-waits";

/** Vertical distance between the chevron's centre and the label text's centre. */
function chevronOffset(summary: Locator) {
  return summary.evaluate((button) => {
    const text = document.createRange();
    text.selectNodeContents(button.firstChild!);
    const center = (box: DOMRect) => box.y + box.height / 2;
    const chevron = button.querySelector("svg")!.getBoundingClientRect();
    return center(chevron) - center(text.getBoundingClientRect());
  });
}

// @covers AC-UI-COMPACT-ACTIVITY-004.2 AC-UI-COMPACT-ACTIVITY-005.1 AC-UI-COMPACT-ACTIVITY-005.2
export function completedTurnCases(phone: boolean) {
  preserveInspection(phone);
  test("completed work folds independently from the final reply", async ({
    testPage: page,
    apiClient: api,
    seedData: seed,
    prCapture,
  }) => {
    await page.setViewportSize(phone ? { width: 390, height: 844 } : { width: 1280, height: 800 });
    const task = await api.createTask(seed.workspaceId, "Check the chat input", {
      description: "Review the model picker.",
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      agent_profile_id: seed.agentProfileId,
      repository_ids: [seed.repositoryId],
    });
    const { session_id: id } = await api.seedTaskSession(task.id, {
      state: "IDLE",
      agentProfileId: seed.agentProfileId,
    });
    const start = new Date(Date.now() - 125000).toISOString();
    const { turnId } = await api.seedSessionMessage(id, {
      type: "message",
      authorType: "user",
      newTurn: true,
      content: "Check the model picker on mobile.",
      createdAt: start,
      turnStartedAt: start,
    });
    const progress = "I’ll check the picker and its tests.";
    await api.seedSessionMessage(id, { type: "message", content: progress });
    for (const file of ["package.json", "model-selector.tsx"]) {
      await api.seedSessionMessage(id, {
        type: "tool_read",
        content: "Read " + file,
        metadata: {
          status: "complete",
          tool_call_id: file,
          normalized: { read_file: { file_path: file, output: { content: "", line_count: 20 } } },
        },
      });
    }
    const final = "The model and effort both fit on mobile.";
    await api.seedSessionMessage(id, { type: "message", content: final });
    if (!turnId) throw new Error("Missing turn");
    await api.completeSessionTurn(turnId);
    await page.goto("/t/" + task.id);
    const session = new SessionPage(page);
    await session.waitForLoad();
    const chat = session.activeChat();
    const summary = chat.getByTestId("completed-turn-toggle");
    const toggle = () => (phone ? summary.tap() : summary.press("Enter"));
    await expect(summary).toHaveText(/Worked for 2m \d+s/);
    await expect(chat.getByText(final, { exact: true })).toBeVisible();
    await expect(chat.getByText(progress)).toBeHidden();
    expect(Math.abs(await chevronOffset(summary))).toBeLessThanOrEqual(1);
    await prCapture.screenshot(phone ? "phone-fold" : "desktop-fold", {
      locator: chat,
      caption: "Final answer with completed work collapsed",
    });
    await toggle();
    await expect(chat.getByText(progress)).toBeVisible();
    const group = chat.getByTestId("activity-toggle");
    await expect(group).toHaveText("Read 2 files");
    const label = group.getByTestId("activity-description");
    const before = await label.boundingBox();
    if (phone) {
      expect((await group.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await group.tap();
    } else {
      await group.hover();
      expect(await label.boundingBox()).toEqual(before);
      await group.press("Space");
    }
    await expect(chat.getByText("package.json", { exact: true })).toBeVisible();
    await toggle();
    await expect(group).toBeHidden();
    await toggle();
    await expect(group).toHaveAttribute("aria-expanded", "true");
    await prCapture.screenshot(phone ? "phone-inspect" : "desktop-inspect", {
      locator: chat,
      caption: "Reader reopened completed work and retained the expanded files",
    });
    if (phone) {
      await page.setViewportSize({ width: 320, height: 680 });
      expect(await group.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
    }
    await page.reload();
    await session.waitForLoad();
    await expect(summary).toBeVisible();
    await expect(group).toBeHidden();
    await expect(chat.getByText(final, { exact: true })).toHaveCount(1);
  });
}

// @covers AC-UI-COMPACT-ACTIVITY-005.2
function preserveInspection(phone: boolean) {
  test("keeps an inspected command visible when the final answer arrives", async ({
    testPage: page,
    apiClient: api,
    seedData: seed,
    backend,
    prCapture,
  }) => {
    const finish = path.join(backend.tmpDir, randomUUID());
    const task = await api.createTaskWithAgent(
      seed.workspaceId,
      "Check the chat input",
      seed.agentProfileId,
      {
        description: [
          'e2e:shell_result("pnpm test","Passed")',
          `e2e:await_file(${JSON.stringify(finish)})`,
          'e2e:message("The checks passed.")',
        ].join("\n"),
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
      },
    );
    try {
      const ws = watchWs(page);
      await page.goto("/t/" + task.id);
      const session = new SessionPage(page);
      await session.waitForLoad();
      const chat = session.activeChat();
      const group = chat.getByTestId("activity-toggle");
      await expect(group.getByTestId("activity-description")).toHaveText("Working...");
      await expect(group).toHaveAttribute("aria-expanded", "false");
      if (phone) await group.tap();
      else await group.press("Enter");
      const command = chat.getByTestId("tool-execute-command");
      await expect(command).toBeVisible();
      const completed = ws.waitForEvent("session.turn.completed", {
        where: (payload) => payload.session_id === task.session_id,
      });
      await writeFile(finish, "finish");
      await completed;
      await expect(chat.getByTestId("completed-turn-toggle")).toBeVisible();
      await expect(command).toBeVisible();
      await expect(group).toHaveAttribute("aria-expanded", "true");
      await expect(chat.getByText("The checks passed.", { exact: true })).toBeVisible();
      await prCapture.screenshot(phone ? "phone-preserve" : "desktop-preserve", {
        locator: chat,
        caption: "Inspected command after completion",
      });
    } finally {
      await writeFile(finish, "finish");
    }
  });
}
