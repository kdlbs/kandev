import { expect, test } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import {
  mockCodexLogin,
  allowAgentSetupGatewayAccess,
  completeAgentSetupInstallTransition,
  installAgentSetupInstallTransitionRoutes,
  installHostSetupReadinessRoutes,
  pushReadyAvailableAgents,
  restartWithMockClaudeCLI,
} from "./agent-setup-readiness-helpers";

test.describe("agent setup readiness on desktop", () => {
  test("returns from sign-in to the same row and checks readiness", async ({
    testPage,
    backend,
    prCapture,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    try {
      await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
      await installHostSetupReadinessRoutes(testPage);
      await testPage.goto("/settings/agents");

      const agent = testPage.getByTestId("agent-group-claude-acp");
      const signIn = agent.getByTestId("host-setup-sign-in-claude-acp");
      await expect(
        testPage.getByRole("heading", { name: "Sign in to use", exact: true }),
      ).toBeVisible();
      await expect(signIn).toHaveAccessibleName(/^Sign in: /);
      await expect(signIn).toBeVisible();
      if (prCapture.capturing) {
        await prCapture.screenshot("desktop-agent-setup-row", {
          caption:
            "Agent Settings row shows sign-in needed on the Kandev server with a Sign in action",
        });
      }

      await signIn.click();
      const dialog = testPage.getByRole("dialog");
      await expect(dialog.getByTestId("agent-login-command")).toContainText("cat");
      if (prCapture.capturing) await prCapture.screenshot("desktop-agent-login-quick");

      await dialog.getByTestId("agent-login-done").click();
      await expect(dialog).toHaveCount(0);
      await expect(agent).toHaveAttribute("data-readiness-group", "ready", { timeout: 10_000 });
      await expect(testPage.getByRole("status").filter({ hasText: "ready to use" })).toHaveCount(1);
      await expect(agent.getByTestId("collapse-agent-claude-acp")).toBeFocused();
      if (prCapture.capturing) {
        await prCapture.screenshot("desktop-agent-setup-ready", {
          caption: "Agent row confirms Ready on Kandev server and keeps a Check sign-in action",
        });
      }
    } finally {
      await backend.restart();
    }
  });

  test("keeps an open sign-in dialog when its agent moves to Ready", async ({
    testPage,
    backend,
  }) => {
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    try {
      await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
      const readiness = await installHostSetupReadinessRoutes(testPage);
      await testPage.goto("/settings/agents");

      const agent = testPage.getByTestId("agent-group-claude-acp");
      await agent.getByTestId("host-setup-sign-in-claude-acp").click();
      const dialog = testPage.getByRole("dialog");
      await expect(dialog.getByTestId("agent-login-command")).toContainText("cat");

      // The simulated host state turns ready. Pushing the fresh availability
      // snapshot through the store matches an agent.available.updated broadcast.
      readiness.markReady();
      await pushReadyAvailableAgents(testPage);
      await expect(agent).toHaveAttribute("data-readiness-group", "ready", { timeout: 10_000 });
      await expect(dialog).toBeVisible();
      await expect(dialog.getByTestId("agent-login-command")).toContainText("cat");

      await dialog.getByTestId("agent-login-done").click();
      await expect(dialog).toHaveCount(0);
      await expect(testPage.getByRole("status").filter({ hasText: "ready to use" })).toHaveCount(1);
      await expect(agent.getByTestId("collapse-agent-claude-acp")).toBeFocused();
    } finally {
      await backend.restart();
    }
  });

  test("keeps the initiating install row through the readiness broadcast", async ({
    testPage,
    backend,
  }) => {
    await restartWithMockClaudeCLI(backend);
    try {
      const transition = await installAgentSetupInstallTransitionRoutes(testPage);
      await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
      const ws = watchWs(testPage);
      const userSubscribed = ws.waitForResponse("user.subscribe");
      await testPage.goto("/settings/agents/browse");
      await userSubscribed;
      const card = testPage.getByTestId("install-card-claude-acp");
      await expect(card).toBeVisible();
      await completeAgentSetupInstallTransition(testPage, ws, transition, () =>
        card.getByTestId("install-button-claude-acp").click(),
      );

      await expect(card).toHaveCount(1);
      await expect(card.getByTestId("host-setup-status-claude-acp")).toContainText(
        "Sign-in needed on Kandev server",
      );
      await expect(card.getByTestId("host-setup-sign-in-claude-acp")).toBeVisible();
      await expect(card.getByTestId("install-button-claude-acp")).toHaveCount(0);
    } finally {
      await backend.restart();
    }
  });

  test("moves a first-run install to its sign-in row after the readiness broadcast", async ({
    testPage,
    prCapture,
    backend,
  }) => {
    await restartWithMockClaudeCLI(backend);
    try {
      const transition = await installAgentSetupInstallTransitionRoutes(testPage);
      await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
      const ws = watchWs(testPage);
      const userSubscribed = ws.waitForResponse("user.subscribe");
      await testPage.addInitScript(() => localStorage.removeItem("kandev.onboarding.completed"));
      await testPage.goto("/");
      await userSubscribed;

      const dialog = testPage.getByRole("dialog", { name: "Your agents" });
      await expect(dialog).toBeVisible();
      const installMore = dialog.getByTestId("onboarding-install-more-trigger");
      const card = dialog.getByTestId("install-card-claude-acp");
      if (!(await card.isVisible())) await installMore.click();
      await expect(card).toBeVisible();
      const install = card.getByTestId("install-button-claude-acp");
      const bounds = await install.boundingBox();
      expect(bounds?.height).toBe(28);
      expect(bounds?.width).toBeLessThan((await card.boundingBox())!.width / 2);
      await prCapture.screenshot("desktop-first-run-install");
      await completeAgentSetupInstallTransition(testPage, ws, transition, () => install.click());

      // Once the first check lands, the agent leaves the install section for its sign-in row.
      await expect(card).toHaveCount(0);
      const row = dialog.getByTestId("onboarding-agent-group-claude-acp");
      await expect(row).toHaveAttribute("data-readiness-group", "sign-in");
      await expect(row.getByTestId("host-setup-sign-in-claude-acp")).toBeVisible();
    } finally {
      await backend.restart();
    }
  });
});

test("keeps an unsaved model edit through first-run sign-in", async ({
  testPage,
  backend,
  apiClient,
}) => {
  await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
  let claudeProfileId: string | undefined;
  let originalModel = "mock-fast";
  let mockProfileId: string | undefined;
  try {
    await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
    const readiness = await installHostSetupReadinessRoutes(testPage);
    const { agents } = await apiClient.listAgents();
    const claudeAgent = agents.find((agent) => agent.name === "claude-acp");
    const mockAgent = agents.find((agent) => agent.name === "mock-agent");
    if (!claudeAgent || !mockAgent) throw new Error("Mock agent records are required");
    const mockProfile = mockAgent.profiles?.[0];
    if (!mockProfile) throw new Error("Saved mock profile is required for onboarding");
    mockProfileId = mockProfile.id;
    originalModel = (await apiClient.getAgentProfile(mockProfile.id)).model;
    await apiClient.updateAgentProfile(mockProfile.id, { model: "mock-fast" });
    const claudeProfile = await apiClient.createAgentProfile(claudeAgent.id, "Onboarding sign-in", {
      model: "claude-sonnet",
    });
    claudeProfileId = claudeProfile.id;
    await testPage.route("**/api/v1/agent-models/claude-acp/**", (route) => {
      const body = route.request().postDataJSON() as { model?: string } | null;
      if (route.request().url().endsWith("/probe")) {
        return route.fulfill({
          json: {
            agent_name: "claude-acp",
            status: "ok",
            models: [{ id: "claude-sonnet", name: "Claude Sonnet" }],
            modes: [],
            commands: [],
            current_model_id: "claude-sonnet",
            current_mode_id: "",
            context_revision: "claude-onboarding-rev",
            error: null,
          },
        });
      }
      return route.fulfill({
        json: {
          agent_name: "claude-acp",
          model: body?.model ?? "claude-sonnet",
          status: "ok",
          config_options: [],
          error: null,
          context_revision: "claude-onboarding-rev",
        },
      });
    });
    await testPage.addInitScript(() => localStorage.removeItem("kandev.onboarding.completed"));
    await testPage.goto("/");
    const dialog = testPage.getByRole("dialog", { name: "Your agents" });
    await expect(dialog).toBeVisible({ timeout: 15_000 });

    const mockGroup = dialog.getByTestId("onboarding-agent-group-mock-agent");
    const mockTrigger = mockGroup.getByRole("button", { name: /^Mock / });
    await mockTrigger.click();
    const mockSelector = mockGroup.getByRole("button", {
      name: "Profile start model settings",
    });
    await expect(mockSelector).toBeEnabled();
    await mockSelector.click();
    await testPage.getByRole("option", { name: "Mock Smart", exact: true }).click();
    await expect(mockSelector).toContainText("Mock Smart");

    const claudeGroup = dialog.getByTestId("onboarding-agent-group-claude-acp");
    await expect(claudeGroup).toHaveAttribute("data-readiness-group", "sign-in");
    await expect(claudeGroup.getByTestId("onboarding-agent-setup-fields")).toHaveCount(0);
    await expect(claudeGroup.getByTestId("onboarding-agent-model-field")).toHaveCount(0);
    await expect(claudeGroup.getByTestId("onboarding-agent-chevron")).toHaveCount(0);

    readiness.markReady();
    await claudeGroup.getByTestId("host-setup-sign-in-claude-acp").click();
    const loginDialog = testPage.getByRole("dialog");
    await expect(loginDialog.getByTestId("agent-login-command")).toBeVisible();
    await loginDialog.getByTestId("agent-login-done").click();
    await expect(claudeGroup).toHaveAttribute("data-readiness-group", "ready", { timeout: 10_000 });
    await expect(dialog.getByRole("status").filter({ hasText: "is ready to use." })).toHaveCount(1);
    const claudeTrigger = claudeGroup.getByRole("button").first();
    await expect(claudeTrigger).toBeFocused();

    await claudeTrigger.click();
    await expect(claudeGroup.getByTestId("onboarding-agent-model-field")).toBeVisible();
    await expect(mockGroup.getByTestId("onboarding-agent-model-mock-agent")).toContainText(
      "Mock Smart",
    );

    const save = testPage.waitForRequest(
      (request) =>
        request.method() === "PATCH" && request.url().endsWith(`/agent-profiles/${mockProfile.id}`),
    );
    await dialog.getByRole("button", { name: "Next" }).click();
    expect((await save).postDataJSON()).toEqual({ model: "mock-smart" });
    await expect(testPage.getByRole("heading", { name: "Executors" })).toBeVisible();
    expect((await apiClient.getAgentProfile(mockProfile.id)).model).toBe("mock-smart");
  } finally {
    if (mockProfileId) {
      await apiClient
        .updateAgentProfile(mockProfileId, { model: originalModel })
        .catch(() => undefined);
    }
    if (claudeProfileId) {
      await apiClient.deleteAgentProfile(claudeProfileId, true).catch(() => undefined);
    }
    await backend.restart();
  }
});

test("connects Codex without a terminal and verifies automatically", async ({
  testPage,
  backend,
  prCapture,
}) => {
  await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
  try {
    await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
    const flow = await mockCodexLogin(testPage, backend.frontendUrl);
    await testPage.context().route("https://auth.openai.com/**", (route) => route.abort());
    await testPage.goto("/settings/agents");
    const agent = testPage.getByTestId("agent-group-codex-acp");
    await agent.getByRole("button", { name: /^Sign in: / }).press("Enter");
    await expect(testPage.getByText("TEST-CODE")).toBeVisible();
    await expect(testPage.getByTestId("agent-login-command")).toHaveCount(0);
    await expect(testPage.getByText("Kandev update available", { exact: true }).first()).toBeHidden(
      { timeout: 10000 },
    );
    await prCapture.screenshot("codex-device");
    await testPage.getByRole("button", { name: "Use a browser on the server" }).click();
    await expect.poll(flow.cancelled).toBe(true);
    await expect(testPage.getByText("TEST-CODE")).toHaveCount(0);
    await expect(testPage.getByRole("button", { name: "Open ChatGPT" })).toBeVisible();
    await prCapture.screenshot("codex-browser");

    flow.approve();
    await expect(agent).toHaveAttribute("data-readiness-group", "ready", { timeout: 10000 });
    await expect(testPage.getByRole("dialog")).toHaveCount(0);
    await expect(agent.getByTestId("collapse-agent-codex-acp")).toBeFocused();
  } finally {
    await backend.restart();
  }
});
