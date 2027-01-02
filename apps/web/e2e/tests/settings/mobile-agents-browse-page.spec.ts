import { test, expect } from "../../fixtures/test-base";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";
import type { ListAvailableAgentsResponse } from "../../../lib/types/http";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { installOpenCodeReinstallFixture } from "./agents-opencode-reinstall-helpers";

// Same interception as the desktop spec: the default mock-agent is discovered
// as already available, so the catalog would show its "everything installed"
// state. Seed one unavailable agent with an install script so an install card
// renders.
const AVAILABLE_AGENTS = {
  agents: [
    {
      name: "codex",
      display_name: "OpenAI Codex CLI",
      install_script: "npm install -g @openai/codex",
      supports_mcp: false,
      mcp_config_path: null,
      installation_paths: [],
      available: false,
      matched_path: null,
      capabilities: {
        supports_session_resume: false,
        supports_shell: false,
        supports_workspace_only: false,
      },
      model_config: {
        default_model: "",
        available_models: [],
        available_modes: [],
        current_mode_id: "",
        supports_dynamic_models: false,
        status: "not_installed",
        error: "",
      },
      permission_settings: {},
      updated_at: "2026-08-12T00:00:00Z",
    },
  ],
  tools: [],
  total: 1,
} satisfies ListAvailableAgentsResponse;

