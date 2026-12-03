import { useState } from "react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@kandev/ui/table";
import Link from "@/components/routing/app-link";
import { linkToTask } from "@/lib/links";
import { numberCellClass } from "./control-table";
import { countAttention, type AttentionItem, type AttentionKind } from "./control-attention";
import { ControlFilterChips } from "./control-filter-chips";
import { ControlStatusPill, pillLabelKey } from "./control-status-pill";
import { durationSince, occurredTime, sessionStateLabel, taskStateLabel } from "./control-format";
import { ATTENTION_ANCHOR } from "./control-summary-head";

type Filter = Exclude<AttentionKind, "config"> | "all";
const FILTERS: Filter[] = ["all", "failed", "repeat"];

/** Why a row is listed; a task row also carries its primary session state. */
function reason(t: TFunction, item: AttentionItem): string {
  if (item.kind === "config")
    return t("sidebar:controlSummary.attention.reasonConfig", { workspaces: item.workspaceCount });
  if (item.kind === "failed")
    return t("sidebar:controlSummary.attention.reasonFailed", {
      state: taskStateLabel(t, item.task?.state) || t("common:unknown"),
    });
  const text = t("sidebar:controlSummary.attention.reasonRepeat", {
    moves: item.repeat?.count ?? 0,
    start: occurredTime(item.repeat?.start),
    end: occurredTime(item.repeat?.end),
  });
  const state = item.task?.session_state;
  return state ? `${text} · ${sessionStateLabel(t, state)}` : text;
}

function target(item: AttentionItem, firstWorkspaceId?: string): { href: string; key: string } {
  const taskId = item.task?.task_id ?? item.repeat?.taskId;
  if (taskId)
    return {
      href: linkToTask(
        taskId,
        item.task?.session_id ? { sessionId: item.task.session_id } : undefined,
      ),
      key: "sidebar:controlSummary.attention.open",
    };
  return {
    href: firstWorkspaceId
      ? `/workspaces/${encodeURIComponent(firstWorkspaceId)}/coordinator`
      : "/settings",
    key: "sidebar:controlSummary.attention.settings",
  };
}

function subject(t: TFunction, item: AttentionItem): string {
  if (item.scope === "global") return t("sidebar:integratedControl.coordinators");
  return item.task?.title || item.repeat?.title || t("common:unknown");
}

/** The tasks and settings that need a person, filterable by kind. */
export function ControlAttentionList({
  items,
  names,
}: {
  items: AttentionItem[];
  names: Record<string, string>;
}) {
  const { t } = useTranslation();
  const [filter, setFilter] = useState<Filter>("all");
  const counts = countAttention(items);
  const visible = filter === "all" ? items : items.filter((item) => item.kind === filter);
  const firstWorkspaceId = Object.keys(names)[0];
  return (
    <section
      id={ATTENTION_ANCHOR}
      className="scroll-mt-4 space-y-2"
      data-testid="control-attention"
    >
      <div className="flex flex-wrap items-baseline justify-between gap-2">
        <h2 className="text-sm font-semibold">
          {t("sidebar:controlSummary.attention.title", { count: items.length })}
        </h2>
        <ControlFilterChips
          chips={FILTERS.map((value) => ({
            value,
            count: counts[value],
            label: value === "all" ? t("office:all") : t(pillLabelKey(value)),
          }))}
          selected={filter}
          onSelect={setFilter}
          testId="control-attention-filter"
        />
      </div>
      {visible.length === 0 ? (
        <p className="rounded-lg border px-4 py-3 text-sm text-muted-foreground">
          {t("sidebar:controlSummary.attention.empty")}
        </p>
      ) : (
        <div className="overflow-x-auto rounded-lg border">
          <Table className="min-w-[48rem] table-fixed">
            <AttentionTableHead />
            <TableBody>
              {visible.map((item, index) => {
                const link = target(item, firstWorkspaceId);
                const since = item.task?.updated_at ?? item.repeat?.end;
                return (
                  <TableRow
                    key={`${item.kind}:${item.task?.task_id ?? item.repeat?.taskId ?? index}`}
                    data-testid="control-attention-row"
                  >
                    <TableCell>
                      <ControlStatusPill state={item.kind} />
                    </TableCell>
                    <TableCell className="truncate">
                      {item.workspaceId
                        ? (names[item.workspaceId] ?? item.workspaceId)
                        : t("sidebar:controlSummary.attention.allWorkspaces")}
                    </TableCell>
                    <TableCell className="whitespace-normal break-words">
                      {subject(t, item)}
                    </TableCell>
                    <TableCell className="whitespace-normal text-xs text-muted-foreground">
                      {reason(t, item)}
                    </TableCell>
                    <TableCell
                      className={numberCellClass(undefined, "text-xs text-muted-foreground")}
                    >
                      {since ? durationSince(since) : "-"}
                    </TableCell>
                    <TableCell>
                      <Link
                        className="text-sm text-primary underline-offset-4 hover:underline"
                        href={link.href}
                      >
                        {t(link.key)}
                      </Link>
                    </TableCell>
                  </TableRow>
                );
              })}
            </TableBody>
          </Table>
        </div>
      )}
    </section>
  );
}

/** Fixed column widths keep the duration column lined up across filters. */
function AttentionTableHead() {
  const { t } = useTranslation();
  return (
    <>
      <colgroup>
        <col className="w-28" />
        <col className="w-36" />
        <col />
        <col />
        <col className="w-20" />
        <col className="w-28" />
      </colgroup>
      <TableHeader>
        <TableRow>
          <TableHead>{t("sidebar:controlSummary.column.state")}</TableHead>
          <TableHead>{t("sidebar:controlSummary.column.workspace")}</TableHead>
          <TableHead>{t("sidebar:controlSummary.column.task")}</TableHead>
          <TableHead>{t("sidebar:controlSummary.column.reason")}</TableHead>
          <TableHead className="text-right">
            {t("sidebar:controlSummary.column.duration")}
          </TableHead>
          <TableHead>
            <span className="sr-only">{t("sidebar:controlSummary.attention.open")}</span>
          </TableHead>
        </TableRow>
      </TableHeader>
    </>
  );
}
