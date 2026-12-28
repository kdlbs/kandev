import { test as base, expect } from "../../fixtures/office-fixture";

const test = base.extend<{ chatAgentId: string }>({
  chatAgentId: async ({ officeSeed, officeApi }, use) => {
    const { agentId } = officeSeed;
    const original = await officeApi.getAgent(agentId);
    try {
      await officeApi.updateAgent(agentId, { executor_preference: "{}" });
      await use(agentId);
    } finally {
      await officeApi.updateAgent(agentId, { executor_preference: original.executor_preference });
      await officeApi.updateAgentStatus(agentId, String(original.status));
    }
  },
});

test("open the agent chat, receive a real mock reply and reopen it", async ({
  testPage,
  officeSeed,
  chatAgentId,
  backend,
  officeApi,
}) => {
  test.setTimeout(150_000);
  const api = `${backend.baseUrl}/api/v1/office/workspaces/${officeSeed.workspaceId}/agents/${chatAgentId}/chat`;
  const project = await testPage.request.post(
    backend.baseUrl + "/api/v1/office/workspaces/" + officeSeed.workspaceId + "/projects",
    { data: { name: "Chat project", executor_config: JSON.stringify({ type: "local_pc" }) } },
  );
  expect(project.ok()).toBe(true);
  const icon = testPage.getByRole("link", { name: /^CEO.*Chat$/ });
  await testPage.goto("/office/tasks");
  await testPage.getByRole("link", { name: /^CEO.*Chat$/ }).click();
  await expect(testPage.getByRole("textbox", { name: "Send a message..." })).toBeEnabled();
  expect((await (await testPage.request.get(api)).json()).messages).toEqual([]);
  const composer = testPage.getByRole("textbox", { name: "Send a message..." });
  await composer.fill("/e2e:simple-message");
  await testPage.goto("/office/tasks");
  const otherAgent = await officeApi.createAgent(officeSeed.workspaceId, {
    name: "Draft isolation",
    role: "worker",
  });
  const otherChat = `/office/agents/${otherAgent.id}/chat?workspaceId=${officeSeed.workspaceId}`;
  await testPage.goto(`/office/agents/missing-agent/chat?workspaceId=${officeSeed.workspaceId}`);
  await expect(testPage.getByText("Agent not found.", { exact: true })).toBeVisible();
  await expect(composer).toHaveCount(0);
  await testPage.goto(otherChat);
  await expect(composer).toBeEnabled();
  await expect(composer).toHaveValue("");
  await testPage.goto("/office/tasks");
  await icon.click();
  await expect(composer).toHaveValue("/e2e:simple-message");
  expect((await (await testPage.request.get(api)).json()).messages).toEqual([]);
  await testPage.reload();
  await expect(composer).toHaveValue("/e2e:simple-message");
  await testPage.route(api, (route) =>
    route.request().method() === "POST"
      ? route.fulfill({ status: 503, json: { error: "Could not save message" } })
      : route.fallback(),
  );
  const rejected = testPage.waitForResponse(
    (r) => r.url() === api && r.request().method() === "POST",
  );
  await testPage.getByRole("button", { name: "Send", exact: true }).click();
  expect((await rejected).status()).toBe(503);
  await expect(testPage.getByRole("alert")).toContainText("Failed to send message");
  await expect(composer).toHaveValue("/e2e:simple-message");
  await testPage.unroute(api);
  await testPage.reload();
  await expect(composer).toHaveValue("/e2e:simple-message");
  const projectPicker = testPage.getByRole("combobox", { name: "Project", exact: true });
  await projectPicker.selectOption({ label: "Chat project" });
  const selectedProject = await projectPicker.inputValue();
  const submitted = testPage.waitForResponse(
    (r) => r.url() === api && r.request().method() === "POST",
  );
  await testPage.getByRole("button", { name: "Send", exact: true }).click();
  const response = await submitted;
  expect(response.ok()).toBe(true);
  expect(response.request().postDataJSON().project_id).toBe(selectedProject);
  await testPage.getByRole("link", { name: "Tasks", exact: true }).first().click();
  await expect
    .poll(
      async () => {
        const { messages } = await (await testPage.request.get(api)).json();
        return messages.some((m: { author_type: string }) => m.author_type === "agent");
      },
      { timeout: 90_000 },
    )
    .toBe(true);
  await testPage.reload();
  await expect(icon).toHaveAccessibleDescription(/New messages/);
  await icon.click();
  const conversation = testPage.getByRole("region", { name: /^CEO.*Chat$/ });
  const reply = conversation
    .getByRole("listitem")
    .filter({ has: testPage.getByText("CEO", { exact: true }) });
  await expect(reply).toContainText("completed the analysis", { timeout: 90_000 });
  await expect(icon).not.toHaveAccessibleDescription(/New messages/);
  await expect(conversation.getByRole("status")).toHaveText("Completed", { timeout: 30_000 });
  await backend.restart();
  await testPage.reload();
  const sent = conversation
    .getByRole("listitem")
    .filter({ has: testPage.getByText("You", { exact: true }) });
  await expect(sent.getByText("/e2e:simple-message", { exact: true })).toHaveCount(1);
  await expect(reply).toContainText("completed the analysis");
  await officeApi.updateAgentStatus(chatAgentId, "paused");
  await expect(composer).toHaveValue("");
  const second = {
    submission_id: "2aba504d-04b4-4346-bd5a-8d37e3c413f8",
    body: "What comes next?",
    project_id: selectedProject,
  };
  const held = await testPage.request.post(api, { data: second });
  expect(held.status()).toBe(409);
  expect((await held.json()).error).toContain("paused");
  await officeApi.updateAgentStatus(chatAgentId, "idle");
  const retry = await testPage.request.post(api, { data: second });
  expect(retry.ok()).toBe(true);
  const repeated = await testPage.request.post(api, { data: second });
  expect(await repeated.json()).toEqual(await retry.json());
  await testPage.reload();
  await expect(sent.getByText(second.body, { exact: true })).toHaveCount(1);
  await expect(reply).toHaveCount(2, { timeout: 90_000 });
});

