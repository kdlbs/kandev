"use client";

import { useEffect, useMemo, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { Drawer, DrawerContent, DrawerHeader, DrawerTitle } from "@kandev/ui/drawer";
import { IconX } from "@tabler/icons-react";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";
import { intlLocale } from "@/lib/i18n/formats";
import {
  fetchTokenUsage,
  type TokenUsageGroup,
  type TokenUsageQuery,
} from "@/lib/api/domains/stats-api";
import type { TokenUsageMetrics, TokenUsageRow } from "@/lib/types/http";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import TaskLink from "@/components/routing/task-link";
import type { RangeKey } from "./stats-utils";
import { UsageDetails } from "./token-usage-details";
import {
  formatCost,
  formatRate,
  formatTokens,
  type TokenUsageAggregate,
  type TokenUsageView,
} from "./token-usage-utils";
import { usageAgentFilterValue } from "./usage-agent-names";
import { usageTaskDestination } from "./token-usage-metadata";
import type { TokenUsageLimitationKey } from "./token-usage-limitations";
import { usageEntryColorClass } from "./usage-entry-colors";
import { tokenUsageAgentEntryKey, tokenUsageEntryKey, usageShare } from "./token-usage-series";

type DetailsQuery = { group: TokenUsageGroup; query: TokenUsageQuery };
type DetailsQueries = { tasks?: DetailsQuery; models?: DetailsQuery };

export function buildTokenUsageDetailsQueries(
  row: TokenUsageAggregate,
  view: TokenUsageView,
  provider: string,
  agent: string,
  timezone: string,
): DetailsQueries {
  const filters = {
    ...(provider !== "all" && { provider }),
    ...(agent !== "all" && { agent }),
    timezone,
    split: "none" as const,
    sortBy: "cost_subcents",
    sortDirection: "desc" as const,
    limit: 5,
    offset: 0,
  };
  const period = periodQuery(row.period, view, timezone);
  if (view === "models") {
    return {
      tasks: {
        group: "task",
        query: { ...filters, model: row.model, provider: row.provider || filters.provider },
      },
    };
  }
  if (view === "agents") {
    const agentFilter = usageAgentFilterValue(row.agent);
    return {
      tasks: { group: "task", query: { ...filters, agent: agentFilter } },
      models: { group: "model", query: { ...filters, agent: agentFilter } },
    };
  }
  if (view === "tasks") {
    return row.task_id
      ? { models: { group: "model", query: { ...filters, taskId: row.task_id } } }
      : {};
  }
  if (view === "sessions") {
    return row.session_id
      ? { models: { group: "model", query: { ...filters, sessionId: row.session_id } } }
      : {};
  }
  return {
    tasks: { group: "task", query: { ...filters, ...period } },
    models: { group: "model", query: { ...filters, ...period } },
  };
}

function periodQuery(
  period: string,
  view: TokenUsageView,
  timezone: string,
): Pick<TokenUsageQuery, "start" | "end"> {
  if (view !== "daily" && view !== "monthly") return {};
  const startDate = view === "monthly" ? `${period.slice(0, 7)}-01` : period.slice(0, 10);
  const nextDate = nextPeriodDate(startDate, view === "monthly");
  return { start: localMidnight(startDate, timezone), end: localMidnight(nextDate, timezone) };
}

function nextPeriodDate(date: string, month: boolean): string {
  const [year, value, day] = date.split("-").map(Number);
  return month
    ? new Date(Date.UTC(year!, value!, 1)).toISOString().slice(0, 10)
    : new Date(Date.UTC(year!, value! - 1, day! + 1)).toISOString().slice(0, 10);
}

function localMidnight(date: string, timezone: string): string {
  const target = Date.parse(`${date}T00:00:00Z`);
  // i18n-exempt: these parts are used to resolve local midnight, not displayed.
  const format = new Intl.DateTimeFormat("en-US", {
    timeZone: timezone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hourCycle: "h23",
  });
  let instant = target;
  for (let attempt = 0; attempt < 3; attempt += 1) {
    const parts = Object.fromEntries(
      format.formatToParts(new Date(instant)).map(({ type, value }) => [type, value]),
    );
    const localAsUtc = Date.UTC(
      Number(parts.year),
      Number(parts.month) - 1,
      Number(parts.day),
      Number(parts.hour),
      Number(parts.minute),
      Number(parts.second),
    );
    const next = target - (localAsUtc - instant);
    if (next === instant) break;
    instant = next;
  }
  return new Date(instant).toISOString();
}

type DetailListState =
  | { status: "loading" }
  | { status: "ready"; rows: TokenUsageRow[] }
  | { status: "error"; message: string; retryable: boolean };

function useDetailList(
  workspaceId: string,
  range: RangeKey,
  detail: DetailsQuery | undefined,
  retry: number,
): DetailListState | null {
  const { t } = useTranslation();
  const key = detail ? JSON.stringify([workspaceId, range, detail, retry]) : "";
  const [saved, setSaved] = useState<{ key: string; state: DetailListState } | null>(null);
  useEffect(() => {
    if (!detail) {
      setSaved(null);
      return;
    }
    const controller = new AbortController();
    setSaved({ key, state: { status: "loading" } });
    fetchTokenUsage(
      workspaceId,
      { cache: "no-store", init: { signal: controller.signal } },
      range,
      detail.group,
      detail.query,
    )
      .then((response) => {
        if (!controller.signal.aborted)
          setSaved({ key, state: { status: "ready", rows: response.rows } });
      })
      .catch((error: unknown) => {
        if (controller.signal.aborted) return;
        const status = (error as { status?: number } | null)?.status;
        const denied = status === 401 || status === 403 || status === 404;
        setSaved({
          key,
          state: {
            status: "error",
            message: denied ? t("stats:statsAccessDenied") : t("stats:failedToLoadTokenUsage"),
            retryable: !denied,
          },
        });
      });
    return () => controller.abort();
  }, [detail, key, range, t, workspaceId]);
  if (!detail) return null;
  if (saved?.key !== key) return { status: "loading" };
  return saved.state;
}

export function TokenUsageDetailPanel({
  workspaceId,
  range,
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
  returnFocus,
}: {
  workspaceId: string;
  range: RangeKey;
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
  returnFocus: () => void;
}) {
  const { t } = useTranslation();
  const { isMobile } = useResponsiveBreakpoint();
  const [taskRetry, setTaskRetry] = useState(0);
  const [modelRetry, setModelRetry] = useState(0);
  useDesktopEscape(open, isMobile, onClose);
  const queries = useMemo(
    () => (row ? buildTokenUsageDetailsQueries(row, view, provider, agent, timezone) : {}),
    [agent, provider, row, timezone, view],
  );
  const taskState = useDetailList(workspaceId, range, queries.tasks, taskRetry);
  const modelState = useDetailList(workspaceId, range, queries.models, modelRetry);
  const title = row ? row.label : t("stats:partialData");
  const content = (
    <DetailContent
      row={row}
      view={view}
      totals={totals}
      limitations={limitations}
      tasks={taskState}
      models={modelState}
      retryTasks={() => setTaskRetry((value) => value + 1)}
      retryModels={() => setModelRetry((value) => value + 1)}
      title={title}
    />
  );
  if (!open) return null;
  return (
    <DetailSurface
      isMobile={isMobile}
      title={title}
      colorIndex={colorIndexFor(row, view, entryColors)}
      closeLabel={t("common:close")}
      onClose={onClose}
      returnFocus={returnFocus}
    >
      {content}
    </DetailSurface>
  );
}

function useDesktopEscape(open: boolean, isMobile: boolean, onClose: () => void) {
  useEffect(() => {
    if (!open || isMobile) return;
    const handleKeyDown = (event: KeyboardEvent) => {
      if (event.key !== "Escape") return;
      event.preventDefault();
      onClose();
    };
    document.addEventListener("keydown", handleKeyDown);
    return () => document.removeEventListener("keydown", handleKeyDown);
  }, [isMobile, onClose, open]);
}

function DetailSurface({
  isMobile,
  title,
  colorIndex,
  closeLabel,
  onClose,
  returnFocus,
  children,
}: {
  isMobile: boolean;
  title: string;
  colorIndex?: number;
  closeLabel: string;
  onClose: () => void;
  returnFocus: () => void;
  children: ReactNode;
}) {
  if (isMobile) {
    return (
      <Drawer open onOpenChange={(next) => !next && onClose()}>
        <DrawerContent
          className="max-h-[92dvh] overflow-hidden p-0"
          data-testid="token-usage-details-sheet"
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            returnFocus();
          }}
        >
          <DetailHeader
            title={title}
            colorIndex={colorIndex}
            closeLabel={closeLabel}
            onClose={onClose}
            mobile
          />
          <div
            className="min-h-0 flex-1 overflow-y-auto p-4 pb-[max(1rem,env(safe-area-inset-bottom))]"
            data-testid="token-usage-details-scroll"
          >
            {children}
          </div>
        </DrawerContent>
      </Drawer>
    );
  }
  return (
    <aside className="min-w-0 rounded-sm border bg-card" data-testid="token-usage-details-panel">
      <DetailHeader
        title={title}
        colorIndex={colorIndex}
        closeLabel={closeLabel}
        onClose={onClose}
      />
      <div className="max-h-[calc(100dvh-14rem)] overflow-y-auto p-4">{children}</div>
    </aside>
  );
}

