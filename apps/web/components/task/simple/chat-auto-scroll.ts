const AUTOSCROLL_THRESHOLD_PX = 80;

type ScrollMetrics = Pick<HTMLElement, "scrollTop" | "scrollHeight" | "clientHeight">;

export function isTaskChatAtBottom(scrollParent: ScrollMetrics | null): boolean {
  if (!scrollParent) return true;
  const remaining = scrollParent.scrollHeight - scrollParent.scrollTop - scrollParent.clientHeight;
  return remaining <= 0 || (scrollParent.scrollTop > 0 && remaining <= AUTOSCROLL_THRESHOLD_PX);
}
