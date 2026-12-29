import { expect, type Page } from "@playwright/test";
import { SessionPage } from "../pages/session-page";
import { createSettledHistoryTask } from "./session-entry-recovery";
import { attachGatewayTrafficCapture } from "./ws-traffic";
import { routeGatewayNotifications } from "./ws-capture";
import { assertNoDocumentHorizontalOverflow } from "./layout-assertions";
import type { SeedData } from "../fixtures/test-base";
import type { ApiClient } from "./api-client";

export async function verifyStartupRecoveryBar(page: Page, api: ApiClient, seed: SeedData) {
  const task = await createSettledHistoryTask(api, seed, "Startup recovery composer");
  const sessionId = task.session_id!;
  const notifications = await routeGatewayNotifications(page);
  const traffic = attachGatewayTrafficCapture(page);
  const session = new SessionPage(page);
  await page.goto(`/t/${task.id}`);
  await session.waitForLoad();
  await session.waitForDirectInput();
  await expect
    .poll(() =>
      traffic.frames.some(
        (frame) => frame.direction === "sent" && frame.action === "session.subscribe",
      ),
    )
    .toBe(true);
  const editor = page.getByTestId("chat-input-editor-shell").locator("[contenteditable=true]");
  await editor.fill("Draft before recovery");
  const row = page.getByTestId("startup-recovery-bar");
  const send = session.submitButton();
  let stamp = Date.now() + 60_000;
  const show = (phase: string, attempt: number, cause?: string) => {
    const states: Record<string, string> = {
      resuming: "STARTING",
      retrying: "STARTING",
      restored: "WAITING_FOR_INPUT",
    };
    notifications.send("session.state_changed", {
      task_id: task.id,
      session_id: sessionId,
      new_state: states[phase] ?? "FAILED",
      updated_at: new Date(++stamp).toISOString(),
      suppress_toast: true,
      session_metadata: {
        startup_recovery: { id: "round-test", phase, try: attempt, total: 3, retained: true },
        ...(cause
          ? {
              last_agent_error: {
                scope: "session",
                phase: "bootstrap",
                message: "Recovery failed",
                stamp: `test-${stamp}`,
                causes: [{ code: cause, operation: "resume" }],
              },
            }
          : {}),
      },
    });
  };
  show("resuming", 1);
  await expect(row.getByRole("status")).toHaveText("Resuming session");
  await expect(row.getByRole("button")).toHaveCount(0);
  await expect(editor).toHaveText("Draft before recovery");
  await expect(send).toBeDisabled();
  await editor.press("End");
  await editor.pressSequentially(" with edits");
  show("retrying", 2);
  await expect(row.getByRole("status")).toContainText("Try 2 of 3");
  await expect(row.getByRole("button", { name: "Cancel" })).toBeVisible();
  await expect(page.getByTestId("cancel-agent-button")).toHaveCount(0);
  await expect(editor).toHaveText("Draft before recovery with edits");
  await expect(editor).toBeFocused();
  await expect(send).toBeDisabled();
  await assertNoDocumentHorizontalOverflow(page, "retrying startup recovery");
  show("cancelled", 2);
  await expect(row.getByRole("status")).toContainText("You cancelled the resume.");
  await expect(row.getByRole("status")).not.toContainText("Startup took too long");
  show("exhausted", 3, "timeout");
  await expect(row.getByRole("status")).toContainText(
    "Startup took too long. Your conversation is safe.",
  );
  const menu = row.getByRole("button", { name: "More recovery options" });
  const touch = (page.viewportSize()?.width ?? 1024) < 640;
  if (touch) {
    // A 44px tap area around a 36px face, sized to its label.
    const resume = await row.getByTestId("recovery-resume-button").boundingBox();
    expect(resume!.height).toBeGreaterThanOrEqual(44);
    expect(resume!.width).toBeLessThan(160);
  }
  if (touch) await menu.tap();
  else await menu.click();
  await expect(page.getByRole("menuitem", { name: /Start fresh session/ })).toBeVisible();
  expect(
    traffic.frames.filter(
      (frame) => frame.direction === "sent" && frame.action === "session.recover",
    ),
  ).toHaveLength(0);
  await expect(page.getByRole("menuitem", { name: /Open workspace read-only/ })).toBeVisible();
  const details = page.getByRole("menuitem", { name: "Technical details" });
  if (touch) await details.tap();
  else await details.click();
  await expect(row.locator("dl")).toContainText("Connecting to the agent");
  await expect(row.locator("dl")).toContainText("3 of 3");
  show("failed", 1, "authentication_required");
  await expect(row.getByRole("button", { name: "Sign in", exact: true })).toBeVisible();
  await expect(row.getByRole("button", { name: "Resume", exact: true })).toBeVisible();
  await assertNoDocumentHorizontalOverflow(page, "startup sign in");
  await expect(send).toBeDisabled();
  show("restored", 2);
  await expect(row).toHaveCount(0);
  await expect(editor).toHaveText("Draft before recovery with edits");
  await expect(send).toBeEnabled();
  expect(
    traffic.frames.filter((frame) => frame.direction === "sent" && frame.action === "message.add"),
  ).toHaveLength(0);
}
