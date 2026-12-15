import type { WebSocketClient } from "./client";
import { requestFileTree } from "./workspace-files";

/** How long a folder listing answers existence checks before it is fetched again. */
export const WORKSPACE_FILE_EXISTENCE_TTL_MS = 30_000;
const MAX_CACHED_FOLDERS = 500;

type FolderEntry = { expiresAt: number; fileNames: Promise<Set<string>> };

const folderCache = new Map<string, FolderEntry>();

async function listFileNames(
  client: WebSocketClient,
  sessionId: string,
  folder: string,
): Promise<Set<string>> {
  try {
    const response = await requestFileTree(client, sessionId, folder, 1);
    const children = response.error ? [] : (response.root?.children ?? []);
    return new Set(children.filter((child) => !child.is_dir).map((child) => child.name));
  } catch {
    return new Set();
  }
}

/** Reports whether a Files-root-relative file exists, sharing one listing per folder. */
export async function workspaceFileExists(
  client: WebSocketClient,
  sessionId: string,
  path: string,
): Promise<boolean> {
  const slash = path.lastIndexOf("/");
  const folder = slash < 0 ? "" : path.slice(0, slash);
  const key = `${sessionId}\u0000${folder}`;
  const now = Date.now();
  let entry = folderCache.get(key);
  if (!entry || entry.expiresAt <= now) {
    if (folderCache.size >= MAX_CACHED_FOLDERS) folderCache.clear();
    entry = {
      expiresAt: now + WORKSPACE_FILE_EXISTENCE_TTL_MS,
      fileNames: listFileNames(client, sessionId, folder),
    };
    folderCache.set(key, entry);
  }
  return (await entry.fileNames).has(path.slice(slash + 1));
}

export function clearWorkspaceFileExistenceCache(): void {
  folderCache.clear();
}