test("expand the latest activity for this chat message", async ({
  testPage,
  officeSeed,
  apiClient,
}) => {
  const { agentId, workspaceId } = officeSeed;
  const at = new Date().toISOString();
  const { run_id: runId } = await apiClient.seedRun({
    agentProfileId: agentId,
    reason: "task_comment",
    status: "claimed",
    claimedAt: at,
  });
  await apiClient.seedRunEvent({ runId, eventType: "runtime.action", level: "info" });
  await testPage.route(
    `**/api/v1/office/workspaces/${workspaceId}/agents/${agentId}/chat`,
    (route) =>
      route.fulfill({
        json: {
          messages: [
            {
              id: "m",
              author_type: "user",
              author_id: "default-user",
              body: "Check the build",
              created_at: at,
            },
          ],
          delivery: {
            m: { status: "running", run_id: runId, activity: { kind: "tool_call", at } },
          },
        },
      }),
  );
  await testPage.goto(`/office/agents/${agentId}/chat?workspaceId=${workspaceId}`);
  const message = testPage.getByRole("listitem").filter({ hasText: "Check the build" });
  await expect(message.getByText("Tool call", { exact: true })).toBeHidden();
  const progress = message.getByRole("button", { name: /Agent running/ });
  await expect(progress).toHaveAttribute("aria-expanded", "false");
  await progress.click();
  await expect(progress).toHaveAttribute("aria-expanded", "true");
  await expect(message.getByText("Tool call", { exact: true })).toBeVisible();
  await expect(message.getByText("Agent action recorded", { exact: true })).toBeVisible();
  await expect(message.getByRole("link")).toHaveAttribute(
    "href",
    `/office/agents/${agentId}/runs/${runId}`,
  );
});

test("project access and role permissions share an explicit save", async ({
  testPage,
  officeSeed,
  officeApi,
  backend,
}) => {
  const agent = await officeApi.createAgent(officeSeed.workspaceId, {
    name: "Project reviewer",
    role: "worker",
  });
  const projectResponse = await testPage.request.post(
    backend.baseUrl + "/api/v1/office/workspaces/" + officeSeed.workspaceId + "/projects",
    { data: { name: "Chat coordination project" } },
  );
  expect(projectResponse.ok()).toBe(true);
  await testPage.goto(
    "/office/agents/" + agent.id + "/permissions?workspaceId=" + officeSeed.workspaceId,
  );
  const allow = testPage.getByRole("switch", { name: "Chat coordination project", exact: true });
  const save = testPage.getByRole("button", { name: "Save Permissions", exact: true });
  const assign = testPage.getByRole("switch", { name: "Assign tasks", exact: true });
  await expect(allow).toBeEnabled();
  await expect(allow).not.toBeChecked();
  const initiallyAssigned = await assign.isChecked();

  await allow.click();
  await expect(save).toBeVisible();
  await allow.click();
  await expect(save).toBeHidden();
  await allow.click();
  await testPage.reload();
  await expect(allow).toBeEnabled();
  await expect(allow).not.toBeChecked();

  await assign.click();
  await allow.click();
  await testPage.route(
    "**/chat/project-access/*",
    (route) => route.fulfill({ status: 503, json: { error: "Could not save project access" } }),
    { times: 1 },
  );
  await save.click();
  await expect(testPage.getByText("Could not save project access", { exact: true })).toBeVisible();
  await expect(allow).toBeChecked();
  await save.click();
  await expect(save).toBeHidden();
  await testPage.reload();
  await expect(allow).toBeChecked();
  await expect(assign).toBeChecked({ checked: !initiallyAssigned });

  await allow.click();
  await save.click();
  await expect(save).toBeHidden();
  await testPage.reload();
  await expect(allow).toBeEnabled();
  await expect(allow).not.toBeChecked();
  await expect(assign).toBeChecked({ checked: !initiallyAssigned });
});
