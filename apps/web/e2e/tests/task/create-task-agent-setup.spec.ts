import { expect, test } from "../../fixtures/test-base";
import { useRegularMode } from "../../helpers/regular-mode";
import { KanbanPage } from "../../pages/kanban-page";
import {
  allowAgentSetupGatewayAccess,
  installHostSetupReadinessRoutes,
  mockCodexLogin,
} from "../settings/agent-setup-readiness-helpers";
import { createHostSetupProfile } from "./task-host-setup-profile";

useRegularMode();

test.describe("task host setup on desktop", () => {
  test("keeps setup scoped to the host executor and starts the retained draft once", async ({
    testPage,
    prCapture,
    apiClient,
    backend,
    seedData,
  }) => {
    test.setTimeout(180_000);
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
    const profile = await createHostSetupProfile(apiClient, `E2E Task Host Setup ${Date.now()}`);
    const docker = await apiClient.createExecutor(
      `E2E Task Setup Docker ${Date.now()}`,
      "local_docker",
    );
    await apiClient.createExecutorProfile(docker.id, {
      name: "Task Setup Docker Profile",
      config: {
        image_tag: "kandev-mock-agent:test",
        dockerfile: "FROM busybox\nWORKDIR /workspace\n",
      },
    });
    const { probeStarted, releaseProbe } = await installHostSetupReadinessRoutes(testPage, {
      holdProbe: true,
    });
    await testPage.route("**/api/v1/remote-credentials", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({ auth_specs: [] }),
      }),
    );

    let createdTaskRequests = 0;
    testPage.on("request", (request) => {
      if (request.method() === "POST" && new URL(request.url()).pathname === "/api/v1/tasks") {
        createdTaskRequests++;
      }
    });

    let createdTaskId: string | undefined;
    try {
      const kanban = new KanbanPage(testPage);
      await kanban.goto();
      await kanban.createTaskButton.first().click();
      const dialog = testPage.getByTestId("create-task-dialog");
      await expect(dialog).toBeVisible();
      const title = "Task setup draft survives executor switch";
      const prompt = "Return to this exact draft after checking host sign-in.";
      await dialog.getByTestId("task-title-input").fill(title);
      await dialog.getByTestId("task-description-input").fill(prompt);

      const agentSelector = dialog.getByTestId("agent-profile-selector");
      await agentSelector.click();
      await testPage.getByRole("option", { name: new RegExp(profile.name) }).click();
      await expect(agentSelector).toContainText(profile.name);
      const setup = dialog.getByTestId("task-agent-host-setup");
      await expect(setup).toBeVisible();
      await expect(setup.getByTestId("task-agent-host-setup-message")).toHaveText(
        /Claude is not signed in\.$/,
      );
      await expect(
        dialog.getByTestId("task-create-dialog-footer").getByTestId("task-agent-host-setup"),
      ).toBeVisible();
      await expect(setup.getByRole("button", { name: /^Sign in: / })).toHaveCount(1);
      await expect(dialog.getByTestId("task-create-dialog-supporting-notice")).toHaveCount(0);
      await expect(agentSelector).not.toContainText(/sign.?in/i);

      await prCapture.screenshot("desktop-start-task-sign-in");
      await setup.getByRole("button", { name: /^Sign in: / }).click();
      const loginDone = testPage.getByTestId("agent-login-done");
      await expect(loginDone).toBeVisible();
      await loginDone.click();
      await probeStarted;
      await expect(setup.getByTestId("host-setup-checking-claude-acp")).toContainText(
        "Checking sign-in",
      );
      await testPage.keyboard.press("Escape");
      await expect(loginDone).toHaveCount(0);

      const executorSelector = dialog.getByTestId("executor-profile-selector");
      await executorSelector.click();
      await testPage.getByRole("option", { name: /Task Setup Docker Profile/ }).click();
      await expect(executorSelector).toContainText("Task Setup Docker Profile");
      await expect(dialog.getByTestId("task-agent-host-setup")).toHaveCount(0);

      const probeResponse = testPage.waitForResponse((response) =>
        response.url().endsWith("/api/v1/agent-capabilities/claude-acp/probe"),
      );
      releaseProbe();
      await probeResponse;
      await expect(dialog.getByTestId("task-title-input")).toHaveValue(title);
      await expect(dialog.getByTestId("task-description-input")).toContainText(prompt);

      const worktreeExecutor = (await apiClient.listExecutors()).executors.find((executor) =>
        executor.profiles?.some((candidate) => candidate.id === seedData.worktreeExecutorProfileId),
      );
      const worktreeProfile = worktreeExecutor?.profiles?.find(
        (candidate) => candidate.id === seedData.worktreeExecutorProfileId,
      );
      if (!worktreeProfile) throw new Error("E2E worktree profile is missing");
      await executorSelector.click();
      await testPage.getByRole("option", { name: new RegExp(worktreeProfile.name) }).click();
      await expect(executorSelector).toContainText(worktreeProfile.name);
      await expect(dialog.getByTestId("task-agent-host-setup")).toHaveCount(0);
      await prCapture.screenshot("desktop-start-task-ready");
      await expect(agentSelector).toContainText(profile.name);

      const start = dialog.getByTestId("submit-start-agent");
      await expect(start).toBeEnabled({ timeout: 30_000 });
      await start.click();
      await expect(testPage).toHaveURL(/\/t\/[0-9a-f-]+(?:\?.*)?$/i, { timeout: 60_000 });
      await expect.poll(() => createdTaskRequests).toBe(1);
      const taskId = new URL(testPage.url()).pathname.split("/").at(-1);
      if (!taskId) throw new Error("task create did not navigate to the new task");
      createdTaskId = taskId;
      const task = await apiClient.getTask(taskId);
      expect(task.title).toBe(title);
    } finally {
      releaseProbe();
      if (createdTaskId)
        await apiClient.deleteTask(createdTaskId, { discardWorktreeChanges: true }).catch(() => {});
      await apiClient.deleteExecutor(docker.id).catch(() => {});
      await profile.cleanup().catch(() => {});
      await backend.restart();
    }
  });
});

