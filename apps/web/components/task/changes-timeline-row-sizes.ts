import type { ChangesTimelineRow } from "./changes-timeline-model";

const DESKTOP_ROW_SIZES: Record<ChangesTimelineRow["kind"], number> = {
  section: 28,
  "view-group": 24,
  repository: 32,
  directory: 24,
  file: 28,
  "ignored-directory": 24,
  "ignored-file": 28,
  selection: 32,
  "history-section": 28,
  "history-repository": 28,
  commit: 34,
  "commit-directory": 28,
  "commit-file": 28,
  "pr-file": 28,
  "commit-status": 36,
};

const TOUCH_ROW_SIZES: Record<ChangesTimelineRow["kind"], number> = {
  section: 44,
  "view-group": 32,
  repository: 44,
  directory: 44,
  file: 44,
  "ignored-directory": 44,
  "ignored-file": 44,
  selection: 48,
  "history-section": 44,
  "history-repository": 44,
  commit: 56,
  "commit-directory": 44,
  "commit-file": 48,
  "pr-file": 48,
  "commit-status": 48,
};

export function estimateChangesTimelineRowSize(
  row: ChangesTimelineRow,
  touchMode: boolean,
): number {
  const baseSize = (touchMode ? TOUCH_ROW_SIZES : DESKTOP_ROW_SIZES)[row.kind];
  const paddingBlockEndPx = "paddingBlockEndPx" in row ? (row.paddingBlockEndPx ?? 0) : 0;
  if (!("groups" in row)) return baseSize + paddingBlockEndPx;
  const hasSeparateDetailRows =
    row.kind === "commit" &&
    row.expanded &&
    (row.detail.status === "error" || row.detail.status === "loaded");
  return baseSize + paddingBlockEndPx - (hasSeparateDetailRows ? COMMIT_ROW_FOOTER_PX : 0);
}

const COMMIT_ROW_FOOTER_PX = 4;