test.describe("Agents browse page on mobile", () => {
  test("retries managed OpenCode installation from Settings", async ({ testPage }) => {
    // @covers AC-AGENTS-OPENCODE-V2-001.14
    const fixture = await installOpenCodeReinstallFixture(testPage, { failFirstAttempt: true });
    const ws = watchWs(testPage);
    const subscription = ws.waitForResponse("user.subscribe");
    await testPage.goto("/settings/agents");
    await subscription;

    const card = testPage.getByTestId("agent-group-opencode-acp");
    await expect(card).toBeVisible({ timeout: 15_000 });
    await expect(card.getByText("Not installed", { exact: true })).toBeVisible();
    const reinstall = card.getByTestId("reinstall-opencode-acp");
    await expect(reinstall).toBeVisible();
    expect((await reinstall.boundingBox())?.height).toBeGreaterThanOrEqual(44);
    await reinstall.tap();

    await expect(testPage).toHaveURL(/\/settings\/agents\/browse\?agent=opencode-acp$/);
    const installCards = testPage.locator('[data-testid^="install-card-"]');
    await expect(installCards.first()).toHaveAttribute("data-testid", "install-card-opencode-acp");
    const firstInstallResponse = waitForHttp(
      testPage,
      "POST",
      /\/api\/v1\/agent-install\/opencode-acp$/,
    );
    await testPage.getByTestId("install-button-opencode-acp").tap();
    expect((await firstInstallResponse).ok()).toBe(true);
    await expect(testPage.getByTestId("install-error-opencode-acp")).toHaveText(
      "Temporary registry failure",
    );
    await expect(testPage.getByTestId("install-button-opencode-acp")).toHaveText("Retry");
    const retryResponse = waitForHttp(testPage, "POST", /\/api\/v1\/agent-install\/opencode-acp$/);
    await testPage.getByTestId("install-button-opencode-acp").tap();
    expect((await retryResponse).ok()).toBe(true);
    await expect.poll(fixture.installRequests).toBe(2);
    await expect(testPage.getByTestId("install-card-opencode-acp")).toHaveCount(0);

    await testPage.goBack();
    await expect(card).toBeVisible();
    const expandedAgain = card.getByTestId("collapse-agent-opencode-acp");
    if ((await expandedAgain.getAttribute("aria-expanded")) === "false")
      await expandedAgain.click();
    await expect(card.getByText("Saved OpenCode profile", { exact: true })).toBeVisible();
    await expect(card.getByText("Not installed", { exact: true })).toHaveCount(0);
    await expect(card.getByTestId("reinstall-opencode-acp")).toHaveCount(0);
    const reloadedSettings = Promise.all([
      ws.waitForResponse("user.subscribe"),
      waitForHttp(testPage, "GET", /\/api\/v1\/agents\/discovery$/),
      waitForHttp(testPage, "GET", /\/api\/v1\/agents\/available$/),
      waitForHttp(testPage, "GET", /\/api\/v1\/agent-update\/status$/),
    ]);
    await testPage.reload();
    const [, discoveryResponse, availableResponse, runtimeStatusResponse] = await reloadedSettings;
    expect([discoveryResponse.ok(), availableResponse.ok(), runtimeStatusResponse.ok()]).toEqual([
      true,
      true,
      true,
    ]);
    expect(fixture.profileMutationRequests()).toBe(0);
    await expect(card).toBeVisible();
    const expandedAfterReload = card.getByTestId("collapse-agent-opencode-acp");
    if ((await expandedAfterReload.getAttribute("aria-expanded")) === "false") {
      await expandedAfterReload.click();
    }
    await expect(card.getByText("Saved OpenCode profile", { exact: true })).toBeVisible();
    await expect(card.getByText("Not installed", { exact: true })).toHaveCount(0);
    await expect(card.getByTestId("reinstall-opencode-acp")).toHaveCount(0);
    await assertNoDocumentHorizontalOverflow(testPage, "OpenCode reinstall recovery");
  });

  test("renders statically without a collapsible toggle or horizontal overflow", async ({
    testPage,
  }) => {
    await testPage.route("**/api/v1/agents/available**", (route) =>
      route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify(AVAILABLE_AGENTS),
      }),
    );
    // Keep the catalog fixture consistent when the host broadcasts a probe result.
    const payload = { agents: AVAILABLE_AGENTS.agents, tools: AVAILABLE_AGENTS.tools };
    await testPage.routeWebSocket(/\/ws$/, (socket) => {
      const server = socket.connectToServer();
      server.onMessage((message) => {
        if (typeof message !== "string") {
          socket.send(message);
          return;
        }
        const frames = message.split("\n").map((frame) => {
          if (!frame.includes('"agent.available.updated"')) return frame;
          const event = JSON.parse(frame) as { type: string; action: string };
          return event.type === "notification" && event.action === "agent.available.updated"
            ? JSON.stringify({ ...event, payload })
            : frame;
        });
        socket.send(frames.join("\n"));
      });
    });

    await testPage.goto("/settings/agents/browse");

    const heading = testPage.getByRole("heading", { name: "Browse available agents" });
    await expect(heading).toBeVisible({ timeout: 15_000 });
    await expect(testPage.getByTestId("install-card-codex")).toBeVisible({ timeout: 15_000 });

    // Same static-page contract as the desktop spec: the heading is not a
    // button and the settings content region carries no collapse semantics.
    await expect(testPage.getByRole("button", { name: "Browse available agents" })).toHaveCount(0);
    expect(await heading.evaluate((el) => el.closest("button") === null)).toBe(true);

    const collapseSemantics = await testPage.evaluate(() => {
      const content = document.querySelector('[data-testid="settings-scroll-container"]');
      if (!content) return ["<missing settings-scroll-container>"];
      return [...content.querySelectorAll("[aria-expanded], [aria-controls], [data-state]")]
        .filter(
          (el) =>
            !el.closest('[data-testid="install-script-disclosure"]') &&
            (el.hasAttribute("aria-expanded") ||
              el.hasAttribute("aria-controls") ||
              el.getAttribute("data-state") === "open" ||
              el.getAttribute("data-state") === "closed"),
        )
        .map(
          (el) =>
            `${el.tagName.toLowerCase()}[data-testid="${el.getAttribute("data-testid") ?? ""}"]`,
        );
    });
    expect(collapseSemantics).toEqual([]);

    await assertNoDocumentHorizontalOverflow(testPage, "static browse page");
  });
});
