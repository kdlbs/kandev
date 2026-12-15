import { spawn, type ChildProcess } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";

const AGENTCTL = path.resolve(__dirname, "../../../backend/bin/agentctl");
const FINGERPRINT = /Fingerprint:\s+(SHA256:\S+)/;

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
    const exited = new Promise<number | null>((resolve) => proc.on("exit", resolve));
    const helper: RemoteHelper = {
      proc,
      output: () => output,
      exitCode: () => exited,
      fingerprint: async () => {
        await expect.poll(() => FINGERPRINT.exec(output)?.[1] ?? "").not.toBe("");
        return FINGERPRINT.exec(output)![1];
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

export type CreatedLink = { command: string; secret: string; linkUrl: string; code: string };

/** Opens the page through the executors hub and creates a link in the dialog. */
export async function createLinkThroughUI(page: Page, label: string): Promise<CreatedLink> {
  await page.goto("/settings/executors");
  await page.getByTestId("remote-machines-entry").click();
  await expect(page).toHaveURL(/\/settings\/executors\/remote-machines$/);
  await page.getByTestId("remote-machines-new-link").click();
  const dialog = page.getByTestId("remote-machine-link-dialog");
  await dialog.getByLabel("Label").fill(label);
  await dialog.getByRole("button", { name: "Create link" }).click();
  const command = (await dialog.getByTestId("remote-machine-link-command").textContent()) ?? "";
  const secret = (await dialog.getByTestId("remote-machine-link-secret").textContent()) ?? "";
  await dialog.getByRole("button", { name: "Done" }).click();
  await expect(dialog).toBeHidden();
  const linkUrl = /curl -fsS (\S+) \| sh/.exec(command)?.[1] ?? "";
  expect(linkUrl).toMatch(/\/m\/[0-9a-z]{6}$/);
  expect(secret).toMatch(/^[0-9A-Z]{4}(-[0-9A-Z]{4}){3}$/);
  return { command, secret, linkUrl, code: linkUrl.slice(-6) };
}

export function linkRow(page: Page, link: CreatedLink): Locator {
  return page.getByTestId(`remote-machine-link-${link.code}`);
}

/** The machine row whose full fingerprint matches the helper's printed one. */
export function machineRow(page: Page, fingerprint: string): Locator {
  return page.locator(`[data-testid^="remote-machine-"][data-state]:has([title="${fingerprint}"])`);
}
