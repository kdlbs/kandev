import { expect, test } from "../../fixtures/test-base";
import { watchWs } from "../../helpers/causal-waits";
import {
  mockCodexLogin,
  allowAgentSetupGatewayAccess,
  completeAgentSetupInstallTransition,
  installAgentSetupInstallTransitionRoutes,
  installHostSetupReadinessRoutes,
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
      const status = agent.getByTestId("host-setup-status-claude-acp");
      const signIn = agent.getByTestId("host-setup-sign-in-claude-acp");
      await expect(status).toContainText("Sign-in needed on Kandev server");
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
      await expect(status).toContainText("Ready on Kandev server", { timeout: 10_000 });
      const check = agent.getByTestId("host-setup-check-claude-acp");
      await expect(check).toBeVisible();
      await expect(check).toBeFocused();
      if (prCapture.capturing) {
        await prCapture.screenshot("desktop-agent-setup-ready", {
          caption: "Agent row confirms Ready on Kandev server and keeps a Check sign-in action",
        });
      }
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

  test("keeps the first-run install row through the readiness broadcast", async ({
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

      const dialog = testPage.getByRole("dialog");
      await expect(dialog.getByRole("heading", { name: "AI Agents" })).toBeVisible();
      const card = dialog.getByTestId("install-card-claude-acp");
      await expect(card).toBeVisible();
      const install = card.getByTestId("install-button-claude-acp");
      const bounds = await install.boundingBox();
      expect(bounds?.height).toBe(28);
      expect(bounds?.width).toBeLessThan((await card.boundingBox())!.width / 2);
      await prCapture.screenshot("desktop-first-run-install");
      await completeAgentSetupInstallTransition(testPage, ws, transition, () => install.click());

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
});

test("connects Codex without a terminal and verifies automatically", async ({
  testPage,
  backend,
  prCapture,
}) => {
  await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
  try {
    await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
    const flow = await mockCodexLogin(testPage);
    await testPage.context().route("https://auth.openai.com/**", (route) => route.abort());
    await testPage.goto("/settings/agents");
    const agent = testPage.getByTestId("agent-group-codex-acp");
    await agent.getByRole("button", { name: "Sign in with ChatGPT" }).press("Enter");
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
    await expect(agent.getByTestId("host-setup-status-codex-acp")).toContainText(
      "Ready on Kandev server",
      { timeout: 10000 },
    );
    await expect(testPage.getByRole("dialog")).toHaveCount(0);
    await expect(agent.getByTestId("host-setup-check-codex-acp")).toBeFocused();
  } finally {
    await backend.restart();
  }
});
