import fs from "node:fs";
import os from "node:os";
import path from "node:path";

/**
 * Resolve the code-server install directory. Checks the default kandev install
 * path at ~/.kandev/tools/code-server/ (real HOME, not e2e temp HOME).
 */
export function findCodeServerInstall(): string | null {
  const home = os.homedir();
  const installDir = path.join(home, ".kandev", "tools", "code-server");
  if (!fs.existsSync(installDir)) return null;

  const entries = fs.readdirSync(installDir);
  for (const entry of entries) {
    const binPath = path.join(installDir, entry, "bin", "code-server");
    if (fs.existsSync(binPath)) return installDir;
  }
  return null;
}

/** Mirror an existing code-server install without writing into the host cache. */
export function seedCodeServerInstall(sourceInstallDir: string, targetInstallDir: string): void {
  if (fs.existsSync(targetInstallDir)) return;

  fs.mkdirSync(targetInstallDir, { recursive: true });
  for (const entry of fs.readdirSync(sourceInstallDir)) {
    const sourceRoot = path.join(sourceInstallDir, entry);
    const sourceBinDir = path.join(sourceRoot, "bin");
    const sourceBinary = path.join(sourceBinDir, "code-server");
    if (!fs.existsSync(sourceBinary)) continue;

    const targetRoot = path.join(targetInstallDir, entry);
    const targetBinDir = path.join(targetRoot, "bin");
    fs.mkdirSync(targetBinDir, { recursive: true });
    for (const child of fs.readdirSync(sourceRoot)) {
      if (child === "bin") continue;
      fs.symlinkSync(path.join(sourceRoot, child), path.join(targetRoot, child));
    }
    for (const child of fs.readdirSync(sourceBinDir)) {
      if (child.endsWith(".install-complete")) continue;
      fs.symlinkSync(path.join(sourceBinDir, child), path.join(targetBinDir, child));
    }
    fs.writeFileSync(path.join(targetBinDir, "code-server.install-complete"), "");
  }
}
