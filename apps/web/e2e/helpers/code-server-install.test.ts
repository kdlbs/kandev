import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import { afterEach, describe, expect, it } from "vitest";

import { findCodeServerInstall, seedCodeServerInstall } from "./code-server-install";

const roots: string[] = [];

afterEach(() => {
  for (const root of roots.splice(0)) fs.rmSync(root, { recursive: true, force: true });
});

function tempHome(): string {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), "kandev-code-server-install-"));
  roots.push(home);
  return home;
}

function seedBinary(home: string, release: string): string {
  const binDir = path.join(home, ".kandev", "tools", "code-server", release, "bin");
  fs.mkdirSync(binDir, { recursive: true });
  const binary = path.join(binDir, "code-server");
  fs.writeFileSync(binary, "binary");
  return binary;
}

describe("code-server E2E cache fixture", () => {
  it("ignores legacy-only and nonmatching release caches", () => {
    const home = tempHome();
    const legacyBinary = seedBinary(home, "code-server-4.96.4-linux-amd64");
    fs.writeFileSync(`${legacyBinary}.install-complete`, "");
    const oldBinary = seedBinary(home, "code-server-4.96.3-linux-amd64");
    fs.writeFileSync(`${oldBinary}.install-complete-v2`, "");

    expect(findCodeServerInstall(home, "linux", "x64")).toBeNull();
  });

  it("copies the matching v2 marker into the local mirror", () => {
    const home = tempHome();
    const sourceBinary = seedBinary(home, "code-server-4.96.4-linux-amd64");
    fs.writeFileSync(`${sourceBinary}.install-complete-v2`, "verified v2");
    fs.writeFileSync(`${sourceBinary}.install-complete`, "legacy");
    const install = findCodeServerInstall(home, "linux", "x64");
    expect(install?.releaseDirectory).toBe("code-server-4.96.4-linux-amd64");
    if (!install) throw new Error("complete v2 install was not selected");

    const target = path.join(tempHome(), ".kandev", "tools", "code-server");
    expect(seedCodeServerInstall(install, target)).toBe(true);

    const targetBinary = path.join(target, install.releaseDirectory, "bin", "code-server");
    const targetMarker = `${targetBinary}.install-complete-v2`;
    expect(fs.readFileSync(targetMarker, "utf8")).toBe("verified v2");
    expect(fs.lstatSync(targetMarker).isSymbolicLink()).toBe(false);
    expect(fs.existsSync(`${targetBinary}.install-complete`)).toBe(false);
  });

  it("does not reuse an existing legacy-only target", () => {
    const home = tempHome();
    const sourceBinary = seedBinary(home, "code-server-4.96.4-linux-amd64");
    fs.writeFileSync(`${sourceBinary}.install-complete-v2`, "verified v2");
    const install = findCodeServerInstall(home, "linux", "x64");
    if (!install) throw new Error("complete v2 install was not selected");

    const target = path.join(tempHome(), ".kandev", "tools", "code-server");
    const legacyBinary = path.join(target, install.releaseDirectory, "bin", "code-server");
    fs.mkdirSync(path.dirname(legacyBinary), { recursive: true });
    fs.writeFileSync(legacyBinary, "legacy");
    fs.writeFileSync(`${legacyBinary}.install-complete`, "");

    expect(seedCodeServerInstall(install, target)).toBe(false);
    expect(fs.existsSync(`${legacyBinary}.install-complete-v2`)).toBe(false);
  });
});
