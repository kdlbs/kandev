import { spawn, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";

const AGENTCTL = path.resolve(__dirname, "../../../backend/bin/agentctl");
/** Matches only a complete fingerprint line, never one split across chunks. */
export const FINGERPRINT_LINE = /Fingerprint:\s+(SHA256:[A-Za-z0-9+/]+)\r?\n/;

export type RemoteHelper = {
  proc: ChildProcess;
  output: () => string;
  fingerprint: () => Promise<string>;
  exitCode: () => Promise<number | null>;
};

/** Created links and the helpers spawned for them; `stopAll` cleans up both. */
export class RemoteHelperPool {
  private readonly helpers: RemoteHelper[] = [];
  private readonly dirs: string[] = [];

  /**
   * Runs a real `agentctl connect`, answering the secret and confirmation
   * prompts through piped stdin, from a fresh project directory.
   */
  start(linkUrl: string, secret: string, answer = "y"): RemoteHelper {
    const dir = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-remote-machine-"));
    this.dirs.push(dir);
    const proc = spawn(AGENTCTL, ["connect", linkUrl], { cwd: dir, stdio: "pipe" });
    let output = "";
    proc.stdout?.on("data", (chunk: Buffer) => (output += chunk.toString()));
    proc.stderr?.on("data", (chunk: Buffer) => (output += chunk.toString()));
    proc.stdin?.write(`${secret}\n${answer}\n`);
    // "close" fires after the exit and after stdout and stderr are drained.
    const exited = new Promise<number | null>((resolve) => proc.on("close", resolve));
    const helper: RemoteHelper = {
      proc,
      output: () => output,
      exitCode: () => exited,
      fingerprint: async () => {
        await expect.poll(() => FINGERPRINT_LINE.exec(output)?.[1] ?? "").not.toBe("");
        return FINGERPRINT_LINE.exec(output)![1];
      },
    };
    this.helpers.push(helper);
    return helper;
  }

  async stopAll(): Promise<void> {
    await Promise.all(
      this.helpers.map(async (helper) => {
        if (helper.proc.exitCode === null && helper.proc.signalCode === null) {
          helper.proc.kill("SIGKILL");
          await helper.exitCode();
        }
      }),
    );
    for (const dir of this.dirs) fs.rmSync(dir, { recursive: true, force: true });
  }
}

export type CreatedLink = { id: string; command: string; secret: string; linkUrl: string };

/** Four words joined by dashes. */
export const WORD_SECRET = /^[a-z]{3,5}(-[a-z]{3,5}){3}$/;

/**
 * Opens the page through the executors hub and creates a link in the dialog,
 * with a chosen ending or, by default, a random one.
 */
export async function createLinkThroughUI(
  page: Page,
  label: string,
  ending = "",
): Promise<CreatedLink> {
  await page.goto("/settings/executors");
  await page.getByTestId("remote-machines-entry").click();
  await expect(page).toHaveURL(/\/settings\/executors\/remote-machines$/);
  await page.getByTestId("remote-machines-new-link").click();
  const dialog = page.getByTestId("remote-machine-link-dialog");
  await dialog.getByLabel("Label").fill(label);
  await dialog.getByLabel("Link ending (optional)").fill(ending);
  const response = page.waitForResponse(
    (candidate) =>
      candidate.request().method() === "POST" &&
      candidate.url().endsWith("/api/v1/remote-machines/links"),
  );
  await dialog.getByRole("button", { name: "Create link" }).click();
  const { link } = (await (await response).json()) as { link: { id: string } };
  const command = (await dialog.getByTestId("remote-machine-link-command").textContent()) ?? "";
  const secret = (await dialog.getByTestId("remote-machine-link-secret").textContent()) ?? "";
  await dialog.getByRole("button", { name: "Done" }).click();
  await expect(dialog).toBeHidden();
  const linkUrl = /curl -fsS '?([^'\s]+)'? \| sh/.exec(command)?.[1] ?? "";
  if (ending) expect(linkUrl.endsWith(`/m/${ending}`)).toBe(true);
  else expect(linkUrl).toMatch(/\/m\/[0-9a-z]{6}$/);
  expect(secret).toMatch(WORD_SECRET);
  return { id: link.id, command, secret, linkUrl };
}

export function linkRow(page: Page, link: CreatedLink): Locator {
  return page.getByTestId(`remote-machine-link-${link.id}`);
}

/** The machine row whose full fingerprint matches the helper's printed one. */
export function machineRow(page: Page, fingerprint: string): Locator {
  return page.locator('[data-testid^="remote-machine-"][data-state]').filter({
    has: page.getByTestId("remote-machine-fingerprint").getByText(fingerprint, { exact: true }),
  });
}

/** Revokes a machine through its confirmation, tapping on touch layouts. */
export async function revokeMachine(page: Page, row: Locator, touch = false): Promise<void> {
  const trigger = row.getByTestId("remote-machine-revoke");
  const confirm = page.getByTestId("remote-machine-revoke-confirm");
  if (touch) await trigger.tap();
  else await trigger.click();
  await expect(confirm).toHaveCount(1);
  if (touch) await confirm.tap();
  else await confirm.click();
}
