import type { ChangesTimelineRowIdentity } from "./changes-timeline-viewport-groups";
export type ChangesTimelineNavigationKey = "ArrowDown" | "ArrowUp" | "Home" | "End";

export function changesTimelineNextIndex(
  key: ChangesTimelineNavigationKey,
  currentIndex: number,
  count: number,
  rows?: readonly ChangesTimelineRowIdentity[],
): number {
  if (count <= 0) return -1;
  if (key === "Home") return 0;
  if (key === "End") return count - 1;
  const step = key === "ArrowDown" ? 1 : -1;
  let index = currentIndex + step;
  while (rows?.[index]?.skipFocus) index += step;
  return index < 0 || index >= count ? currentIndex : index;
}

export function isChangesTimelineTextEntry(target: EventTarget | null): boolean {
  if (!(target instanceof Element)) return false;
  return Boolean(
    target.closest(
      'input, textarea, select, [contenteditable=""], [contenteditable="true"], [role="textbox"]',
    ),
  );
}
