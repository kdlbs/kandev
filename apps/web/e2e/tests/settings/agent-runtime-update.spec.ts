import {
  chooseKandevRuntimeDefault,
  expectRuntimeVersions,
} from "./agent-runtime-settings-helpers";
import { test, expect } from "../../fixtures/test-base";
import { waitForHttp } from "../../helpers/causal-waits";
import { expectControlHeight } from "../../helpers/control-sizing";
import { settledBoundingBox } from "../../helpers/settled-box";
import { installRuntimeUpdateFixture, updateJob } from "./agent-runtime-update-helpers";

test.describe("managed agent runtime updates", () => {
  // @covers AC-AGENTS-CODEX-SETTINGS-001.1
  test("identifies a managed Codex app-server row as owned by Kandev", async ({ testPage }) => {
    await installRuntimeUpdateFixture(testPage, {
      agentName: "codex-app-server",
      displayName: "Codex app server",
      packageName: "@openai/codex",
      currentVersion: "0.172.0",
      defaultVersion: "0.177.1",
      latestVersion: "0.177.1",
    });
    const statusLoaded = waitForHttp(testPage, "GET", /\/api\/v1\/agent-update\/status$/);
    await testPage.goto("/settings/agents");
    await statusLoaded;
    await testPage.getByTestId("runtime-updates-button").click();
    await expect(
      testPage
        .getByTestId("runtime-manager-row-codex-app-server")
        .getByTestId("runtime-owner-codex-app-server"),
    ).toHaveText("Managed by Kandev");
  });

  test("previews, approves, and streams an update without putting details on the card", async ({
    testPage,
    prCapture,
  }) => {
    const runtime = await installRuntimeUpdateFixture(testPage);
    let documentNavigations = 0;
    testPage.on("framenavigated", (frame) => {
      if (frame === testPage.mainFrame()) documentNavigations += 1;
    });

    await testPage.goto("/settings/agents");
    const navigationsAfterLoad = documentNavigations;
    const trigger = testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`);
    await expect(trigger).toBeVisible();
    await expect(
      testPage.getByTestId(`agent-update-available-dot-${runtime.agentName}`),
    ).toBeVisible();
    await expect(trigger).toHaveAttribute("aria-label", /0\.62\.0.*0\.64\.0/);
    await expect(testPage.getByTestId(`agent-update-control-${runtime.agentName}`)).toHaveCount(0);
    const profileAction = testPage.getByRole("link", { name: "Setup Profile" });
    const [profileActionBox, triggerBox] = await Promise.all([
      profileAction.boundingBox(),
      trigger.boundingBox(),
    ]);
    expect(profileActionBox).not.toBeNull();
    expect(triggerBox).not.toBeNull();
    expect(Math.abs(profileActionBox!.y - triggerBox!.y)).toBeLessThanOrEqual(8);
    // The update trigger leads the row; "Setup Profile" follows it.
    expect(triggerBox!.x).toBeLessThan(profileActionBox!.x);
    expect(profileActionBox!.height).toBe(28);
    expect(triggerBox!.height).toBe(profileActionBox!.height);

    await trigger.click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await expect(dialog).toBeVisible();
    const dialogBox = await settledBoundingBox(dialog);
    expect(dialogBox!.width).toBe(544);
    await expectControlHeight(dialog.getByTestId(`agent-update-version-${runtime.agentName}`), 28);
    const body = dialog.getByTestId(`agent-update-dialog-body-${runtime.agentName}`);
    await expect
      .poll(() => body.evaluate((element) => element.scrollHeight <= element.clientHeight))
      .toBe(true);
    await expectRuntimeVersions(dialog, "0.62.0", "0.63.0");
    await expect(dialog).toHaveAccessibleDescription(/Active sessions keep running/);
    const runtimeDetails = dialog.getByTestId(`agent-update-runtime-details-${runtime.agentName}`);
    const commandDetails = dialog.getByTestId(`agent-update-command-${runtime.agentName}`);
    const runtimeDetailsSummary = runtimeDetails.locator(":scope > summary");
    await expect(runtimeDetailsSummary).toBeVisible();
    await expect(runtimeDetails).not.toHaveAttribute("open");
    await expect(commandDetails.locator("summary")).toBeHidden();
    await expect(commandDetails.locator("pre")).toBeHidden();
    expect(runtime.previewCount()).toBe(1);
    expect(runtime.postCount()).toBe(0);
    await prCapture.screenshot("desktop-update-preview", {
      caption: "Desktop update preview before approval",
    });

    await runtimeDetailsSummary.click();
    await expect(commandDetails.locator("summary")).toBeVisible();
    await expect(commandDetails.locator("pre")).toBeHidden();
    await commandDetails.locator("summary").click();
    await expect(commandDetails.locator("pre")).toBeVisible();

    await testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();
    expect(runtime.postCount()).toBe(1);
    expect(runtime.postTargets()).toEqual(["0.63.0"]);

    await runtime.emitUpdate(updateJob());
    await runtime.emitOutput("Installed @agentclientprotocol/claude-agent-acp@0.63.0\n");
    await expect(dialog.getByTestId(`agent-update-phase-${runtime.agentName}`)).toContainText(
      "Updating runtime",
    );
    await expect(dialog.getByTestId(`agent-update-log-${runtime.agentName}`)).toContainText(
      "Installed @agentclientprotocol/claude-agent-acp@0.63.0",
    );

    await runtime.emitUpdate(
      updateJob({
        status: "succeeded",
        output: "Installed @agentclientprotocol/claude-agent-acp@0.63.0\n",
        finished_at: "2026-07-26T12:01:00.000Z",
      }),
    );
    runtime.setStatusResponse([
      {
        agent_name: runtime.agentName,
        update_mode: "pinned",
        package: "@agentclientprotocol/claude-agent-acp",
        default_version: "0.64.0",
        active_version: "0.63.0",
        effective_version: "0.63.0",
        latest_version: "0.63.0",
        checked_at: "2026-07-26T12:01:00.000Z",
        check_state: "up_to_date",
      },
    ]);
    runtime.setPersistedRuntimeVersion("0.63.0");
    await runtime.emitCatalogue([
      { id: "claude-sonnet-4-6", name: "Claude Sonnet 4.6" },
      { id: "claude-opus-5", name: "Claude Opus 5" },
    ]);

    await expect(testPage.getByText("Claude refreshed", { exact: true })).toBeVisible();
    await expect(
      testPage.getByTestId(`agent-update-available-dot-${runtime.agentName}`),
    ).toHaveCount(0);
    await expect(dialog.getByTestId(`agent-update-result-${runtime.agentName}`)).toContainText(
      "Runtime updated to 0.63.0.",
    );
    expect(documentNavigations).toBe(navigationsAfterLoad);
    await testPage.reload();
    await expect(trigger).toBeVisible();
    await expect(testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`)).toHaveCount(0);
    await expect(testPage.getByTestId(`agent-update-result-${runtime.agentName}`)).toHaveCount(0);
    await trigger.click();
    const refreshedDialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await expectRuntimeVersions(refreshedDialog, "0.63.0", "0.63.0");
    await expect(refreshedDialog.getByText("Up to date", { exact: true })).toBeVisible();
  });

  test("requires a current runtime version before approval", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      previewResponse: {
        agent_name: "claude-acp",
        update_mode: "pinned",
        package: "@agentclientprotocol/claude-agent-acp",
        current_version: "",
        target_version: "0.63.0",
        command: ["npm", "exec"],
        command_string: "npm exec",
      },
    });

    await testPage.goto("/settings/agents");
    const trigger = testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`);
    await trigger.click();

    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await expectRuntimeVersions(dialog, "Unknown", "0.63.0");
    await expect(testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`)).toBeDisabled();
    expect(runtime.postCount()).toBe(0);
  });

  test("keeps the control usable when the latest-version check is unknown", async ({
    testPage,
  }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      statusResponse: [
        {
          agent_name: "claude-acp",
          update_mode: "pinned",
          package: "@agentclientprotocol/claude-agent-acp",
          default_version: "0.64.0",
          active_version: "0.62.0",
          effective_version: "0.62.0",
          check_state: "unknown",
        },
      ],
    });

    await testPage.goto("/settings/agents");
    const trigger = testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`);
    await expect(trigger).toBeVisible();
    await expect(
      testPage.getByTestId(`agent-update-available-dot-${runtime.agentName}`),
    ).toHaveCount(0);
    await expect(trigger).toHaveAttribute("aria-label", /latest version.*unavailable/i);
    await trigger.click();
    await expect(testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`)).toBeVisible();
    expect(runtime.postCount()).toBe(0);
  });

  test("uses a structural request to return to the Kandev default", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage);

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await chooseKandevRuntimeDefault(testPage, runtime.agentName);

    await expectRuntimeVersions(dialog, "0.62.0", "0.64.0");
    await expect(testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`)).toHaveText(
      "Use Kandev default",
    );
    expect(runtime.previewTargets()).toEqual(["", ""]);
    expect(runtime.previewDefaultCount()).toBe(1);
    await testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();
    expect(runtime.postTargets()).toEqual(["__kandev_default__"]);
  });

  test("shows an up-to-date preview and disables approval when versions match", async ({
    testPage,
    prCapture,
  }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      previewResponse: {
        agent_name: "claude-acp",
        update_mode: "pinned",
        package: "@agentclientprotocol/claude-agent-acp",
        current_version: "0.64.0",
        target_version: "0.64.0",
        operation: "up_to_date",
        command: ["npm", "exec"],
        command_string: "npm exec",
      },
    });

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();

    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await expect(
      dialog.getByTestId(`agent-update-version-summary-${runtime.agentName}`).getByText("0.64.0", {
        exact: true,
      }),
    ).toBeVisible();
    await expect(dialog.getByRole("status").filter({ hasText: "Up to date" })).toBeVisible();
    await expect(dialog.getByRole("button", { name: "Done", exact: true })).toBeVisible();
    await expect(testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`)).toHaveCount(0);
    expect(runtime.postCount()).toBe(0);
    await prCapture.screenshot("desktop-update-up-to-date", {
      caption: "Desktop update preview when the managed runtime is up to date",
    });
  });

  test("keeps repair distinct when observed and target versions match", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      previewResponse: {
        agent_name: "claude-acp",
        update_mode: "pinned",
        package: "@agentclientprotocol/claude-agent-acp",
        current_version: "0.64.0",
        target_version: "0.64.0",
        operation: "repair",
        command: ["npm", "exec"],
        command_string: "npm exec",
      },
    });

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();

    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    const summary = dialog.getByTestId(`agent-update-version-summary-${runtime.agentName}`);
    await expect(summary.getByText("0.64.0", { exact: true })).toBeVisible();
    await expect(summary.getByText("Up to date", { exact: true })).toHaveCount(0);
    const confirm = testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`);
    await expect(confirm).toHaveText("Repair runtime");
    await expect(confirm).toBeEnabled();
    await confirm.click();
    await runtime.emitUpdate(
      updateJob({
        status: "succeeded",
        operation: "repair",
        current_version: "0.64.0",
        target_version: "0.64.0",
        finished_at: "2026-07-26T12:01:00.000Z",
      }),
    );
    await expect(dialog.getByTestId(`agent-update-result-${runtime.agentName}`)).toContainText(
      "Runtime updated to 0.64.0.",
    );
  });

  test("selects an older stable version for rollback", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage);

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await testPage.getByTestId(`agent-update-version-${runtime.agentName}`).click();
    await testPage
      .getByTestId(`agent-update-version-browser-${runtime.agentName}`)
      .getByTestId(`agent-update-version-option-${runtime.agentName}-0.61.0`)
      .click();

    await expectRuntimeVersions(dialog, "0.62.0", "0.61.0");
    await expect(testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`)).toHaveText(
      "Roll back runtime",
    );
    await testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();
    expect(runtime.postTargets()).toEqual(["0.61.0"]);
    expect(runtime.previewTargets()).toEqual(["", "0.61.0"]);
  });

  test("keeps the dialog content visible while changing versions", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, { previewDelayMs: 500 });

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    const body = dialog.getByTestId(`agent-update-dialog-body-${runtime.agentName}`);

    await dialog.getByTestId(`agent-update-version-${runtime.agentName}`).click();
    await testPage
      .getByTestId(`agent-update-version-browser-${runtime.agentName}`)
      .getByTestId(`agent-update-version-option-${runtime.agentName}-0.61.0`)
      .click();

    await expect(
      dialog.getByTestId(`agent-update-version-loading-${runtime.agentName}`),
    ).toBeVisible();
    await expect(body.getByText("Runtime details", { exact: true })).toBeVisible();
    await expect(dialog.getByTestId(`agent-update-version-${runtime.agentName}`)).toBeDisabled();
    await expect(
      dialog.getByTestId(`agent-update-version-loading-${runtime.agentName}`),
    ).toBeHidden();
  });

  test("shows the complete backend version projection", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage);
    runtime.setPreviewResponse({
      agent_name: "claude-acp",
      update_mode: "pinned",
      package: "@agentclientprotocol/claude-agent-acp",
      current_version: "0.62.0",
      target_version: "0.74.0",
      operation: "update",
      active_version: "0.62.0",
      available_versions: Array.from({ length: 12 }, (_, index) => ({
        version: `0.${74 - index}.0`,
        latest: index === 0,
      })),
      command: ["npm", "exec"],
      command_string: "npm exec",
    });

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    const selector = testPage.getByTestId(`agent-update-version-${runtime.agentName}`);
    await expect(
      testPage.getByTestId(`agent-update-version-option-${runtime.agentName}-0.74.0`),
    ).toHaveCount(0);
    const dialogBefore = await settledBoundingBox(dialog);
    await selector.click();
    const browser = testPage.getByTestId(`agent-update-version-browser-${runtime.agentName}`);
    await expect(browser).toBeVisible();
    await expect(browser).toHaveAttribute("data-slot", "popover-content");
    const browserBox = await settledBoundingBox(browser);
    const viewport = testPage.viewportSize();
    expect(viewport).not.toBeNull();
    expect(browserBox.x).toBeGreaterThanOrEqual(0);
    expect(browserBox.y).toBeGreaterThanOrEqual(0);
    expect(browserBox.x + browserBox.width).toBeLessThanOrEqual(viewport!.width);
    expect(browserBox.y + browserBox.height).toBeLessThanOrEqual(viewport!.height);
    const dialogAfter = await settledBoundingBox(dialog);
    expect(Math.abs(dialogAfter.height - dialogBefore.height)).toBeLessThan(2);
    expect(
      await browser.evaluate(
        (element) =>
          element.closest('[data-slot="dialog-content"], [data-slot="drawer-content"]') === null,
      ),
    ).toBe(true);
    const options = browser.getByRole("option");

    await expect(options).toHaveCount(12);
    expect(
      await options.evaluateAll((elements) =>
        elements.map(
          (element) => element.getAttribute("data-value") ?? element.textContent?.trim(),
        ),
      ),
    ).toEqual([
      "0.74.0",
      "0.73.0",
      "0.72.0",
      "0.71.0",
      "0.70.0",
      "0.69.0",
      "0.68.0",
      "0.67.0",
      "0.66.0",
      "0.65.0",
      "0.64.0",
      "0.63.0",
    ]);
  });

  test("retries a failed preview for the selected target", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      previewFailures: ["0.61.0"],
    });

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await testPage.getByTestId(`agent-update-version-${runtime.agentName}`).click();
    await testPage
      .getByTestId(`agent-update-version-browser-${runtime.agentName}`)
      .getByTestId(`agent-update-version-option-${runtime.agentName}-0.61.0`)
      .click();

    await expect(dialog.getByRole("alert")).toContainText("preview temporarily unavailable");
    await dialog.getByRole("button", { name: "Retry version check" }).click();
    await expectRuntimeVersions(dialog, "0.62.0", "0.61.0");
    expect(runtime.previewTargets()).toEqual(["", "0.61.0", "0.61.0"]);
  });

  test("uses the job operation for a stale retry decision", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      postResponse: updateJob({
        status: "failed",
        operation: "up_to_date",
        active_version: "0.63.0",
        current_version: "0.63.0",
        target_version: "0.63.0",
        error: "The package registry is unavailable",
        finished_at: "2026-07-26T12:01:00.000Z",
      }),
    });

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    const retryUpdate = testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`);
    await retryUpdate.click();

    await expect(
      dialog.getByTestId(`agent-update-version-summary-${runtime.agentName}`).getByText("0.63.0", {
        exact: true,
      }),
    ).toBeVisible();
    await expect(dialog.getByRole("status").filter({ hasText: "Up to date" })).toBeVisible();
    await expect(retryUpdate).toHaveText("Retry update");
    await expect(retryUpdate).toBeDisabled();
    expect(runtime.postCount()).toBe(1);
  });

  test("retries an update after its job fails", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage);

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const retryUpdate = testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`);
    await retryUpdate.click();
    expect(runtime.postCount()).toBe(1);

    await runtime.emitUpdate(
      updateJob({
        status: "failed",
        error: "The package registry is unavailable",
        finished_at: "2026-07-26T12:01:00.000Z",
      }),
    );

    await expect(retryUpdate).toHaveText("Retry update");
    await expect(retryUpdate).toBeEnabled();
    await retryUpdate.click();
    expect(runtime.postCount()).toBe(2);
  });

  test("shows the newly activated version after a successful job", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage);

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();
    await runtime.emitUpdate(
      updateJob({
        status: "succeeded",
        current_version: "0.63.0",
        active_version: "0.63.0",
        target_version: "0.63.0",
        finished_at: "2026-07-26T12:01:00.000Z",
      }),
    );

    await expect(dialog.getByTestId(`agent-update-result-${runtime.agentName}`)).toHaveText(
      "Runtime updated to 0.63.0.",
    );
    runtime.setPersistedRuntimeVersion("0.63.0");
    await dialog.getByRole("button", { name: "Done", exact: true }).click();
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    await dialog.getByTestId(`agent-update-version-${runtime.agentName}`).click();
    const successOptionText = await testPage
      .getByTestId(`agent-update-version-browser-${runtime.agentName}`)
      .getByRole("option")
      .allTextContents();
    expect(
      successOptionText.some((text) => text.includes("0.63.0") && text.includes("active")),
    ).toBe(true);
  });

  test("clears the active version after a successful default reset", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      postResponse: updateJob({
        status: "succeeded",
        operation: "use_default",
        current_version: "0.62.0",
        default_version: "0.64.0",
        effective_version: "0.64.0",
        target_version: "0.64.0",
        finished_at: "2026-07-26T12:01:00.000Z",
      }),
    });

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await chooseKandevRuntimeDefault(testPage, runtime.agentName);
    await testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();

    await expect(dialog.getByTestId(`agent-update-result-${runtime.agentName}`)).toHaveText(
      "Runtime updated to 0.64.0.",
    );
    const details = dialog.getByTestId(`agent-update-runtime-details-${runtime.agentName}`);
    const detailsSummary = details.locator(":scope > summary");
    await expect(detailsSummary).toBeVisible();
    await detailsSummary.click();
    await expect(details).not.toContainText("Active version: 0.62.0");
    await expect(details).toContainText("Effective version: 0.64.0");
  });

  test("keeps the previous active version after a failed activation", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage);

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();
    await runtime.emitUpdate(
      updateJob({
        status: "failed",
        active_version: "0.62.0",
        error: "candidate ACP probe failed",
        finished_at: "2026-07-26T12:01:00.000Z",
      }),
    );

    await expect(dialog.getByText("Current version 0.62.0", { exact: true })).toBeVisible();
    await dialog.getByTestId(`agent-update-version-${runtime.agentName}`).click();
    const failedOptionText = await testPage
      .getByTestId(`agent-update-version-browser-${runtime.agentName}`)
      .getByRole("option")
      .allTextContents();
    expect(
      failedOptionText.some((text) => text.includes("0.62.0") && text.includes("active")),
    ).toBe(true);
    expect(
      failedOptionText.some((text) => text.includes("0.63.0") && text.includes("active")),
    ).toBe(false);
  });

  test("requires explicit opt-in before migrating OpenCode from v1 to v2", async ({
    testPage,
    prCapture,
  }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      agentName: "opencode-acp",
      displayName: "OpenCode",
      packageName: "opencode-ai",
      currentVersion: "1.18.32",
      defaultVersion: "1.18.32",
      latestVersion: "1.18.32",
      previewResponse: {
        agent_name: "opencode-acp",
        package: "opencode-ai",
        current_version: "1.18.32",
        default_version: "1.18.32",
        active_version: "1.18.32",
        effective_version: "1.18.32",
        target_version: "1.18.32",
        family: "v1",
        source: "managed",
        target_family: "v1",
        runtime_revision: 12,
        migration_available: true,
        operation: "up_to_date",
        command: ["npm", "exec"],
        command_string: "npm exec --package=opencode-ai@1.18.32 -- opencode acp",
      },
      migrationPreviewResponse: {
        agent_name: "opencode-acp",
        package: "@opencode/cli",
        current_version: "1.18.32",
        default_version: "2.0.18",
        active_version: "1.18.32",
        effective_version: "1.18.32",
        target_version: "2.0.18",
        family: "v1",
        source: "managed",
        target_family: "v2",
        runtime_revision: 12,
        migration_available: true,
        operation: "migrate",
        command: ["npm", "exec", "--package=@opencode/cli@2.0.18"],
        command_string:
          "npm exec --yes --prefer-online --package=@opencode/cli@2.0.18 -- opencode acp --print-logs --log-level ERROR",
      },
    });

    await testPage.goto("/settings/agents");
    await testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`).click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await expect(
      dialog.getByTestId(`agent-update-current-family-${runtime.agentName}`),
    ).toHaveAttribute("aria-pressed", "true");
    await expect(dialog.getByRole("button", { name: "Done", exact: true })).toBeVisible();
    await expect(testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`)).toHaveCount(0);
    expect(runtime.postCount()).toBe(0);

    await dialog.getByTestId(`agent-update-migrate-family-${runtime.agentName}`).click();
    await expectRuntimeVersions(dialog, "1.18.32", "2.0.18");
    const info = dialog.getByTestId(`agent-update-info-${runtime.agentName}`);
    await expect(testPage.getByRole("tooltip")).toHaveCount(0);
    await info.hover();
    await expect(testPage.getByRole("tooltip")).toContainText(
      "The standalone CLI remains unchanged.",
    );
    await testPage.keyboard.press("Escape");
    await expect(dialog).toContainText(
      "Stop standalone OpenCode v1 processes that use the same session data before upgrading.",
    );
    await expect(dialog).toContainText("--package=@opencode/cli@2.0.18");
    await expect(
      dialog.getByTestId(`agent-update-command-${runtime.agentName}`),
    ).not.toHaveAttribute("open");
    expect(runtime.previewFamilies()).toEqual(["", "v2"]);
    expect(runtime.postCount()).toBe(0);
    if (prCapture.capturing) {
      await dialog.evaluate((element) =>
        Promise.all(
          element
            .getAnimations({ subtree: true })
            .filter((animation) => animation.effect?.getComputedTiming().iterations !== Infinity)
            .map((animation) => animation.finished),
        ),
      );
      await prCapture.screenshot("desktop-opencode-migration-preview", {
        caption: "Desktop OpenCode v1-to-v2 migration preview with details available on demand",
      });
    }

    await testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();
    expect(runtime.postCount()).toBe(1);
    expect(runtime.postBodies()).toEqual([
      {
        target_version: "2.0.18",
        target_family: "v2",
        expected_runtime_revision: 12,
      },
    ]);
  });

  test("keeps v1 selected after a failed migration and allows an explicit retry", async ({
    testPage,
  }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      agentName: "opencode-acp",
      displayName: "OpenCode",
      packageName: "opencode-ai",
      currentVersion: "1.18.32",
      defaultVersion: "1.18.32",
      latestVersion: "1.18.32",
      previewResponse: {
        agent_name: "opencode-acp",
        package: "opencode-ai",
        current_version: "1.18.32",
        default_version: "1.18.32",
        active_version: "1.18.32",
        effective_version: "1.18.32",
        target_version: "1.18.32",
        family: "v1",
        source: "managed",
        target_family: "v1",
        runtime_revision: 12,
        migration_available: true,
        operation: "up_to_date",
        command: ["npm", "exec"],
        command_string: "npm exec --package=opencode-ai@1.18.32 -- opencode acp",
      },
      migrationPreviewResponse: {
        agent_name: "opencode-acp",
        package: "@opencode/cli",
        current_version: "1.18.32",
        default_version: "2.0.18",
        active_version: "1.18.32",
        effective_version: "1.18.32",
        target_version: "2.0.18",
        family: "v1",
        source: "managed",
        target_family: "v2",
        runtime_revision: 12,
        migration_available: true,
        operation: "migrate",
        command: ["npm", "exec", "--package=@opencode/cli@2.0.18"],
        command_string:
          "npm exec --yes --prefer-online --package=@opencode/cli@2.0.18 -- opencode acp --print-logs --log-level ERROR",
      },
    });

    await testPage.goto("/settings/agents");
    const trigger = testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`);
    await trigger.click();
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await dialog.getByTestId(`agent-update-migrate-family-${runtime.agentName}`).click();
    await testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();

    await runtime.emitUpdate(
      updateJob({
        agent_name: runtime.agentName,
        operation: "migrate",
        target_version: "2.0.18",
        status: "failed",
        error: "The isolated ACP probe failed",
        finished_at: "2026-07-26T12:01:00.000Z",
      }),
    );

    await expect(dialog.getByTestId(`agent-update-result-${runtime.agentName}`)).toContainText(
      "The isolated ACP probe failed",
    );
    expect(runtime.postBodies()).toEqual([
      {
        target_version: "2.0.18",
        target_family: "v2",
        expected_runtime_revision: 12,
      },
    ]);

    await dialog.getByRole("button", { name: "Close", exact: true }).click();
    await trigger.click();
    await expect(
      dialog.getByTestId(`agent-update-current-family-${runtime.agentName}`),
    ).toHaveAttribute("aria-pressed", "true");
    await dialog.getByTestId(`agent-update-migrate-family-${runtime.agentName}`).click();
    await testPage.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();
    expect(runtime.postCount()).toBe(2);
    expect(runtime.postBodies()[1]).toEqual(runtime.postBodies()[0]);
  });
});