function DetailHeader({
  title,
  colorIndex,
  closeLabel,
  onClose,
  mobile = false,
}: {
  title: string;
  colorIndex?: number;
  closeLabel: string;
  onClose: () => void;
  mobile?: boolean;
}) {
  const heading = <PanelTitle title={title} colorIndex={colorIndex} />;
  const button = (
    <Button
      type="button"
      variant="ghost"
      size="icon"
      aria-label={closeLabel}
      className={mobile ? "size-11 shrink-0" : "size-11 shrink-0 md:size-8"}
      onClick={onClose}
    >
      <IconX aria-hidden="true" />
    </Button>
  );
  if (mobile) {
    return (
      <DrawerHeader className="flex shrink-0 flex-row items-center justify-between border-b text-left">
        <DrawerTitle className="flex min-w-0 items-center gap-2 truncate">{heading}</DrawerTitle>
        {button}
      </DrawerHeader>
    );
  }
  return (
    <div className="flex items-center justify-between gap-2 border-b p-3">
      <h2 className="min-w-0 truncate text-sm font-medium">{heading}</h2>
      {button}
    </div>
  );
}

function colorIndexFor(
  row: TokenUsageAggregate | null,
  view: TokenUsageView,
  colors: ReadonlyMap<string, number>,
) {
  if (!row) return undefined;
  if (view === "agents") return colors.get(tokenUsageAgentEntryKey(row.agent));
  return view === "models" ? colors.get(tokenUsageEntryKey(row)) : undefined;
}

