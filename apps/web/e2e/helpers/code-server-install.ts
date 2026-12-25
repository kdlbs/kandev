import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const CODE_SERVER_VERSION = "4.96.4";
const TARGETS: Record<string, string> = {
  "darwin/arm64": "macos-arm64",
  "darwin/x64": "macos-amd64",
  "linux/x64": "linux-amd64",
  "linux/arm64": "linux-arm64",
};

export interface CodeServerInstall {
  installDir: string;
  releaseDirectory: string;
}

function releaseDirectory(platform: string, architecture: string): string | null {
  const target = TARGETS[`${platform}/${architecture}`];
  return target ? `code-server-${CODE_SERVER_VERSION}-${target}` : null;
}

function hasCompleteInstall(installDir: string, release: string): boolean {
  const binaryPath = path.join(installDir, release, "bin", "code-server");
  const markerPath = `${binaryPath}.install-complete-v2`;
  try {
    return fs.existsSync(binaryPath) && fs.lstatSync(markerPath).isFile();
  } catch {
    return false;
  }
}

/** Find the current target's complete v2 install under the user's real home. */
export function findCodeServerInstall(
  home = os.homedir(),
  platform = process.platform,
  architecture = process.arch,
): CodeServerInstall | null {
  const release = releaseDirectory(platform, architecture);
  if (!release) return null;

  const installDir = path.join(home, ".kandev", "tools", "code-server");
  if (!hasCompleteInstall(installDir, release)) return null;
  return { installDir, releaseDirectory: release };
}

/** Mirror the selected install without linking its completion marker to the host. */
export function seedCodeServerInstall(
  source: CodeServerInstall,
  targetInstallDir: string,
): boolean {
  if (fs.existsSync(targetInstallDir)) {
    return hasCompleteInstall(targetInstallDir, source.releaseDirectory);
  }

  const sourceRoot = path.join(source.installDir, source.releaseDirectory);
  const sourceBinDir = path.join(sourceRoot, "bin");
  const sourceBinary = path.join(sourceBinDir, "code-server");
  const sourceMarker = `${sourceBinary}.install-complete-v2`;
  if (!hasCompleteInstall(source.installDir, source.releaseDirectory)) return false;

  const targetRoot = path.join(targetInstallDir, source.releaseDirectory);
  const targetBinDir = path.join(targetRoot, "bin");
  fs.mkdirSync(targetBinDir, { recursive: true });
  for (const child of fs.readdirSync(sourceRoot)) {
    if (child === "bin") continue;
    fs.symlinkSync(path.join(sourceRoot, child), path.join(targetRoot, child));
  }
  for (const child of fs.readdirSync(sourceBinDir)) {
    if (child.endsWith(".install-complete") || child.endsWith(".install-complete-v2")) continue;
    fs.symlinkSync(path.join(sourceBinDir, child), path.join(targetBinDir, child));
  }
  fs.copyFileSync(sourceMarker, `${path.join(targetBinDir, "code-server")}.install-complete-v2`);
  return true;
}
