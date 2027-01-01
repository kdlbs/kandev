import { openPhoneTaskSwitcher } from "../../helpers/phone-task-navigation";
import type { Page } from "@playwright/test";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { watchWs } from "../../helpers/causal-waits";
import { insertLegacySSHFixture } from "../../helpers/ssh-managed-fixture";
import { SessionPage } from "../../pages/session-page";

// Only the unselected SSH task's status reads are simulated. The selected
// session and the rest of the gateway use the regular backend.
async function interceptSSHStatus(page: Page, taskId: string) {
  const mock = { mode: "starting", reads: 0, dropped: 0 };
  await page.routeWebSocket(/\/ws$/, (socket) => {
    const server = socket.connectToServer();
    socket.onMessage((message) => {
      const frame = typeof message === "string" ? JSON.parse(message) : null;
      if (frame?.action !== "task.session.status" || frame.payload?.task_id !== taskId) {
        server.send(message);
        return;
      }
      mock.reads++;
      if (mock.mode === "timeout") {
        mock.dropped++;
        return;
      }
      const status =
        mock.mode === "starting"
          ? { state: "CREATED" }
          : {
              state: "RUNNING",
              remote_state: "running",
              remote_checked_at: new Date().toISOString(),
            };
      socket.send(
        JSON.stringify({ ...frame, type: "response", payload: { ...frame.payload, ...status } }),
      );
    });
  });
  return mock;
}

export async function checkSSHStatus(
  page: Page,
  api: ApiClient,
  seed: SeedData,
  tmpDir: string,
  mobile: boolean,
) {
  const { profileId } = insertLegacySSHFixture(tmpDir, "SSH status fixture", {
    ssh_host: "127.0.0.1",
  });
  const workflow = { workflow_id: seed.workflowId, workflow_step_id: seed.startStepId };
  const nav = await api.seedTask(seed.workspaceId, "Current conversation", workflow);
  await api.seedTaskSession(nav.task_id, {
    state: "WAITING_FOR_INPUT",
    agentProfileId: seed.agentProfileId,
  });
  const task = await api.createTask(seed.workspaceId, "SSH launch", {
    ...workflow,
    agent_profile_id: seed.agentProfileId,
    prepare_session: true,
    executor_profile_id: profileId,
  });
  try {
    watchWs(page);
    const mock = await interceptSSHStatus(page, task.id);
    await page.clock.install();
    await page.goto("/t/" + nav.task_id);
    await new SessionPage(page).waitForLoad();
    if (mobile) await openPhoneTaskSwitcher(page);
    const root = mobile ? page.locator('[role="dialog"]') : page;
    const trigger = root
      .locator('[data-task-row-id="' + task.id + '"]')
      .getByTestId("remote-executor-status-trigger");
    await expect.poll(() => mock.reads).toBeGreaterThan(0);
    if (mobile) await trigger.tap();
    else await trigger.hover();
    const panel = mobile
      ? page.getByTestId("remote-executor-status-drawer")
      : page.locator('[data-slot="tooltip-content"]:not([data-state="closed"])');
    const summary = panel.getByTestId("remote-executor-status-summary").first();
    const state = summary.getByTestId("remote-executor-status-state");
    const error = summary.getByTestId("remote-executor-status-error");
    const checked = summary.getByTestId("remote-executor-status-checked");
    await expect(state).toContainText("Loading status");
    await expect(error).toHaveCount(0);
    mock.mode = "timeout";
    await expect.poll(() => mock.dropped).toBe(1);
    mock.mode = "running";
    await page.clock.fastForward(10_001);
    await expect(state).toContainText("Unknown");
    await expect(error).toContainText("Remote executor status is unavailable.");
    await expect(checked).toHaveCount(0);
    await expect(trigger).toHaveClass(/text-muted-foreground/);
    await expect(state).toContainText("running");
    await expect(error).toHaveCount(0);
    await expect(checked).toBeVisible();
    await expect(trigger).toHaveClass(/text-emerald-500/);
    await expect(page).toHaveURL(new RegExp("/t/" + nav.task_id + "$"));
  } finally {
    await api.deleteTask(task.id);
    await api.deleteTask(nav.task_id);
  }
}