function PanelTitle({ title, colorIndex }: { title: string; colorIndex?: number }) {
  return (
    <span className="flex min-w-0 items-center gap-2">
      {colorIndex !== undefined && (
        <span
          className={`size-2.5 shrink-0 rounded-sm ${usageEntryColorClass(colorIndex)}`}
          aria-hidden="true"
        />
      )}
      <span className="truncate">{title}</span>
    </span>
  );
}

function DetailContent({
  row,
  view,
  totals,
  limitations,
  tasks,
  models,
  retryTasks,
  retryModels,
  title,
}: {
  row: TokenUsageAggregate | null;
  view: TokenUsageView;
  totals: TokenUsageMetrics;
  limitations: TokenUsageLimitationKey[];
  tasks: DetailListState | null;
  models: DetailListState | null;
  retryTasks: () => void;
  retryModels: () => void;
  title: string;
}) {
  const { t } = useTranslation();
  const unavailable = t("common:unavailable");
  if (!row) {
    return (
      <ul className="space-y-2 text-sm" data-testid="token-usage-limitation-details">
        {limitations.map((key) => (
          <li key={key}>{t(key)}</li>
        ))}
      </ul>
    );
  }
  const costShare =
    row.currency && row.currency !== "mixed" && row.currency === totals.currency
      ? usageShare(usageAmount(row, "cost_subcents"), usageAmount(totals, "cost_subcents"))
      : null;
  const tokenShare = usageShare(
    usageAmount(row, "total_tokens"),
    usageAmount(totals, "total_tokens"),
  );
  return (
    <div className="space-y-4">
      <dl className="grid grid-cols-2 gap-3 text-xs">
        <DetailMetric
          label={t("stats:cost")}
          value={formatCost(usageAmount(row, "cost_subcents"), row.currency, unavailable)}
        />
        <DetailMetric label={t("stats:costShare")} value={formatShare(costShare, unavailable)} />
        <DetailMetric label={t("stats:tokenShare")} value={formatShare(tokenShare, unavailable)} />
        <DetailMetric
          label={t("stats:totalTokens")}
          value={formatTokens(usageAmount(row, "total_tokens"), unavailable)}
        />
        <DetailMetric
          label={t("stats:effectiveRate")}
          value={formatRate(row.effective_cost_per_million, row.currency, unavailable, t)}
        />
      </dl>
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
      <TokenBreakdown row={row} unavailable={unavailable} />
      <details className="border-t pt-3">
        <summary className="min-h-11 cursor-pointer text-sm">
          {t("stats:usageSourcesAndCoverage")}
        </summary>
        <UsageDetails row={row} view={view} showLink mode="sources" />
      </details>
      <span className="sr-only">{title}</span>
    </div>
  );
}

