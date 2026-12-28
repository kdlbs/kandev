import type { OpenFileTab } from "@/lib/types/backend";
import { WebSocketRequestError } from "@/lib/ws/request-error";
import type { ActivePlugin } from "./types";
import { pluginRegistry } from "./registry";
import { getFileCategory, getFilePreviewKind } from "@/lib/utils/file-types";

export function fileViewerExtension(path: string): string {
  const name = path.replaceAll("\\", "/").split("/").pop() ?? "";
  const dot = name.lastIndexOf(".");
  const ext = dot < 0 ? "" : name.slice(dot + 1).toLowerCase();
  return /^[a-z0-9][a-z0-9_-]{0,31}$/.test(ext) ? ext : "";
}
export function fileViewerCandidates(path: string) {
  if (getFileCategory(path) === "image" || getFilePreviewKind(path) !== "none") return [];
  const ext = fileViewerExtension(path);
  return pluginRegistry.getFileViewers().filter((viewer) => viewer.extensions.includes(ext));
}
// i18n-exempt: source-code filename suffixes, not UI copy
const SOURCE_EXTENSIONS = new Set(
  "ts tsx js jsx mjs cjs go py rs java c cpp h hpp cs rb php sh bash zsh json yaml yml toml xml css scss sql vue svelte swift kt kts r lua dart ex exs erl hs pl ps1 bat cmd ini conf txt log csv tsv".split(
    " ",
  ),
);
export function shouldOpenFilePreview(path: string): boolean {
  const ext = fileViewerExtension(path);
  if (SOURCE_EXTENSIONS.has(ext)) return false;
  return (
    ext === "stl" ||
    getFileCategory(path) === "binary" ||
    (getFileCategory(path) !== "image" && fileViewerCandidates(path).length > 0)
  );
}
export function previewFileState(path: string, repo?: string) {
  // i18n-exempt: non-content hash sentinel for a metadata-only preview selection
  return {
    path,
    repo,
    name: path.replaceAll("\\", "/").split("/").pop() ?? path,
    content: "",
    originalContent: "",
    originalHash: "preview-only",
    isDirty: false,
    isBinary: true,
    previewOnly: true,
  };
}

/** Read-only state for a file the backend refused to load because of its size. */
export function tooLargeFileState(error: unknown, path: string, repo?: string) {
  if (!(error instanceof WebSocketRequestError) || error.details?.reason !== "file_too_large")
    return null;
  const { size } = error.details;
  // i18n-exempt: non-content hash sentinel for a file without loaded content
  return {
    ...previewFileState(path, repo),
    originalHash: "too-large",
    previewOnly: undefined,
    tooLarge: { size: typeof size === "number" ? size : 0 },
  };
}

/** Whether the plugin preview flow owns this file, including one too large to load. */
export function usesPluginPreview(
  file: Pick<OpenFileTab, "path" | "previewOnly" | "tooLarge">,
): boolean {
  return !!file.previewOnly || (!!file.tooLarge && fileViewerCandidates(file.path).length > 0);
}

export function canFindViewerForFileType(path: string): boolean {
  return (
    !!fileViewerExtension(path) &&
    !SOURCE_EXTENSIONS.has(fileViewerExtension(path)) &&
    getFileCategory(path) !== "image" &&
    getFilePreviewKind(path) === "none"
  );
}

export function canPreviewAfterTextReadFailure(path: string): boolean {
  return canFindViewerForFileType(path) || fileViewerCandidates(path).length > 0;
}

/** What to open when a text read failed, or null when the failure should be reported. */
export function fileStateAfterReadFailure(error: unknown, path: string, repo?: string) {
  const tooLarge = tooLargeFileState(error, path, repo);
  if (tooLarge) return tooLarge;
  return canPreviewAfterTextReadFailure(path) ? previewFileState(path, repo) : null;
}

const pendingViewers = new Map<Promise<void>, Set<string>>();

export function trackFileViewerLoad(
  viewers: NonNullable<ActivePlugin["fileViewers"]>,
  load: Promise<void>,
): void {
  pendingViewers.set(load, new Set(viewers.flatMap((viewer) => viewer.extensions)));
  const clear = () => pendingViewers.delete(load);
  void load.then(clear, clear);
}

export async function canRestoreFilePreview(path: string): Promise<boolean> {
  const ext = fileViewerExtension(path);
  while (!canPreviewAfterTextReadFailure(path)) {
    const loads = Array.from(pendingViewers).filter(([, extensions]) => extensions.has(ext));
    if (loads.length === 0) return false;
    await Promise.race(loads.map(([load]) => load)).catch(() => undefined);
  }
  return true;
}
