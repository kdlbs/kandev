// Capture from a live Playwright page. Never accept an existing image as input.
import { createHash, randomUUID } from "node:crypto";
import { mkdir, writeFile } from "node:fs/promises";
import { homedir } from "node:os";
import { join } from "node:path";

export async function reviewCapture(page, { identity, order, scenario, surface }) {
  if (
    !/^[a-f0-9]{64}$/.test(identity) ||
    ![order, scenario, surface].every((field) => typeof field === "string" && field.trim())
  ) {
    throw new Error("Provide reviewed identity, order, scenario and surface");
  }
  const browser = page.context().browser()?.browserType().name();
  const viewport = page.viewportSize();
  if (!browser || !viewport) throw new Error("Expected a browser with an explicit viewport");
  const run = randomUUID();
  const png = await page.screenshot({ type: "png", scale: "css", fullPage: false });
  if (png.readUInt32BE(16) !== viewport.width || png.readUInt32BE(20) !== viewport.height) {
    throw new Error("Viewport changed during review capture");
  }
  const root = join(homedir(), ".cache", "kdev-control", "runs");
  await mkdir(root, { recursive: true, mode: 0o700 });
  const dir = join(root, "review-" + run);
  await mkdir(dir, { mode: 0o700 });
  async function save(name, bytes) {
    const path = join(dir, name);
    await writeFile(path, bytes, { flag: "wx", mode: 0o600 });
    return { path, sha256: createHash("sha256").update(bytes).digest("hex") };
  }
  const capture = await save("capture.png", png);
  const receipt = {
    version: 1, run, identity, order, scenario, surface, browser,
    width: viewport.width, height: viewport.height, sha256: capture.sha256,
  };
  return { ...capture, receipt: await save("receipt.json", JSON.stringify(receipt)) };
}