function formatShare(value: number | null, unavailable: string) {
  return value === null
    ? unavailable
    : new Intl.NumberFormat(intlLocale(), { style: "percent", maximumFractionDigits: 1 }).format(
        value,
      );
}

function TokenBreakdown({ row, unavailable }: { row: TokenUsageAggregate; unavailable: string }) {
  const { t } = useTranslation();
  const metrics = [
    ["inputTokens", "input_tokens"],
    ["outputTokens", "output_tokens"],
    ["cacheReadTokens", "cache_read_tokens"],
    ["cacheWriteTokens", "cache_write_tokens"],
    ["reasoningTokens", "reasoning_tokens"],
    ["totalTokens", "total_tokens"],
    ["sourceTotalTokens", "source_total_tokens"],
    ["totalTurns", "turns"],
  ] as const;
  return (
    <section className="space-y-2" aria-label={t("stats:tokenBreakdown")}>
      <h3 className="text-xs font-medium text-muted-foreground">{t("stats:tokenBreakdown")}</h3>
      <dl className="grid grid-cols-2 gap-3 text-xs">
        {metrics.map(([label, key]) => (
          <DetailMetric
            key={key}
            label={t(`stats:${label}`)}
            value={formatTokens(usageAmount(row, key), unavailable)}
          />
        ))}
      </dl>
    </section>
  );
}

function DetailMetric({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="mt-1 break-words font-medium tabular-nums">{value}</dd>
    </div>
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
  if (!state) return null;
  return (
    <section className="space-y-2" aria-label={title}>
      <h3 className="text-xs font-medium text-muted-foreground">{title}</h3>
      <DetailListBody state={state} empty={empty} onRetry={onRetry} kind={kind} />
    </section>
  );
}

function DetailListBody({
  state,
  empty,
  onRetry,
  kind,
}: {
  state: DetailListState;
  empty: string;
  onRetry: () => void;
  kind: "task" | "model";
}) {
  const { t } = useTranslation();
  if (state.status === "loading") {
    return (
      <p className="text-xs text-muted-foreground" role="status">
        {t("common:loading")}
      </p>
    );
  }
  if (state.status === "error") {
    return (
      <div className="space-y-2 text-xs">
        <p role="status">{state.message}</p>
        {state.retryable && (
          <Button type="button" variant="outline" className="min-h-11" onClick={onRetry}>
            {t("stats:retry")}
          </Button>
        )}
      </div>
    );
  }
  if (state.rows.length > 0) {
    return (
      <ul className="space-y-1 text-xs">
        {state.rows.map((item) => (
          <DetailListRow key={item.key} row={item} kind={kind} />
        ))}
      </ul>
    );
  }
  return <p className="text-xs text-muted-foreground">{empty}</p>;
}

function DetailListRow({ row, kind }: { row: TokenUsageRow; kind: "task" | "model" }) {
  const { t } = useTranslation();
  let label: string;
  let text: ReactNode;
  if (kind === "task") {
    label = taskUsageLabel(row, t);
    const destination = usageTaskDestination(row as TokenUsageAggregate, "tasks");
    text = destination ? (
      <TaskLink {...destination} className="underline">
        {label}
      </TaskLink>
    ) : (
      label
    );
  } else {
    label = [row.model || t("common:unknown"), row.provider].filter(Boolean).join(" · ");
    text = label;
  }
  return (
    <li className="flex min-w-0 items-start justify-between gap-2">
      <span className="min-w-0 break-words">{text}</span>
      <span className="shrink-0 tabular-nums">
        {formatCost(usageAmount(row, "cost_subcents"), row.currency, t("common:unavailable"))}
      </span>
    </li>
  );
}

function taskUsageLabel(row: TokenUsageRow, t: (key: string) => string) {
  if (row.task_available === false) return t("stats:deletedTask");
  return row.task_title || row.task_id || t("stats:unallocatedUsage");
}
