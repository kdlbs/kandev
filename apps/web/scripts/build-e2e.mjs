import { spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const webRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const lookupPath = path.resolve(
  webRoot,
  process.env.KANDEV_E2E_SOURCE_MAP_LOOKUP || "source-map-lookup.json",
);
const failureMarker = path.join(webRoot, ".source-map-instrumentation-failed.json");
const distDir = path.join(webRoot, "dist");
const pnpm = process.platform === "win32" ? "pnpm.cmd" : "pnpm";

function build(env) {
  return spawnSync(pnpm, ["run", "build"], { cwd: webRoot, env, stdio: "inherit" });
}

const env = { ...process.env };
if (env.KANDEV_E2E_SOURCE_MAPS !== "1") {
  fs.rmSync(failureMarker, { force: true });
  fs.rmSync(lookupPath, { force: true });
  const result = build(env);
  process.exit(result.status ?? 1);
}

fs.rmSync(failureMarker, { force: true });
fs.rmSync(lookupPath, { force: true });
const instrumented = build(env);
if (instrumented.status === 0 && !fs.existsSync(failureMarker)) process.exit(0);
if (!fs.existsSync(failureMarker)) process.exit(instrumented.status ?? 1);

// Instrumentation failed: discard incomplete output and run the ordinary build
// with observation disabled. Ordinary build failures remain fatal.
fs.rmSync(failureMarker, { force: true });
fs.rmSync(lookupPath, { force: true });
fs.rmSync(distDir, { recursive: true, force: true });
const ordinaryEnv = { ...env };
delete ordinaryEnv.KANDEV_E2E_SOURCE_MAPS;
delete ordinaryEnv.KANDEV_E2E_SOURCE_MAP_LOOKUP;
const fallback = build(ordinaryEnv);
process.exit(fallback.status ?? 1);
