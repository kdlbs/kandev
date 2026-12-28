import { triggerBlobDownload } from "@/lib/utils/file-download";

const DOWNLOAD_PATH = /^\/api\/v1\/task-sessions\/[^/]+\/workspace\/files\/content$/;

/**
 * The browser requests a download link itself, past the demo's fetch shim, so
 * a click on a workspace download is served through the shim instead.
 */
export function installDemoFileDownloads(): () => void {
  const onClick = (event: MouseEvent) => {
    const anchor = event.target;
    if (!(anchor instanceof HTMLAnchorElement) || !anchor.download) return;
    const url = new URL(anchor.href, window.location.href);
    if (!DOWNLOAD_PATH.test(url.pathname)) return;
    event.preventDefault();
    void saveThroughFetch(anchor.href, anchor.download);
  };
  document.addEventListener("click", onClick, true);
  return () => document.removeEventListener("click", onClick, true);
}

async function saveThroughFetch(url: string, fileName: string): Promise<void> {
  const response = await window.fetch(url);
  if (response.ok) triggerBlobDownload(await response.blob(), fileName);
}
