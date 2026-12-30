import { expect, test } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import {
  mockCodexLogin,
  allowAgentSetupGatewayAccess,
  completeAgentSetupInstallTransition,
  installAgentSetupInstallTransitionRoutes,
  installHostSetupReadinessRoutes,
  restartWithMockClaudeCLI,
} from "./agent-setup-readiness-helpers";

const MOBILE_WIDTH = 390;

test.describe("agent setup readiness on mobile", () => {
  test("keeps sign-in readable and returns to a touch-safe ready row", async ({
    testPage,
    backend,
    prCapture,
  }) => {
    await testPage.setViewportSize({ width: MOBILE_WIDTH, height: 844 });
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
      await expect(signIn).toBeVisible();
      const signInBounds = await signIn.boundingBox();
      expect(signInBounds).not.toBeNull();
      expect(signInBounds!.height).toBeGreaterThanOrEqual(44);
      if (prCapture.capturing) {
        await agent.scrollIntoViewIfNeeded();
        await prCapture.screenshot("mobile-agent-setup-row", {
          caption: "Phone Agent Settings shows sign-in needed with a touch-safe Sign in action",
        });
      }

      await signIn.tap();
      const dialog = testPage.getByRole("dialog");
      await expect(dialog.getByTestId("agent-login-command")).toContainText("cat");
      if (prCapture.capturing) await prCapture.screenshot("mobile-agent-login-quick");
      await assertNoDocumentHorizontalOverflow(testPage, "agent login on mobile");

      const done = dialog.getByTestId("agent-login-done");
      const doneBounds = await done.boundingBox();
      expect(doneBounds).not.toBeNull();
      expect(doneBounds!.height).toBeGreaterThanOrEqual(44);
      const probeResponse = waitForHttp(
        testPage,
        "POST",
        /\/api\/v1\/agent-capabilities\/claude-acp\/probe$/,
      );
      await done.tap();
      await expect(dialog).toHaveCount(0);
      expect((await probeResponse).ok()).toBe(true);
      await expect(agent).toHaveAttribute("data-readiness-group", "ready", { timeout: 10_000 });
      await expect(agent.getByTestId("collapse-agent-claude-acp")).toBeVisible();
      await assertNoDocumentHorizontalOverflow(testPage, "ready agent setup on mobile");
      if (prCapture.capturing) {
        await agent.scrollIntoViewIfNeeded();
        await prCapture.screenshot("mobile-agent-setup-ready", {
          caption: "Phone Agent Settings confirms Ready on Kandev server after sign-in",
        });
      }
    } finally {
      await backend.restart();
    }
  });

  test("keeps the agent name and controls visible after a failed check on a narrow phone", async ({
    testPage,
    backend,
  }) => {
    await testPage.setViewportSize({ width: 320, height: 844 });
    await backend.restart({ KANDEV_MOCK_PROVIDERS: "claude-acp" });
    try {
      await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
      await installHostSetupReadinessRoutes(testPage);
      await testPage.route("**/api/v1/agent-capabilities/claude-acp/probe", (route) =>
        route.fulfill({ status: 500, contentType: "application/json", body: "{}" }),
      );
      await testPage.goto("/settings/agents");

      const agent = testPage.getByTestId("agent-group-claude-acp");
      await expect(agent).toHaveAttribute("data-readiness-group", "sign-in");
      await agent.getByTestId("agent-menu-trigger-claude-acp").tap();
      await testPage.getByTestId("agent-check-sign-in-claude-acp").tap();

      const checkAgain = agent.getByTestId("host-setup-check-claude-acp");
      await expect(checkAgain).toBeInViewport({ ratio: 1 });
      await expect(agent).toHaveAttribute("data-readiness-group", "sign-in");
      const name = agent.getByRole("heading", { level: 4 });
      expect(await name.evaluate((el) => el.scrollWidth <= el.clientWidth)).toBe(true);
      await expect(agent.getByTestId("collapse-agent-claude-acp")).toBeInViewport({ ratio: 1 });
      const nameBox = await name.boundingBox();
      const checkBox = await checkAgain.boundingBox();
      expect(checkBox!.y).toBeGreaterThanOrEqual(nameBox!.y + nameBox!.height);
      await assertNoDocumentHorizontalOverflow(testPage, "failed check on a narrow phone");
    } finally {
      await backend.restart();
    }
  });

  test("keeps the Settings install row through readiness on mobile", async ({
    testPage,
    backend,
  }) => {
    await testPage.setViewportSize({ width: MOBILE_WIDTH, height: 844 });
    await restartWithMockClaudeCLI(backend);
    try {
      const transition = await installAgentSetupInstallTransitionRoutes(testPage);
      await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
      const ws = watchWs(testPage);
      const userSubscribed = ws.waitForResponse("user.subscribe");
      await testPage.goto("/settings/agents/browse");
      await userSubscribed;

      const card = testPage.getByTestId("install-card-claude-acp");
      const install = card.getByTestId("install-button-claude-acp");
      await expect(card).toBeVisible();
      expect((await install.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await completeAgentSetupInstallTransition(testPage, ws, transition, () => install.tap());
      const signIn = card.getByTestId("host-setup-sign-in-claude-acp");
      await expect(card).toHaveCount(1);
      await expect(card.getByTestId("host-setup-status-claude-acp")).toContainText(
        "Sign-in needed on Kandev server",
      );
      await expect(signIn).toBeVisible();
      expect((await signIn.boundingBox())!.height).toBeGreaterThanOrEqual(44);
      await expect(install).toHaveCount(0);
      await assertNoDocumentHorizontalOverflow(testPage, "agent setup install catalog on mobile");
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
  await testPage.setViewportSize({ width: 320, height: 680 });
  await backend.restart({ KANDEV_MOCK_PROVIDERS: "codex-acp" });
  try {
    await allowAgentSetupGatewayAccess(testPage, backend.frontendUrl);
    const flow = await mockCodexLogin(testPage, backend.frontendUrl);
    await testPage.context().route("https://auth.openai.com/**", (route) => route.abort());
    await testPage.goto("/settings/agents");
    const agent = testPage.getByTestId("agent-group-codex-acp");
    await agent.getByRole("button", { name: /^Sign in: / }).click();
    await expect(testPage.getByText("TEST-CODE")).toBeVisible();
    await expect(testPage.getByTestId("agent-login-command")).toHaveCount(0);
    await expect(testPage.getByText("Kandev update available", { exact: true }).first()).toBeHidden(
      { timeout: 10000 },
    );
    await prCapture.screenshot("codex-device");
    await assertNoDocumentHorizontalOverflow(testPage, "Codex device authorization");

    const sheet = testPage.getByRole("dialog");
    for (const button of await sheet.getByRole("button").all()) {
      expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44);
    }
    await testPage.setViewportSize({ width: 390, height: 844 });
    await assertNoDocumentHorizontalOverflow(testPage, "Codex device authorization on phone");
    flow.approve();
    await expect(agent).toHaveAttribute("data-readiness-group", "ready", { timeout: 10000 });
    await expect(testPage.getByRole("dialog")).toHaveCount(0);
  } finally {
    await backend.restart();
  }
});
