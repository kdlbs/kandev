import { expect, test, type Page } from "@playwright/test";
import { SessionPage } from "../../pages/session-page";

// The legacy ACP mock has no plugin. Supply just the plugin status at the
// session action boundary. Cancellation and transcript delivery remain real.
export async function exerciseWakeupChip(page: Page, taskId: string, phone: boolean) {
  let paused = false;
  const capture = (name: string) =>
    page.screenshot({ path: test.info().outputPath(name + ".png"), animations: "disabled" });
  await page.routeWebSocket(/\/ws$/, (socket) => {
    const server = socket.connectToServer();
    server.onMessage((message) => socket.send(message));
    socket.onMessage((message) => {
      if (typeof message !== "string") return server.send(message);
      for (const part of message.split("\n").filter(Boolean)) {
        const frame = JSON.parse(part);
        if (
          frame.action !== "session.background_work.action" ||
          frame.payload?.action !== "wakeups"
        ) {
          server.send(part);
          continue;
        }
        const req = frame.payload;
        if (req.data === "paused") paused = true;
        if (req.data === "enabled") paused = false;
        socket.send(
          JSON.stringify({
            type: "response",
            id: frame.id,
            action: frame.action,
            payload: {
              success: true,
              work_id: req.work_id,
              run_id: req.run_id,
              action: req.action,
              wakeups: paused ? "paused" : "available",
            },
          }),
        );
      }
    });
  });
  await page.goto(`/t/${taskId}`);
  const session = new SessionPage(page);
  await session.waitForLoad();
  const pause = page.getByRole("button", { name: "Pause wakeups", exact: true });
  const resume = page.getByRole("button", { name: "Resume wakeups", exact: true });
  await expect(
    session.activeChat().getByText("Running slow response", { exact: false }).first(),
  ).toBeVisible({ timeout: 30000 });
  await expect(pause).toHaveCount(0);
  await session.cancelAgentButton().click();
  await expect(pause).toBeVisible({ timeout: 20000 });
  const draft = "Keep this draft";
  const editor = await session.fillMessage(draft);
  await capture("offer");
  if (phone) {
    await pause.tap();
    const dialog = page.getByRole("dialog");
    await expect(dialog).toContainText("Keep background jobs running");
    expect(paused).toBe(false);
    await capture("phone-help");
    await dialog.getByRole("button", { name: "Pause wakeups" }).tap();
  } else {
    await pause.hover();
    await expect(page.getByRole("tooltip")).toContainText("Keep background jobs running");
    await capture("desktop-help");
    await pause.click();
  }
  await expect(resume).toBeVisible();
  expect(paused).toBe(true);
  await expect(editor).toContainText(draft);
  await page.reload();
  await expect(resume).toBeVisible({ timeout: 20000 });
  await capture("resumed-page");
  if (phone) {
    await resume.tap();
    await expect(page.getByRole("dialog")).toContainText("Running jobs are unaffected");
    await capture("phone-resume");
    await page.getByRole("dialog").getByRole("button", { name: "Resume wakeups" }).tap();
  } else {
    await resume.focus();
    await expect(page.getByRole("tooltip")).toContainText("Running jobs are unaffected");
    await capture("desktop-resume");
    await resume.click();
  }
  await expect(pause).toBeVisible();
  expect(paused).toBe(false);
  await expect(editor).toContainText(draft);
  if (phone) await session.tapSubmitWhenReady();
  else await session.clickSubmitWhenReady();
  await expect(pause).toHaveCount(0);
  await expect(resume).toHaveCount(0);
}
