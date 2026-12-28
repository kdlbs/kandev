import type { WebSocketClient } from "@/lib/ws/client";
import { requestFileContent } from "@/lib/ws/workspace-files";
import { base64ToArrayBuffer, fileBasename, triggerBlobDownload } from "./file-download";

/**
 * Saves a file through the bounded read every helper supports. It serves a helper
 * that predates the streaming route, so the editor's size limit still applies.
 */
export async function downloadBoundedWorkspaceFile(
  client: WebSocketClient,
  sessionId: string,
  path: string,
  repo?: string,
): Promise<void> {
  const file = await requestFileContent(client, sessionId, path, repo);
  const blob = file.is_binary
    ? new Blob([base64ToArrayBuffer(file.content)], { type: "application/octet-stream" })
    : new Blob([file.content], { type: "text/plain;charset=utf-8" });
  triggerBlobDownload(blob, fileBasename(path));
}
