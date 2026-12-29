// Where repository tools keep private run output. Mirrors task_artifacts.py.
import { existsSync, lstatSync, mkdirSync } from "node:fs";
import { homedir } from "node:os";
import { basename, dirname, isAbsolute, join } from "node:path";

export const ARTIFACTS_ENV = "KANDEV_TASK_ARTIFACTS_DIR";

function legacyCacheRoot(home) {
  return join(home, ".cache", "kdev-control");
}

export function legacyRunsRoot(home = homedir()) {
  return join(legacyCacheRoot(home), "runs");
}

// Returns the task folder, or null outside a task. A set but invalid folder
// throws so output never lands somewhere unexpected.
export function artifactsFolder(env = process.env) {
  const folder = env[ARTIFACTS_ENV];
  if (!folder) return null;
  const invalid = () => Error("Invalid " + ARTIFACTS_ENV + ": " + folder);
  if (
    !isAbsolute(folder) ||
    basename(folder) !== ".kandev-artifacts" ||
    !existsSync(join(dirname(folder), ".kandev-workspace.json"))
  )
    throw invalid();
  mkdirSync(folder, { recursive: true, mode: 0o700 });
  if (!lstatSync(folder).isDirectory()) throw invalid();
  return folder;
}

// A real directory inside the task folder. A symlink or file in its place is
// refused, so writes cannot escape the task.
export function ownedChild(folder, name) {
  const path = join(folder, name);
  let stat = null;
  try {
    stat = lstatSync(path);
  } catch (error) {
    if (error.code !== "ENOENT") throw error;
  }
  if (stat && !stat.isDirectory())
    throw Error("Invalid " + ARTIFACTS_ENV + " entry: " + path);
  if (!stat) mkdirSync(path, { mode: 0o700 });
  return path;
}

export function runsRoot(env = process.env, home = homedir()) {
  const folder = artifactsFolder(env);
  return folder ? ownedChild(folder, "runs") : legacyRunsRoot(home);
}

// Where repository tools keep control state for isolated instances.
export function controlRoot(env = process.env, home = homedir()) {
  const folder = artifactsFolder(env);
  return folder ? ownedChild(folder, "instances") : legacyCacheRoot(home);
}
