import type { EnvFile, EnvFileOp } from "@/lib/types/task-environment";

/**
 * The ops for saving one entry. A renamed key keeps its line position, so the
 * rename runs before the value is set under the new key.
 */
export function envFileEntryOps(
  previousKey: string | undefined,
  key: string,
  value: string,
): EnvFileOp[] {
  const set: EnvFileOp = { op: "set", key, value };
  if (!previousKey || previousKey === key) return [set];
  return [{ op: "rename", key: previousKey, new_key: key }, set];
}

/** Whether saving under `key` would overwrite a different entry of the file. */
export function envFileKeyTaken(
  file: EnvFile,
  previousKey: string | undefined,
  key: string,
): boolean {
  if (key === previousKey) return false;
  return file.entries.some((entry) => entry.key === key);
}
