"use client";

import { useEffect, useMemo, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Drawer, DrawerContent, DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import { IconChevronRight, IconX } from "@tabler/icons-react";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";
import type { TokenUsageMetrics, TokenUsageRow } from "@/lib/types/http";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import TaskLink from "@/components/routing/task-link";
import type { RangeKey } from "./stats-utils";
import { StatValue } from "./stat-value";
import {
  formatMoneySubcents,
  formatStatRate,
  formatUsageCount,
  formatUsageShare,
} from "./stats-format";
import {
  buildTokenUsageDetailsQueries,
  useDetailList,
  type DetailListState,
} from "./token-usage-detail-lists";
import { UsageDetailFields, UsageDetails } from "./token-usage-details";
import {
  TOKEN_USAGE_LIMITATION_TEXT,
  type TokenUsageLimitationKey,
} from "./token-usage-limitations";
import { usageProviderLabel, usageRowLabel, usageTaskDestination } from "./token-usage-metadata";
import { usageCostShare, usageShare } from "./token-usage-series";
import { usageRowColorIndex } from "./token-usage-table";
import type { TokenUsageAggregate, TokenUsageView } from "./token-usage-utils";
import { usageEntryColorClass } from "./usage-entry-colors";

type DetailTitle = { text: string; secondary?: string; colorIndex?: number };

export function TokenUsageDetailPanel({
  workspaceId,
  range,
  rangeStart,
  rangeEnd,
  timezone,
  provider,
  agent,
  totals,
  entryColors,
  row,
  view,
  limitations,
  open,
  onClose,
}: {
  workspaceId: string;
  range: RangeKey;
  rangeStart?: string | null;
  rangeEnd?: string | null;
  timezone: string;
  provider: string;
  agent: string;
  totals: TokenUsageMetrics;
  entryColors: ReadonlyMap<string, number>;
  row: TokenUsageAggregate | null;
  view: TokenUsageView;
  limitations: TokenUsageLimitationKey[];
  open: boolean;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const { isFullDesktop } = useResponsiveBreakpoint();
  const [taskRetry, setTaskRetry] = useState(0);
  const [modelRetry, setModelRetry] = useState(0);
  useDesktopEscape(open && isFullDesktop, onClose);
  const queries = useMemo(
    () =>
      row
        ? buildTokenUsageDetailsQueries({
            row,
            view,
            provider,
            agent,
            timezone,
            rangeStart,
            rangeEnd,
          })
        : {},
    [agent, provider, rangeEnd, rangeStart, row, timezone, view],
  );
  const tasks = useDetailList(
    workspaceId,
    range,
    queries.tasks,
    taskRetry,
    t("stats:couldNotLoadTasks"),
  );
  const models = useDetailList(
    workspaceId,
    range,
    queries.models,
    modelRetry,
    t("stats:couldNotLoadModels"),
  );
  if (!open) return null;
  const title: DetailTitle = row
    ? {
        text: usageRowLabel(row, view, t),
        secondary: view === "models" ? row.secondary : undefined,
        colorIndex: usageRowColorIndex(row, view, entryColors),
      }
    : { text: t("stats:partialData") };
  return (
    <DetailSurface inline={isFullDesktop} title={title} onClose={onClose}>
      {row ? (
        <EntryDetails
          row={row}
          view={view}
          totals={totals}
          tasks={tasks}
          models={models}
          retryTasks={() => setTaskRetry((value) => value + 1)}
          retryModels={() => setModelRetry((value) => value + 1)}
        />
      ) : (
        <LimitationList limitations={limitations} />
      )}
    </DetailSurface>
  );
}

function useDesktopEscape(active: boolean, onClose: () => void) {
  useEffect(() => {
    if (!active) return;
    const handleKeyDown = (event: KeyboardEvent) => {
      // An open menu or tooltip handles Escape first.
      if (event.key !== "Escape" || event.defaultPrevented || isEditableTarget(event.target))
        return;
      event.preventDefault();
      onClose();
    };
    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [active, onClose]);
}

function isEditableTarget(target: EventTarget | null): boolean {
  if (!(target instanceof HTMLElement)) return false;
  return (
    target.isContentEditable ||
    target.closest("input, textarea, select, [contenteditable='true']") !== null
  );
}

function DetailSurface({
  inline,
  title,
  onClose,
  children,
}: {
  inline: boolean;
  title: DetailTitle;
  onClose: () => void;
  children: ReactNode;
}) {
  const { t } = useTranslation();
  const closeButton = (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      aria-label={t("common:close")}
      className="-mr-1.5 shrink-0 cursor-pointer"
      onClick={onClose}
    >
      <IconX aria-hidden="true" />
    </Button>
  );
  if (!inline) {
    return (
      <Drawer open onOpenChange={(next) => !next && onClose()}>
        <DrawerContent
          className="max-h-[92dvh] overflow-hidden p-0"
          data-testid="token-usage-details-sheet"
          // The page returns focus to the control that opened the details.
          onCloseAutoFocus={(event) => event.preventDefault()}
        >
          <DrawerHeader className="flex shrink-0 flex-row items-center justify-between gap-2 px-4 pb-0 pt-2 text-left">
            <DrawerTitle className="min-w-0 text-sm font-semibold">
              <PanelTitle {...title} />
            </DrawerTitle>
            {closeButton}
          </DrawerHeader>
          <div
            className="min-h-0 flex-1 overflow-y-auto px-4 pb-[max(1rem,env(safe-area-inset-bottom))]"
            data-testid="token-usage-details-scroll"
          >
            {children}
          </div>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <aside
      className="sticky top-4 flex max-h-[calc(100dvh-6rem)] min-w-0 flex-col rounded-md border bg-card"
      data-testid="token-usage-details-panel"
      aria-label={title.text}
    >
      <div className="flex items-center justify-between gap-2 px-4 pt-3">
        <h2 className="min-w-0 text-sm font-semibold">
          <PanelTitle {...title} />
        </h2>
        {closeButton}
      </div>
      <div className="min-h-0 overflow-y-auto px-4 pb-4">{children}</div>
    </aside>
  );
}

function PanelTitle({ text, secondary, colorIndex }: DetailTitle) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      {colorIndex !== undefined && (
        <span
          className={`size-2 shrink-0 rounded-[2px] ${usageEntryColorClass(colorIndex)}`}
          aria-hidden="true"
        />
      )}
      <span className="truncate" title={text}>
        {text}
      </span>
      {secondary && (
        <span className="max-w-24 shrink-0 truncate text-xs font-normal text-muted-foreground">
          {secondary}
        </span>
      )}
    </span>
  );
}

function LimitationList({ limitations }: { limitations: TokenUsageLimitationKey[] }) {
  const { t } = useTranslation();
  return (
    <ul className="mt-2 divide-y border-t" data-testid="token-usage-limitation-details">
      {limitations.map((key) => (
        <li key={key} className="py-2.5">
          <p className="text-sm">{t(TOKEN_USAGE_LIMITATION_TEXT[key].title)}</p>
          <p className="mt-0.5 text-xs text-muted-foreground">
            {t(TOKEN_USAGE_LIMITATION_TEXT[key].body)}
          </p>
        </li>
      ))}
    </ul>
  );
}

function EntryDetails({
  row,
  view,
  totals,
  tasks,
  models,
  retryTasks,
  retryModels,
}: {
  row: TokenUsageAggregate;
  view: TokenUsageView;
  totals: TokenUsageMetrics;
  tasks: DetailListState | null;
  models: DetailListState | null;
  retryTasks: () => void;
  retryModels: () => void;
}) {
  const { t } = useTranslation();
  const tokenShare = usageShare(
    usageAmount(row, "total_tokens"),
    usageAmount(totals, "total_tokens"),
  );
  return (
    <div className="space-y-4">
      <div>
        <div className="text-2xl/8 font-semibold tabular-nums">
          <StatValue
            value={formatMoneySubcents(usageAmount(row, "cost_subcents") ?? "", row.currency)}
          />
        </div>
        <p className="text-xs text-muted-foreground" data-testid="token-usage-details-entry-shares">
          {t("stats:entryShares", {
            cost: formatUsageShare(usageCostShare(row, totals)),
            tokens: formatUsageShare(tokenShare),
          })}
        </p>
      </div>
      {view === "models" && <TokenBreakdown row={row} />}
      <DetailList
        title={t("stats:modelsUsed")}
        state={models}
        empty={t("stats:noModelUsage")}
        onRetry={retryModels}
        kind="model"
      />
      <DetailList
        title={t("stats:mostExpensiveTasks")}
        state={tasks}
        empty={t("stats:noTaskUsage")}
        onRetry={retryTasks}
        kind="task"
      />
      <div>
        {view !== "models" && (
          <Disclosure
            label={t("stats:tokenBreakdown")}
            testId="token-usage-details-breakdown-toggle"
          >
            <TokenBreakdown row={row} />
          </Disclosure>
        )}
        <Disclosure
          label={t("stats:usageSourcesAndCoverage")}
          testId="token-usage-details-coverage-toggle"
        >
          <UsageDetails row={row} view={view} />
        </Disclosure>
      </div>
    </div>
  );
}

function Disclosure({
  label,
  children,
  testId,
}: {
  label: string;
  children: ReactNode;
  testId?: string;
}) {
  return (
    <details className="group/disclosure border-t">
      <summary
        data-testid={testId}
        className="flex min-h-9 cursor-pointer list-none items-center gap-1.5 rounded-sm text-xs text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring max-md:min-h-11 pointer-coarse:min-h-11 [&::-webkit-details-marker]:hidden"
      >
        <IconChevronRight
          className="size-3.5 shrink-0 transition-transform group-open/disclosure:rotate-90"
          aria-hidden="true"
        />
        {label}
      </summary>
      <div className="pb-3">{children}</div>
    </details>
  );
}

const TOKEN_FIELDS = [
  ["inputTokens", "input_tokens"],
  ["outputTokens", "output_tokens"],
  ["cacheReadTokens", "cache_read_tokens"],
  ["cacheWriteTokens", "cache_write_tokens"],
  ["reasoningTokens", "reasoning_tokens"],
  ["totalTokens", "total_tokens"],
  ["sourceTotalTokens", "source_total_tokens"],
  ["totalTurns", "turns"],
] as const;

function TokenBreakdown({ row }: { row: TokenUsageAggregate }) {
  const { t } = useTranslation();
  const rate = formatStatRate(row.effective_cost_per_million, row.currency);
  return (
    <section
      aria-label={t("stats:tokenBreakdown")}
      className="border-t"
      data-testid="token-usage-details-token-breakdown"
    >
      <UsageDetailFields
        fields={[
          [
            t("stats:costPerMillion"),
            <StatValue key="rate" value={rate} />,
            "token-usage-details-cost-per-million",
          ],
          ...TOKEN_FIELDS.map(([label, key]): [string, ReactNode, string] => [
            t(`stats:${label}`),
            <StatValue key={key} value={formatUsageCount(usageAmount(row, key))} />,
            `token-usage-details-field-${key}`,
          ]),
        ]}
      />
    </section>
  );
}

function DetailList({
  title,
  state,
  empty,
  onRetry,
  kind,
}: {
  title: string;
  state: DetailListState | null;
  empty: string;
  onRetry: () => void;
  kind: "task" | "model";
}) {
  const { t } = useTranslation();
  if (!state) return null;
  return (
    <section
      aria-label={title}
      data-testid={kind === "model" ? "token-usage-details-models" : "token-usage-details-tasks"}
    >
      <h3 className="mb-1 text-sm font-semibold">{title}</h3>
      {state.status === "loading" && (
        <p className="py-1.5 text-xs text-muted-foreground" role="status">
          {t("common:loading")}
        </p>
      )}
      {state.status === "error" && (
        <div className="space-y-2 text-xs text-muted-foreground">
          <p role="status">{state.message}</p>
          {state.retryable && (
            <Button type="button" variant="outline" className="cursor-pointer" onClick={onRetry}>
              {t("stats:retry")}
            </Button>
          )}
        </div>
      )}
      {state.status === "ready" && state.rows.length === 0 && (
        <p className="py-1.5 text-xs text-muted-foreground">{empty}</p>
      )}
      {state.status === "ready" && state.rows.length > 0 && (
        <ul className="divide-y text-xs">
          {state.rows.map((item) => (
            <DetailListRow key={item.key} row={item} kind={kind} />
          ))}
        </ul>
      )}
    </section>
  );
}

function DetailListRow({ row, kind }: { row: TokenUsageRow; kind: "task" | "model" }) {
  const { t } = useTranslation();
  const label = kind === "task" ? taskUsageLabel(row, t) : row.model || t("common:unknown");
  const destination =
    kind === "task" ? usageTaskDestination(row as TokenUsageAggregate, "tasks") : null;
  return (
    <li
      className="flex min-h-8 min-w-0 max-md:min-h-11 items-center justify-between gap-3"
      data-testid={
        kind === "task" ? "token-usage-details-task-row" : "token-usage-details-model-row"
      }
    >
      {destination ? (
        <TaskLink
          {...destination}
          title={label}
          className="min-w-0 cursor-pointer truncate py-2 underline-offset-2 hover:underline max-md:py-3.5 pointer-coarse:py-3.5"
        >
          {label}
        </TaskLink>
      ) : (
        <span className="flex min-w-0 gap-2 py-2">
          <span className="truncate" title={label}>
            {label}
          </span>
          {kind === "model" && (
            <span className="shrink-0 text-muted-foreground">
              {usageProviderLabel(row.provider, t)}
            </span>
          )}
        </span>
      )}
      <StatValue
        value={formatMoneySubcents(usageAmount(row, "cost_subcents") ?? "", row.currency)}
        className="shrink-0 tabular-nums"
      />
    </li>
  );
}

function taskUsageLabel(row: TokenUsageRow, t: (key: string) => string) {
  if (row.task_available === false) return t("stats:deletedTask");
  return row.task_title || row.task_id || t("stats:unallocatedUsage");
}
