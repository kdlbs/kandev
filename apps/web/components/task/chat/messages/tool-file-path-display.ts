import { toRelativePath } from "@/lib/utils";
import { workspaceRelativeFilePath } from "@/lib/workspace-file-path";

/** Prefer a workspace-relative target; fall back to the existing home/short display. */
export function displayToolPath(filePath: string | undefined, worktreePath?: string): string {
  if (!filePath) return "";
  const relative = workspaceRelativeFilePath(filePath, worktreePath);
  if (relative !== null) return relative;
  return toRelativePath(filePath, worktreePath);
}
