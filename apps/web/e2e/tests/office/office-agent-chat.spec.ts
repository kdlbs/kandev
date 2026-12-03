import { test, expect } from "../../fixtures/office-fixture";

test("open the agent chat, receive a real mock reply and reopen it", async ({
  testPage,
  officeSeed,
  backend,
  officeApi,
}) => {
  test.setTimeout(150_000);
  const api = `${backend.baseUrl}/api/v1/office/workspaces/${officeSeed.workspaceId}/agents/${officeSeed.agentId}/chat`;
  const project = await testPage.request.post(
    backend.baseUrl + "/api/v1/office/workspaces/" + officeSeed.workspaceId + "/projects",
    { data: { name: "Chat project", executor_config: JSON.stringify({ type: "local_pc" }) } },
  );
  expect(project.ok()).toBe(true);
  await officeApi.updateAgent(officeSeed.agentId, { executor_preference: "{}" });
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
  await testPage.getByRole("button", { name: "Send", exact: true }).click();
  await expect(testPage.getByRole("alert")).toContainText("Could not save message");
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
  await testPage.goto("/office/tasks");
  await expect(icon).toHaveAccessibleDescription(/New messages/, { timeout: 90000 });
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
  await officeApi.updateAgentStatus(officeSeed.agentId, "paused");
  await expect(composer).toHaveValue("");
  const second = {
    submission_id: "2aba504d-04b4-4346-bd5a-8d37e3c413f8",
    body: "What comes next?",
  };
  const held = await testPage.request.post(api, { data: second });
  expect(held.status()).toBe(409);
  expect((await held.json()).error).toContain("paused");
  await officeApi.updateAgentStatus(officeSeed.agentId, "idle");
  const retry = await testPage.request.post(api, { data: second });
  expect(retry.ok()).toBe(true);
  const repeated = await testPage.request.post(api, { data: second });
  expect(await repeated.json()).toEqual(await retry.json());
  await testPage.reload();
  await expect(sent.getByText(second.body, { exact: true })).toHaveCount(1);
  await expect(reply).toHaveCount(2, { timeout: 90_000 });
});

test("expand the latest activity for this chat message", async ({ testPage, officeSeed }) => {
  const { agentId, workspaceId } = officeSeed;
  const runId = "92ee4b74-ab17-4137-b14d-e559d052b638";
  const at = new Date().toISOString();
  await testPage.route(
    `**/api/v1/office/workspaces/${workspaceId}/agents/${agentId}/chat`,
    (route) =>
      route.fulfill({
        json: {
          messages: [{ id: "m", author_type: "user", body: "Check the build", created_at: at }],
          delivery: {
            m: { status: "running", run_id: runId, activity: { kind: "tool_call", at } },
          },
        },
      }),
  );
  await testPage.route(`**/api/v1/office/agents/${agentId}/runs/${runId}`, (route) =>
    route.fulfill({
      json: {
        id: runId,
        status: "claimed",
        events: [{ seq: 1, created_at: at, event_type: "runtime.action" }],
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
