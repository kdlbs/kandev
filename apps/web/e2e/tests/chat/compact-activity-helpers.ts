import { randomUUID } from "node:crypto";
import path from "node:path";
import { writeFile } from "node:fs/promises";
import type { Locator } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import { SessionPage } from "../../pages/session-page";
import {
  startRowFrameProbe,
  stopRowFrameProbe,
  stabilizeTranscriptLayout,
  waitForTranscriptEnd,
  waitForTranscriptOverflow,
} from "./reading-stability-helpers";

export function activityCases(phone: boolean) {
  liveActivity(phone);
  // @covers AC-UI-COMPACT-ACTIVITY-001.1 AC-UI-COMPACT-ACTIVITY-001.2 AC-UI-COMPACT-ACTIVITY-001.3 AC-UI-COMPACT-ACTIVITY-001.5 AC-UI-COMPACT-ACTIVITY-002.2
  test("inspect a compact run without moving the reader", async ({
    testPage: page,
    apiClient: api,
    seedData: seed,
    prCapture,
  }) => {
    watchWs(page);
    const task = await api.createTask(seed.workspaceId, "Simplify Quick Chat toolbar controls", {
      description: "Check the toolbar documentation and update the task plan.",
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      agent_profile_id: seed.agentProfileId,
      repository_ids: [seed.repositoryId],
    });
    const { session_id: id } = await api.seedTaskSession(task.id, {
      state: "IDLE",
      agentProfileId: seed.agentProfileId,
    });
    await api.seedAgentMessages(id, 24, "Context");
    const now = new Date().toISOString();
    const say = (content: string) =>
      api.seedSessionMessage(id, {
        type: "message",
        content,
        turnStartedAt: now,
        turnCompletedAt: now,
      });
    await say(
      "I found two guides that still mention the old toolbar. I’ll update both and check the examples.",
    );
    const commands = [
      "rg toolbar docs/public",
      "cat docs/public/quick-chat.md",
      "git diff --stat",
      "git status --short",
      "rg QuickChat apps/web",
      "ls docs/public",
      "pnpm test",
    ];
    for (const [i, command] of commands.entries()) {
      await api.seedSessionMessage(id, {
        type: "tool_execute",
        content: command,
        metadata: {
          status: "complete",
          tool_call_id: "tool-" + i,
          normalized: {
            shell_exec: {
              command,
              work_dir: "/workspace",
              output: { exit_code: 0, stdout: "Toolbar reference" },
            },
          },
        },
      });
    }
    await api.seedSessionMessage(id, {
      type: "tool_execute",
      content: "pnpm lint",
      metadata: {
        status: "complete",
        tool_call_id: "lint",
        normalized: { shell_exec: { background: true, command: "pnpm lint" } },
      },
    });
    await api.seedSessionMessage(id, {
      type: "tool_call",
      content: "Check both guides",
      metadata: {
        status: "complete",
        tool_call_id: "review",
        normalized: {
          kind: "subagent_task",
          subagent_task: {
            subagent_type: "Reviewer",
            description: "Check both guides",
            status: "completed",
            result_text: "Both guides now use the new toolbar.",
          },
        },
      },
    });
    await say("The guides are updated. The examples still pass.");
    await page.goto("/t/" + task.id);
    const session = new SessionPage(page);
    await session.waitForLoad();
    const chat = session.activeChat();
    const list = chat.locator(".chat-message-list");
    const groups = chat.getByTestId("activity-toggle");
    const group = groups.filter({ hasText: "7 tool calls" });
    const activate = (row: Locator) => (phone ? row.tap() : row.click());
    await expect(groups).toHaveCount(2);
    await expect(group).toHaveAttribute("aria-expanded", "false");
    await expect(chat.getByTestId("activity-command")).toHaveCount(0);
    await waitForTranscriptOverflow(list);
    await waitForTranscriptEnd(list);
    await stabilizeTranscriptLayout(page, list);
    if (phone) expect((await group.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    const view = phone ? "phone" : "desktop";
    await prCapture.screenshot(view + "-activity", {
      caption: "Collapsed tools, background command and reviewer",
    });
    const row = await group.evaluate((el) => el.closest('[id^="msg-"]')!.id);
    await startRowFrameProbe(list, row);
    await activate(group);
    const history = chat.getByTestId("activity-command");
    await expect(history).toHaveCount(7);
    await expect(groups.filter({ hasText: "Launched" })).toHaveAttribute("aria-expanded", "false");
    await stabilizeTranscriptLayout(page, list);
    const frames = await stopRowFrameProbe(page);
    await writeFile(test.info().outputPath("inspect.json"), JSON.stringify(frames));
    expect(frames.maxDisplacement).toBeLessThanOrEqual(1);
    await prCapture.screenshot(view + "-history", {
      caption: "Inspecting command history independently",
    });
    await activate(history.filter({ hasText: commands[0] }));
    await expect(chat.getByTestId("tool-execute-command")).toHaveText(commands[0]);
    await activate(chat.getByRole("button", { name: "Show command output" }));
    await expect(chat.getByTestId("tool-execute-output")).toContainText("Toolbar reference");
    await activate(group);
    await waitForTranscriptEnd(list);
    await activate(chat.getByTestId("subagent-card").getByRole("button"));
    await expect(group).toHaveAttribute("aria-expanded", "false");
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(
      true,
    );
  });
}

// @covers AC-UI-COMPACT-ACTIVITY-002.1 AC-UI-COMPACT-ACTIVITY-002.3
function liveActivity(phone: boolean) {
  test("live activity updates the same row and respects manual expansion", async ({
    testPage: page,
    apiClient: api,
    seedData: seed,
    backend,
  }) => {
    test.setTimeout(90000);
    const ws = watchWs(page);
    const next = path.join(backend.tmpDir, randomUUID());
    const finish = path.join(backend.tmpDir, randomUUID());
    const script = [
      'e2e:message("Checking toolbar references")',
      'e2e:shell_result("ls docs","guides")',
      `e2e:await_file(${JSON.stringify(next)})`,
      'e2e:shell_result("ls src","toolbar")',
      `e2e:await_file(${JSON.stringify(finish)})`,
      'e2e:message("Both guides checked")',
    ].join("\n");
    const task = await api.createTaskWithAgent(
      seed.workspaceId,
      "Review the toolbar",
      seed.agentProfileId,
      {
        description: script,
        workflow_id: seed.workflowId,
        workflow_step_id: seed.startStepId,
        repository_ids: [seed.repositoryId],
      },
    );
    try {
      await page.goto("/t/" + task.id);
      const session = new SessionPage(page);
      await session.waitForLoad();
      const chat = session.activeChat();
      const group = chat.getByTestId("activity-toggle");
      await expect(group).toHaveAttribute("aria-expanded", "false");
      const initial = await group.elementHandle();
      await (phone ? group.tap() : group.click());
      await expect(chat.getByTestId("tool-execute-command")).toHaveText("ls docs");
      if (!task.session_id) throw new Error("Missing live activity session");
      const secondCommand = ws.waitForEvent("session.message.added", {
        where: (payload) =>
          payload.session_id === task.session_id && payload.type === "tool_execute",
      });
      await writeFile(next, "next");
      await secondCommand;
      await expect(chat.getByTestId("activity-command")).toHaveCount(2);
      expect(await group.evaluate((node, original) => node === original, initial)).toBe(true);
      await expect(group).toHaveAttribute("aria-expanded", "true");
      await (phone ? group.tap() : group.press("Enter"));
      const completed = ws.waitForEvent("session.turn.completed", {
        where: (payload) => payload.session_id === task.session_id,
      });
      await writeFile(finish, "done");
      await completed;
      await expect(chat.getByText("Both guides checked", { exact: true })).toBeVisible();
      await expect(group).toHaveAttribute("aria-expanded", "false");
      await expect(group).toContainText("2 tool calls");
    } finally {
      await Promise.all([writeFile(next, "next"), writeFile(finish, "done")]);
    }
  });
}
