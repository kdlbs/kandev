import type { Page } from "@playwright/test";
import { expect, type SeedData } from "../../fixtures/test-base";
import type { ApiClient } from "../../helpers/api-client";
import { KanbanPage } from "../../pages/kanban-page";

// Holds the browser socket in its connecting state until released, and simulates
// the status replies because the test has no Remote Docker host.
async function holdWebSocket(page: Page, taskId: string) {
  let release: () => void = () => undefined;
  const released = new Promise<void>((resolve) => {
    release = resolve;
  });
  const mock = { reads: 0, release };
  await page.routeWebSocket(/\/ws$/, async (socket) => {
    await released;
    const server = socket.connectToServer();
    socket.onMessage((message) => {
      const frame = typeof message === "string" ? JSON.parse(message) : null;
      if (frame?.action !== "task.session.status" || frame.payload?.task_id !== taskId) {
        server.send(message);
        return;
      }
      mock.reads++;
      const status = { remote_state: "running", remote_checked_at: new Date().toISOString() };
      socket.send(
        JSON.stringify({ ...frame, type: "response", payload: { ...frame.payload, ...status } }),
      );
    });
  });
  return mock;
}

export async function checkStatusAfterConnection(page: Page, api: ApiClient, seed: SeedData) {
  const executor = await api.createExecutor("E2E held connection", "remote_docker", {
    ssh_host: "build-box.invalid",
    ssh_user: "kandev",
    ssh_identity_source: "agent",
    ssh_host_fingerprint: "SHA256:e2e-pinned",
  });
  const profile = await api.createExecutorProfile(executor.id, { name: "held connection" });
  let taskId: string | undefined;
  try {
    const task = await api.createTask(seed.workspaceId, "Remote Docker on load", {
      workflow_id: seed.workflowId,
      workflow_step_id: seed.startStepId,
      agent_profile_id: seed.agentProfileId,
      prepare_session: true,
      executor_profile_id: profile.id,
    });
    taskId = task.id;
    const mock = await holdWebSocket(page, task.id);
    const board = new KanbanPage(page);
    await board.goto(seed.workflowId);
    const trigger = board.taskCard(task.id).getByTestId("remote-executor-status-trigger");
    await expect(trigger).toHaveClass(/text-muted-foreground/);
    expect(mock.reads).toBe(0);

    mock.release();

    await expect(trigger).toHaveClass(/text-emerald-500/);
    expect(mock.reads).toBe(1);
  } finally {
    if (taskId) await api.deleteTask(taskId);
    await api.deleteExecutorProfile(profile.id);
    await api.deleteExecutor(executor.id);
  }
}
