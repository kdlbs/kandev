// Where repository tools keep private run output. Mirrors task_artifacts.py.
import { existsSync, lstatSync, mkdirSync } from "node:fs";
import { homedir } from "node:os";
import { basename, dirname, isAbsolute, join } from "node:path";

export const ARTIFACTS_ENV = "KANDEV_TASK_ARTIFACTS_DIR";

export function legacyRunsRoot(home = homedir()) {
  return join(home, ".cache", "kdev-control", "runs");
}

// Returns the task runs folder, or the private global one outside a task. A set
// but invalid task folder throws so output never lands somewhere unexpected.
export function runsRoot(env = process.env, home = homedir()) {
  const folder = env[ARTIFACTS_ENV];
  if (!folder) return legacyRunsRoot(home);
  const invalid = () => Error("Invalid " + ARTIFACTS_ENV + ": " + folder);
  if (
    !isAbsolute(folder) ||
    basename(folder) !== ".kandev-artifacts" ||
    !existsSync(join(dirname(folder), ".kandev-workspace.json"))
  )
    throw invalid();
  mkdirSync(folder, { recursive: true, mode: 0o700 });
  if (!lstatSync(folder).isDirectory()) throw invalid();
  return join(folder, "runs");
}
