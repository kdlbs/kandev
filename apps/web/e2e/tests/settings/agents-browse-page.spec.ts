import { test, expect } from "../../fixtures/test-base";
import type { ListAvailableAgentsResponse } from "../../../lib/types/http";
import { serializeInlineScriptJSON } from "../../helpers/inline-script-json";
import { waitForHttp, watchWs } from "../../helpers/causal-waits";
import { installOpenCodeReinstallFixture } from "./agents-opencode-reinstall-helpers";

// The default mock-agent is discovered as already available (it has an
// InstallScript, but the catalog filters on !available && install_script), so
// the catalog would show its "everything installed" state with no install
// cards. Seed one unavailable agent in the Go-injected boot payload before the
// SPA mounts, and keep any later catalog refresh on that same fixture.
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

test.describe("Agents browse page", () => {
  test("reinstalls managed OpenCode from its configured card", async ({ testPage }) => {
    // @covers AC-AGENTS-OPENCODE-V2-001.14
    const fixture = await installOpenCodeReinstallFixture(testPage);
    const ws = watchWs(testPage);
    const subscription = ws.waitForResponse("user.subscribe");
    await testPage.goto("/settings/agents");
    await subscription;

    const card = testPage.getByTestId("agent-group-opencode-acp");
    await expect(card).toBeVisible({ timeout: 15_000 });
    const expand = card.getByTestId("collapse-agent-opencode-acp");
    if ((await expand.getAttribute("aria-expanded")) === "false") await expand.click();
    await expect(card.getByText("Saved OpenCode profile", { exact: true })).toBeVisible();
    await expect(card.getByText("Not installed", { exact: true })).toBeVisible();
    const reinstall = card.getByTestId("reinstall-opencode-acp");
    await expect(reinstall).toBeVisible();
    await expect(reinstall).toHaveAttribute("href", "/settings/agents/browse?agent=opencode-acp");

    await reinstall.click();
    await expect(testPage).toHaveURL(/\/settings\/agents\/browse\?agent=opencode-acp$/);
    const installCards = testPage.locator('[data-testid^="install-card-"]');
    await expect(installCards.first()).toHaveAttribute("data-testid", "install-card-opencode-acp");
    const installResponse = waitForHttp(
      testPage,
      "POST",
      /\/api\/v1\/agent-install\/opencode-acp$/,
    );
    await testPage.getByTestId("install-button-opencode-acp").click();
    expect((await installResponse).ok()).toBe(true);
    await expect.poll(fixture.installRequests).toBe(1);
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
  });

  test("does not offer Reinstall for a native-only OpenCode runtime", async ({ testPage }) => {
    // @covers AC-AGENTS-OPENCODE-V2-001.14
    await installOpenCodeReinstallFixture(testPage, { runtimeSource: "native" });
    await testPage.goto("/settings/agents");

    const card = testPage.getByTestId("agent-group-opencode-acp");
    await expect(card).toBeVisible({ timeout: 15_000 });
    const expand = card.getByTestId("collapse-agent-opencode-acp");
    if ((await expand.getAttribute("aria-expanded")) === "false") await expand.click();
    await expect(card.getByText("Saved OpenCode profile", { exact: true })).toBeVisible();
    await expect(card.getByTestId("reinstall-opencode-acp")).toHaveCount(0);
  });

  test("renders the heading and install cards statically, without a collapsible toggle", async ({
    testPage,
  }) => {
    const bootPayloadAssignment = "window.__KANDEV_BOOT_PAYLOAD__=";
    let bootStateSeeded = false;
    await testPage.route("**/settings/agents/browse**", async (route) => {
      const response = await route.fetch();
      const html = await response.text();
      const payloadStart = html.indexOf(bootPayloadAssignment);
      if (payloadStart < 0) throw new Error("Settings shell has no boot payload");
      const jsonStart = payloadStart + bootPayloadAssignment.length;
      const scriptEnd = html.indexOf(";</script>", jsonStart);
      if (scriptEnd < 0) throw new Error("Settings shell boot payload is incomplete");
      const payload = JSON.parse(html.slice(jsonStart, scriptEnd)) as {
        initialState?: Record<string, unknown>;
      };
      const seededPayload = {
        ...payload,
        initialState: {
          ...payload.initialState,
          availableAgents: {
            items: AVAILABLE_AGENTS.agents,
            tools: [],
            loading: false,
            loaded: true,
          },
        },
      };
      await route.fulfill({
        response,
        body: `${html.slice(0, jsonStart)}${serializeInlineScriptJSON(seededPayload)}${html.slice(scriptEnd)}`,
      });
      bootStateSeeded = true;
    });
    await testPage.route("**/api/v1/agents/available**", async (route) => {
      await route.fulfill({
        contentType: "application/json",
        body: JSON.stringify(AVAILABLE_AGENTS),
      });
    });
    await testPage.goto("/settings/agents/browse");
    expect(bootStateSeeded).toBe(true);

    const heading = testPage.getByRole("heading", { name: "Browse available agents" });
    await expect(heading).toBeVisible({ timeout: 15_000 });

    await expect(testPage.getByTestId("install-card-codex")).toBeVisible({ timeout: 15_000 });

    // PR #2544 wrapped the section in a collapsible whose heading row was a
    // toggle button. Reverted, the heading must be a plain heading: no button
    // with the heading's accessible name and no button ancestor. Assert the
    // semantic shape rather than the old implementation's test ID, so any
    // future collapsible reintroduction fails even with different test IDs.
    await expect(testPage.getByRole("button", { name: "Browse available agents" })).toHaveCount(0);
    expect(await heading.evaluate((el) => el.closest("button") === null)).toBe(true);

    // A role-less clickable wrapper (e.g. <div onClick>) would not surface as
    // a button; clicking the heading must not hide the install cards.
    await heading.click();
    await expect(testPage.getByTestId("install-card-codex")).toBeVisible({ timeout: 15_000 });

    // A separately-triggered collapsible (e.g. a toggle button elsewhere in
    // the content) would not be caught by the heading assertions. The page
    // content must carry no collapse semantics: interactive toggles
    // (aria-expanded/aria-controls) or Radix collapse states (data-state
    // open/closed). Other data-state values (e.g. a future streaming status)
    // are not collapse behavior and must not fail the scan. Scoped to the
    // settings content region so the sidebar and topbar chrome (which use
    // Radix data-state/aria-expanded legitimately) do not false-positive.
    const showScript = testPage.getByRole("button", { name: "Show script", exact: true });
    await expect(showScript).toHaveCount(1);
    await showScript.click();
    await expect(testPage.getByText("npm install -g @openai/codex", { exact: true })).toBeVisible();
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

    // Compatibility guard: the exact test ID PR #2544 introduced is gone too.
    await expect(testPage.getByTestId("available-to-install-trigger")).toHaveCount(0);
  });

  test("renders the saved fallback summary after the model badge", async ({
    testPage,
    apiClient,
    seedData,
  }) => {
    const { agents } = await apiClient.listAgents();
    const agent = agents.find((candidate) =>
      candidate.profiles.some((profile) => profile.id === seedData.agentProfileId),
    );
    const seedProfile = agent?.profiles.find((profile) => profile.id === seedData.agentProfileId);
    if (!agent || !seedProfile) {
      throw new Error("The E2E fixture must provide a configured agent profile");
    }

    const fallbackModel = "saved-explicit-model";
    const profileName = "Desktop fallback summary";
    let profileId: string | undefined;

    try {
      await testPage.goto("/settings/agents");
      const seededRow = testPage
        .getByTestId("agent-profile-row")
        .filter({ hasText: seedProfile.name });
      await expect(seededRow).toBeVisible({ timeout: 15_000 });

      const profile = await apiClient.createAgentProfile(agent.id, profileName, {
        model: seedProfile.model,
        fallback_model: fallbackModel,
      });
      profileId = profile.id;
      await testPage.reload();

      const row = testPage.getByTestId("agent-profile-row").filter({ hasText: profile.name });
      await expect(row).toBeVisible({ timeout: 15_000 });
      await expect(row.getByTestId("agent-profile-summary")).toHaveText(
        `${profile.model}, fallback: ${fallbackModel}`,
      );
    } finally {
      if (profileId) {
        await apiClient.deleteAgentProfile(profileId, true);
      }
    }
  });
});