test("Codex approval returns to the intact draft without submitting", async ({
  testPage,
  apiClient,
  backend,
  prCapture,
}) => {
  await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
  await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
  const profile = await createHostSetupProfile(apiClient, "Codex draft setup", "codex-acp");
  try {
    const flow = await mockCodexLogin(testPage, backend.frontendUrl);
    const kanban = new KanbanPage(testPage);
    await kanban.goto();
    await kanban.createTaskButton.first().click();
    const dialog = testPage.getByTestId("create-task-dialog");
    const title = dialog.getByTestId("task-title-input");
    const prompt = dialog.getByTestId("task-description-input");
    await title.fill("Connect Codex");
    await prompt.fill("Preserve this draft.");
    const selector = dialog.getByTestId("agent-profile-selector");
    await selector.click();
    await testPage.getByRole("option", { name: new RegExp(profile.name) }).click();
    let submits = 0;
    testPage.on("request", (req) => {
      if (req.method() === "POST" && new URL(req.url()).pathname === "/api/v1/tasks") submits++;
    });
    await dialog.getByRole("button", { name: /^Sign in: / }).click();
    await expect(testPage.getByText("TEST-CODE")).toBeVisible();
    flow.approve();
    await expect(dialog.getByTestId("task-agent-host-setup")).toHaveCount(0, { timeout: 10000 });
    await expect(title).toHaveValue("Connect Codex");
    await expect(prompt).toContainText("Preserve this draft.");
    await expect(selector).toContainText(profile.name);
    await expect(testPage.getByText("TEST-CODE")).toHaveCount(0);
    expect(submits).toBe(0);
    await prCapture.screenshot("codex-ready-draft");
  } finally {
    await profile.cleanup().catch(() => {});
    await backend.restart();
  }
});
