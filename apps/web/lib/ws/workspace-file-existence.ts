import type { WebSocketClient } from "./client";
import { requestFileTree } from "./workspace-files";

/** Reports whether a Files-root-relative file exists now. A failed listing counts as missing. */
export async function workspaceFileExists(
  client: WebSocketClient,
  sessionId: string,
  path: string,
): Promise<boolean> {
  const slash = path.lastIndexOf("/");
  const folder = slash < 0 ? "" : path.slice(0, slash);
  const name = path.slice(slash + 1);
  try {
    const response = await requestFileTree(client, sessionId, folder, 1);
    if (response.error) return false;
    return (response.root?.children ?? []).some((child) => !child.is_dir && child.name === name);
  } catch {
    return false;
  }
}
