import type { TFunction } from "i18next";
import { formatDateTime, formatTime } from "@/lib/i18n/formats";
import type { WorkflowUsageVisit } from "@/lib/types/workflow-usage";

/** When the visit ended: the next move, else the task's recorded closing. */
export function visitEnd(visit: WorkflowUsageVisit): string | undefined {
  return visit.exited_at ?? visit.closed_at;
}

/** Times alone are ambiguous once a range crosses a day. */
export function formatRangeTime(
  value: string | number,
  from: string | number,
  to: string | number,
) {
  const sameDay = new Date(from).toDateString() === new Date(to).toDateString();
  return sameDay ? formatTime(value) : formatDateTime(value);
}

export function visitRangeText(t: TFunction, visit: WorkflowUsageVisit) {
  const to = visitEnd(visit);
  const last = to ?? (visit.current ? Date.now() : visit.entered_at);
  const end = () => {
    if (to) return formatRangeTime(to, visit.entered_at, last);
    return visit.current ? t("task:workflowUsage.now") : t("task:workflowUsage.unknown");
  };
  return { start: formatRangeTime(visit.entered_at, visit.entered_at, last), end: end() };
}
