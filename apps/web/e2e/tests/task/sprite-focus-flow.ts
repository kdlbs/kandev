import { installRemoteEnvironmentResponse } from "./remote-03-metrics-helpers";
import { linkToTask } from "@/lib/links";
import { waitForSessionDone } from "../../helpers/session";
import { test, expect } from "../../fixtures/test-base";
import { createSettledHistoryTask } from "../../helpers/session-entry-recovery";
import { assertNoDocumentHorizontalOverflow } from "../../helpers/layout-assertions";

export function spriteFocusFlow() {
  for (const state of ["warm", "cold", "unknown", "stopped"]) {
    test(`Sprite focus with ${state} status`, async ({
      testPage: page,
      apiClient,
      seedData,
    }, testInfo) => {
      const phone = (page.viewportSize()?.width ?? 0) < 600;
      await page.setViewportSize(
        phone ? { width: 390, height: 844 } : { width: 1280, height: 800 },
      );
      const task = await createSettledHistoryTask(apiClient, seedData, "Sprite recovery");
      const sibling =
        state === "warm"
          ? await apiClient.launchSession({
              task_id: task.id,
              agent_profile_id: seedData.agentProfileId,
              prompt: "/e2e:simple-message",
            })
          : null;
      if (sibling)
        await waitForSessionDone(
          apiClient,
          task.id,
          sibling.session_id,
          "Waiting for second session",
          60_000,
        );
      if (!task.session_id) throw new Error("Missing session");
      const showEnvironment = async (sessionId: string) => {
        await page.unroute(`**/api/v1/tasks/${task.id}/environment/live*`);
        await installRemoteEnvironmentResponse(page, {
          taskId: task.id,
          sessionId,
          executionId: "sprite-execution",
          remoteMetrics: null,
        });
      };
      await showEnvironment(task.session_id);
      const cloud = page.getByTestId("executor-settings-button").filter({ visible: true }).first();
      let connected = false;
      let providerState = state;
      const launches: Record<string, unknown>[] = [];
      const wake = Promise.withResolvers<void>();
      await page.routeWebSocket(/\/ws$/, (socket) => {
        const server = socket.connectToServer();
        socket.onMessage(async (data) => {
          const frame = JSON.parse(String(data));
          const sessionId = frame.payload?.session_id;
          const pending = sibling && sessionId === sibling.session_id;
          if (!pending && sessionId !== task.session_id) return server.send(data);
          const reply = (payload: Record<string, unknown>, type = "response") =>
            socket.send(
              JSON.stringify({
                type,
                id: frame.id,
                action: frame.action,
                payload,
              }),
            );
          if (frame.action === "task.session.status") {
            return reply({
              task_id: task.id,
              session_id: sessionId,
              state: "WAITING_FOR_INPUT",
              executor_type: "sprites",
              runtime: "sprites",
              is_remote_executor: true,
              is_agent_running: !pending && connected,
              needs_resume: Boolean(pending) || !connected,
              is_resumable: true,
              auto_resume_allowed: true,
              remote_state: connected ? "running" : providerState,
              remote_checked_at: new Date().toISOString(),
            });
          }
          if (frame.action === "session.launch") {
            if (pending)
              return reply(
                {
                  code: "CONFLICT",
                  message: "Recovery pending",
                  details: {
                    kind: "session_recovery_in_progress",
                    retryable: true,
                    session_id: sessionId,
                  },
                },
                "error",
              );
            if (!connected) {
              launches.push(frame.payload);
              socket.send(
                JSON.stringify({
                  type: "notification",
                  action: "session.state_changed",
                  payload: {
                    task_id: task.id,
                    session_id: sessionId,
                    old_state: "WAITING_FOR_INPUT",
                    new_state: "STARTING",
                    updated_at: new Date().toISOString(),
                  },
                }),
              );
            }
            await wake.promise;
            connected = true;
            return reply({
              success: true,
              state: "WAITING_FOR_INPUT",
              session_id: sessionId,
              task_id: task.id,
            });
          }
          server.send(data);
        });
      });
      await page.goto(linkToTask(task.id, { sessionId: task.session_id }));
      const waking = page
        .locator("[role=status]:not(.sr-only)")
        .filter({ hasText: "Waking up the workspace…" });
      if (state === "unknown") {
        const message = page
          .getByRole("status")
          .filter({ hasText: "Remote executor status is unavailable." });
        await expect(message).toBeVisible();
        await expect(cloud).toHaveAttribute("aria-label", /Unknown/);
        expect(launches).toHaveLength(0);
        await page.screenshot({ path: testInfo.outputPath("unknown.png") });
        providerState = "cold";
        await message.getByRole("button", { name: "Retry" }).click();
      }
      if (state !== "stopped") {
        try {
          await expect(cloud.getByTestId("executor-settings-button-spinner")).toBeVisible();
          await expect(waking).not.toBeVisible();
          await expect(page.getByTestId("remote-continuity-warning")).not.toBeVisible();
          await expect(cloud).toHaveAttribute(
            "aria-label",
            state === "warm" ? /Standby/ : /Sleeping/,
          );
          await page.evaluate(() => window.dispatchEvent(new Event("focus")));
          await expect.poll(() => launches.length).toBe(1);
          expect(launches[0]).toMatchObject({
            activation_source: "session_focus",
            intent: "resume",
          });
          await page.screenshot({ path: testInfo.outputPath("waking.png") });
        } finally {
          wake.resolve();
        }
        await expect(waking).toHaveCount(0);
        await expect(cloud).toHaveAttribute("aria-label", /Running/);
        await expect(
          page.getByText("simple mock response", { exact: false }).first(),
        ).toBeVisible();
        expect(launches).toHaveLength(1);
      } else {
        wake.resolve();
        await expect(cloud).toHaveAttribute("aria-label", /Stopped/);
        await expect(
          page.getByText("simple mock response", { exact: false }).first(),
        ).toBeVisible();
        expect(launches).toHaveLength(0);
      }
      await assertNoDocumentHorizontalOverflow(page);
      await page.screenshot({
        path: testInfo.outputPath(connected ? "connected.png" : "stopped.png"),
      });
      if (sibling) {
        await showEnvironment(sibling.session_id);
        await page.goto(linkToTask(task.id, { sessionId: sibling.session_id }));
        await expect(page.getByTestId("executor-recovery-progress")).toHaveText(
          "Session check in progress",
        );
        await expect(page.getByText(/Kandev is checking the agent after a restart/)).toHaveCount(0);
        if (!phone) {
          await page.mouse.move(0, 0);
          await cloud.focus();
          await page.keyboard.press("Enter");
          const retry = page
            .getByTestId("executor-settings-popover")
            .getByRole("button", { name: "Retry" });
          await expect(retry).toBeVisible();
          for (
            let attempt = 0;
            attempt < 8 && !(await retry.evaluate((element) => element === document.activeElement));
            attempt++
          ) {
            await page.keyboard.press("Tab");
          }
          await expect(retry).toBeFocused();
          await page.keyboard.press("Escape");
        }
        await assertNoDocumentHorizontalOverflow(page);
        await expect(page.getByText("Couldn't start a session", { exact: true })).toHaveCount(0);
        await expect(page.getByText("Session recovery failed", { exact: true })).toHaveCount(0);
        await expect(cloud).toHaveAttribute("aria-label", /Disconnected/);
        await page.screenshot({ path: testInfo.outputPath("pending.png") });
        await showEnvironment(task.session_id);
        await page.goto(linkToTask(task.id, { sessionId: task.session_id }));
        await expect(
          page.getByText("simple mock response", { exact: false }).first(),
        ).toBeVisible();
        await expect(page.getByText(/Kandev is checking the agent after a restart/)).toHaveCount(0);
        expect(launches).toHaveLength(1);
      }
    });
  }
}
