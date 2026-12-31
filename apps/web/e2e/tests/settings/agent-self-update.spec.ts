import { test, expect } from "../../fixtures/test-base";
import { openAgentRuntimeUpdate, openRuntimeUpdates } from "../../helpers/agents-settings-menus";
import { waitForHttp } from "../../helpers/causal-waits";
import { installRuntimeUpdateFixture, updateJob } from "./agent-runtime-update-helpers";

const CANARY_LATEST = "18.22.0-canary.3";

// @covers AC-AGENTS-RUNTIME-NATIVE-CHECK-002.3, AC-AGENTS-RUNTIME-NATIVE-CHECK-002.4
test.describe("OMP harness-owned updates", () => {
  test("shows the native canary result, approves an empty request, streams output, and reports the actual channel version", async ({
    testPage,
    prCapture,
  }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      mode: "self_update",
      currentVersion: "18.13.3",
      native: { checkState: "update_available", latestVersion: CANARY_LATEST, channel: "canary" },
    });
    await testPage.goto("/settings/agents");
    await openRuntimeUpdates(testPage);
    const overview = testPage.getByTestId("runtime-manager-dialog");
    const row = overview.getByTestId(`runtime-manager-row-${runtime.agentName}`);
    await expect(row).toContainText(`18.13.3 → ${CANARY_LATEST}`);
    await expect(row.getByTestId(`runtime-update-channel-${runtime.agentName}`)).toHaveText(
      "Channel: canary",
    );
    await prCapture.screenshot("desktop-omp-native-row", {
      caption: "OMP row shows its own canary update check result",
    });
    await testPage.keyboard.press("Escape");
    await expect(overview).toBeHidden();

    await expect(testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`)).toBeVisible();
    await expect(
      testPage.getByTestId(`agent-update-available-dot-${runtime.agentName}`),
    ).toBeVisible();
    await openAgentRuntimeUpdate(testPage, runtime.agentName);
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await expect(dialog).toContainText("Installed version: 18.13.3");
    await expect(
      dialog.getByTestId(`agent-update-native-check-${runtime.agentName}`),
    ).toContainText(CANARY_LATEST);
    await expect(dialog.getByTestId(`agent-update-channel-${runtime.agentName}`)).toContainText(
      "canary",
    );
    await expect(
      dialog.getByTestId(`agent-update-stable-reference-${runtime.agentName}`),
    ).toHaveCount(0);
    await expect(dialog).toContainText("own update check for its configured channel");
    await expect(dialog).toContainText("omp update");
    await expect(
      dialog.getByTestId(`agent-update-version-picker-${runtime.agentName}`),
    ).toHaveCount(0);
    await prCapture.screenshot("desktop-omp-update-preview", {
      caption: "OMP update dialog shows the native canary latest",
    });
    const approvalResponse = waitForHttp(testPage, "POST", /\/api\/v1\/agent-update\/omp-acp$/);
    await dialog.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();
    await approvalResponse;
    expect(runtime.postBodies()).toEqual([{}]);
    await runtime.emitOutput(`Updated to ${CANARY_LATEST} on canary channel\n`);
    await expect(dialog.getByTestId(`agent-update-log-${runtime.agentName}`)).toContainText(
      CANARY_LATEST,
    );
    runtime.setPersistedRuntimeVersion(CANARY_LATEST);
    await runtime.emitUpdate(
      updateJob({
        update_mode: "self_update",
        agent_name: runtime.agentName,
        current_version: CANARY_LATEST,
        target_version: "",
        status: "succeeded",
        output: `Updated to ${CANARY_LATEST} on canary channel\n`,
        finished_at: "2026-09-26T12:01:00Z",
      }),
    );
    await runtime.emitCatalogue([{ id: "omp-next", name: "OMP Next" }]);
    await expect(dialog.getByTestId(`agent-update-result-${runtime.agentName}`)).toContainText(
      "Runtime updated successfully",
    );
    await expect(dialog.getByTestId(`agent-update-current-${runtime.agentName}`)).toContainText(
      CANARY_LATEST,
    );
    await expect(dialog.getByTestId(`agent-update-native-check-${runtime.agentName}`)).toHaveCount(
      0,
    );
    await prCapture.screenshot("desktop-omp-update-result", {
      caption: "OMP post-update version comes from the configured channel",
    });
  });

  test("explains an unknown native check in the row and the dialog", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, {
      mode: "self_update",
      currentVersion: "18.13.3",
      native: { checkState: "unknown", reason: "check_failed" },
    });
    await testPage.goto("/settings/agents");
    await openRuntimeUpdates(testPage);
    const overview = testPage.getByTestId("runtime-manager-dialog");
    const row = overview.getByTestId(`runtime-manager-row-${runtime.agentName}`);
    await expect(row).toContainText("The update check failed.");
    await expect(row).not.toContainText("Latest version could not be checked.");
    await testPage.keyboard.press("Escape");
    await expect(overview).toBeHidden();

    await openAgentRuntimeUpdate(testPage, runtime.agentName);
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await expect(dialog.getByTestId(`agent-update-native-check-${runtime.agentName}`)).toHaveText(
      "The update check failed.",
    );
    await expect(
      dialog.getByTestId(`agent-update-stable-reference-${runtime.agentName}`),
    ).toHaveCount(0);
    await expect(dialog.getByTestId(`agent-update-confirm-${runtime.agentName}`)).toBeEnabled();
  });

  test("shows updater failure without claiming a published version", async ({ testPage }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, { mode: "self_update" });
    await testPage.goto("/settings/agents");
    await openAgentRuntimeUpdate(testPage, runtime.agentName);
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await dialog.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();
    await runtime.emitUpdate(
      updateJob({
        update_mode: "self_update",
        agent_name: runtime.agentName,
        status: "failed",
        current_version: "18.3.1",
        target_version: "",
        error: "OMP updater declined this installation",
        finished_at: "2026-09-26T12:01:00Z",
      }),
    );
    await expect(dialog.getByTestId(`agent-update-result-${runtime.agentName}`)).toContainText(
      "OMP updater declined this installation",
    );
    await expect(dialog.getByTestId(`agent-update-current-${runtime.agentName}`)).toContainText(
      "18.3.1",
    );
    await expect(dialog.getByTestId(`agent-update-result-${runtime.agentName}`)).not.toContainText(
      "successfully",
    );
  });

  test("renders approval-time up-to-date locally before a failed status read, without job polling", async ({
    testPage,
  }) => {
    const runtime = await installRuntimeUpdateFixture(testPage, { mode: "self_update" });
    await testPage.goto("/settings/agents");
    await expect(testPage.getByTestId(`agent-update-trigger-${runtime.agentName}`)).toBeVisible();
    await expect(
      testPage.getByTestId(`agent-update-available-dot-${runtime.agentName}`),
    ).toBeVisible();
    await openAgentRuntimeUpdate(testPage, runtime.agentName);
    const dialog = testPage.getByTestId(`agent-update-dialog-${runtime.agentName}`);
    await expect(dialog.getByTestId(`agent-update-confirm-${runtime.agentName}`)).toBeEnabled();
    const baselineStatusReads = runtime.statusRequestCount();
    const baselineJobReads = runtime.jobsRequestCount();
    const statusGate = Promise.withResolvers<void>();
    runtime.failNextStatusAfter(statusGate.promise);
    const failedStatusResponse = waitForHttp(testPage, "GET", /\/api\/v1\/agent-update\/status$/, {
      predicate: (response) => response.status() === 503,
    });
    runtime.setPostResponse(
      updateJob({
        update_mode: "self_update",
        agent_name: runtime.agentName,
        job_id: "",
        status: "succeeded",
        operation: "up_to_date",
        current_version: "18.3.2",
        target_version: "",
      }),
    );
    const approvalResponse = waitForHttp(testPage, "POST", /\/api\/v1\/agent-update\/omp-acp$/);
    await dialog.getByTestId(`agent-update-confirm-${runtime.agentName}`).click();
    await approvalResponse;
    await expect(dialog.getByTestId(`agent-update-result-${runtime.agentName}`)).toContainText(
      "already up to date",
    );
    await expect.poll(() => runtime.statusRequestCount()).toBe(baselineStatusReads + 1);
    expect(runtime.jobsRequestCount()).toBe(baselineJobReads);
    expect(runtime.postBodies()).toEqual([{}]);
    statusGate.resolve();
    await failedStatusResponse;
    await expect(dialog.getByTestId(`agent-update-result-${runtime.agentName}`)).toContainText(
      "already up to date",
    );
    await expect(dialog.getByTestId(`agent-update-confirm-${runtime.agentName}`)).toHaveCount(0);
    expect(runtime.jobsRequestCount()).toBe(baselineJobReads);
  });
});
