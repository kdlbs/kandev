import type { WebSocketClient } from "./client";
import { requestFileTree } from "./workspace-files";

const FOLDER_LISTING_TTL_MS = 2_000;

type FolderCacheEntry = {
  expiresAt: number;
  files: Set<string>;
};

const folderCaches = new WeakMap<WebSocketClient, Map<string, FolderCacheEntry>>();
const inflightListings = new WeakMap<WebSocketClient, Map<string, Promise<Set<string> | null>>>();

function getClientMap<V>(store: WeakMap<WebSocketClient, Map<string, V>>, client: WebSocketClient) {
  let map = store.get(client);
  if (!map) {
    map = new Map<string, V>();
    store.set(client, map);
  }
  return map;
}

function loadFolderFiles(
  client: WebSocketClient,
  sessionId: string,
  folder: string,
): Promise<Set<string> | null> {
  const key = `${sessionId}\u0000${folder}`;
  const cache = getClientMap(folderCaches, client);
  const cached = cache.get(key);
  if (cached && cached.expiresAt > Date.now()) {
    return Promise.resolve(cached.files);
  }
  const inflight = getClientMap(inflightListings, client);
  const pending = inflight.get(key);
  if (pending) return pending;

  const request = requestFileTree(client, sessionId, folder, 1)
    .then((response) => {
      if (response.error) return null;
      const files = new Set(
        (response.root?.children ?? []).filter((child) => !child.is_dir).map((child) => child.name),
      );
      cache.set(key, { expiresAt: Date.now() + FOLDER_LISTING_TTL_MS, files });
      return files;
    })
    .catch(() => null)
    .finally(() => {
      if (inflight.get(key) === request) inflight.delete(key);
    });

  inflight.set(key, request);
  return request;
}

/**
 * Reports whether a Files-root-relative file exists now.
 * Shares in-flight and short-TTL folder listings per client to coalesce hover bursts.
 * A failed listing counts as missing.
 */
export async function workspaceFileExists(
  client: WebSocketClient,
  sessionId: string,
  path: string,
): Promise<boolean> {
  const slash = path.lastIndexOf("/");
  const folder = slash < 0 ? "" : path.slice(0, slash);
  const name = path.slice(slash + 1);
  const files = await loadFolderFiles(client, sessionId, folder);
  return files ? files.has(name) : false;
}
