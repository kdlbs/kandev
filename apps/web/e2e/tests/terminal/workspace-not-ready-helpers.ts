import { type Page } from "@playwright/test";
import { test, expect } from "../../fixtures/test-base";
import { SessionPage } from "../../pages/session-page";
import { dwell } from "../../helpers/causal-waits";
import { switchToTerminalPanel, waitForShellReady } from "./mobile-terminal-helpers";

const STARTING_LABEL = "Starting workspace…";

async function setDocumentVisibility(page: Page, state: "visible" | "hidden"): Promise<void> {
  await page.evaluate((next) => {
    Object.defineProperty(document, "visibilityState", { configurable: true, get: () => next });
    Object.defineProperty(document, "hidden", { configurable: true, get: () => next === "hidden" });
    document.dispatchEvent(new Event("visibilitychange"));
  }, state);
}

type LabelWindow = Window & { __startingLabelGaps?: string[] };

/** Records every DOM change that leaves the visible terminal without the label. */
async function recordStartingLabelGaps(page: Page): Promise<void> {
  await page.evaluate((label) => {
    const gaps: string[] = [];
    (window as LabelWindow).__startingLabelGaps = gaps;
    const check = () => {
      const panel = Array.from(document.querySelectorAll('[data-testid="terminal-panel"]')).find(
        (element) => element.getClientRects().length > 0,
      );
      const text = panel?.querySelector('[data-testid="passthrough-loading"]')?.textContent;
      if (!text?.includes(label)) gaps.push(text ?? "no overlay");
    };
    new MutationObserver(check).observe(document.body, {
      childList: true,
      subtree: true,
      characterData: true,
    });
  }, STARTING_LABEL);
}

const readStartingLabelGaps = (page: Page) =>
  page.evaluate(() => (window as LabelWindow).__startingLabelGaps);

export function registerWorkspaceNotReadyTerminalTest(mobile: boolean) {
  // @covers AC-TASKS-TERMINAL-TARGET-004.3
  // @covers AC-TASKS-TERMINAL-TARGET-004.4
  // @covers AC-TASKS-TERMINAL-TARGET-004.5
  test("a terminal waits for its workspace and connects when it is ready", async ({
    testPage,
    apiClient,
    seedData,
    prCapture,
  }) => {
    let workspaceReady = false;
    let attempts = 0;
    await testPage.routeWebSocket(/\/terminal\/environment\//, (socket) => {
      attempts += 1;
      if (workspaceReady) socket.connectToServer();
      else void socket.close({ code: 1013, reason: "workspace_not_ready" });
    });
    const task = await apiClient.createTaskWithAgent(
      seedData.workspaceId,
      "Terminal before workspace",
      seedData.agentProfileId,
      {
        description: "/e2e:simple-message",
        workflow_id: seedData.workflowId,
        workflow_step_id: seedData.startStepId,
        repository_ids: [seedData.repositoryId],
      },
    );
    await testPage.goto(`/t/${task.id}`);
    const session = new SessionPage(testPage);
    await session.waitForLoad();
    await session.waitForChatIdle();
    if (mobile) await switchToTerminalPanel(testPage);

    const panel = testPage.locator('[data-testid="terminal-panel"]:visible');
    await expect(panel).toHaveCount(1);
    const overlay = panel.getByTestId("passthrough-loading");
    await expect(overlay).toHaveText(STARTING_LABEL);
    await recordStartingLabelGaps(testPage);
    const firstAttempts = attempts;
    await expect
      .poll(() => attempts, { timeout: 10_000 })
      .toBeGreaterThanOrEqual(firstAttempts + 3);
    expect(await readStartingLabelGaps(testPage)).toEqual([]);
    await prCapture.screenshot(
      mobile ? "mobile-workspace-starting" : "desktop-workspace-starting",
      {
        caption: "A terminal whose workspace is not ready shows a stable starting label.",
      },
    );

    await setDocumentVisibility(testPage, "hidden");
    const hiddenAttempts = attempts;
    await dwell(
      testPage,
      6_000,
      "negative-assertion",
      "a hidden terminal must not reconnect within three times the two-second retry cap",
    );
    expect(attempts).toBe(hiddenAttempts);
    expect(await readStartingLabelGaps(testPage)).toEqual([]);

    workspaceReady = true;
    await setDocumentVisibility(testPage, "visible");
    if (mobile) await waitForShellReady(testPage);
    await expect(overlay).toBeHidden();
    await session.typeInTerminal("echo workspace-$((40 + 2))-ready");
    await session.expectTerminalHasText("workspace-42-ready");
    expect(attempts).toBe(hiddenAttempts + 1);
    await prCapture.screenshot(
      mobile ? "mobile-workspace-connected" : "desktop-workspace-connected",
      { caption: "The terminal connects by itself when the workspace is ready." },
    );
  });
}
