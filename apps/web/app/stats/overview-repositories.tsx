"use client";

import { Button } from "@kandev/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { useMemo, useState } from "react";
import { useTranslation } from "react-i18next";
import type {
  GitStatsDTO,
  GlobalStatsDTO,
  TaskStatsDTO,
  TokenUsageResponse,
} from "@/lib/types/http";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";
import { formatMoneySubcents, formatStatCount, formatStatDuration } from "./stats-format";
import { StatValue } from "./stat-value";
import type { SectionStatus } from "./stats-data";

type SortDirection = "asc" | "desc";

function RetryNotice({
  message,
  onRetry,
  retrying,
  visibleMessage = true,
  id,
}: {
  message: string;
  onRetry?: () => void;
  retrying?: boolean;
  visibleMessage?: boolean;
  id?: string;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col items-start gap-2 text-xs text-destructive" role="status" id={id}>
      <span className={visibleMessage ? "w-full min-w-0 whitespace-normal break-words" : "sr-only"}>
        {message}
      </span>
      {onRetry && (
        <Button
          type="button"
          size="sm"
          variant="outline"
          className="min-h-11 px-3 text-xs [@media(pointer:fine)]:h-7 [@media(pointer:fine)]:min-h-7"
          onClick={onRetry}
          disabled={retrying}
          aria-label={t("stats:retry")}
          aria-describedby={id}
        >
          {t("stats:retry")}
        </Button>
      )}
    </div>
  );
}

function TotalItem({
  label,
  children,
  detail,
  testId,
}: {
  label: string;
  children: React.ReactNode;
  detail?: React.ReactNode;
  testId?: string;
}) {
  return (
    <div
      className="min-w-0 px-3 py-2 first:pl-0 xl:border-l xl:first:border-l-0"
      data-testid={testId}
    >
      <div className="text-[11px] font-medium text-muted-foreground">{label}</div>
      <div className="mt-1 truncate text-lg font-semibold tabular-nums">{children}</div>
      {detail && <div className="mt-1 text-[11px] text-muted-foreground">{detail}</div>}
    </div>
  );
}

function sectionData<T>(status: SectionStatus<T>): T | undefined {
  if (status.kind === "ready") return status.data;
  if (status.kind === "error") return status.data;
  return undefined;
}

function usageIsPreparing(report: TokenUsageResponse): boolean {
  return (
    !report.projection_generation &&
    (report.projection_status === "preparing" || report.projection_pending === true)
  );
}

export function OverviewTotals({
  global,
  git,
  usage,
  onRetryGlobal,
  onRetryGit,
  onRetryUsage,
}: {
  global: SectionStatus<GlobalStatsDTO>;
  git: SectionStatus<GitStatsDTO>;
  usage: SectionStatus<TokenUsageResponse | null>;
  onRetryGlobal: () => void;
  onRetryGit: () => void;
  onRetryUsage: () => void;
}) {
  const { t } = useTranslation();
  const globalData = sectionData(global);
  const gitData = sectionData(git);
  const usageData = sectionData(usage);
  const money = usageData
    ? formatMoneySubcents(
        usageAmount(usageData.totals, "cost_subcents") ?? "",
        usageData.totals.currency,
      )
    : null;
  const showUsage = usage.kind !== "ready" || usage.data !== null;

  if (global.kind === "loading") return <OverviewTotalsSkeleton />;
  if (!globalData) return <OverviewTotalsError status={global} onRetry={onRetryGlobal} />;

  return (
    <Card className="rounded-sm" data-testid="stats-overview-totals">
      <CardHeader className="pb-2">
        <CardTitle className="text-sm font-medium text-muted-foreground">
          {t("stats:totals")}
        </CardTitle>
      </CardHeader>
      <CardContent>
        <div
          className={`grid grid-cols-2 gap-x-3 gap-y-2 ${showUsage ? "md:grid-cols-3 xl:grid-cols-5" : "md:grid-cols-3 xl:grid-cols-4"}`}
        >
          <TotalItem label={t("stats:completedTasksOfTotal")}>
            <StatValue value={formatStatCount(globalData.completed_tasks)} />
            <span className="text-muted-foreground"> / </span>
            <StatValue value={formatStatCount(globalData.total_tasks)} />
          </TotalItem>
          <TotalItem label={t("stats:agentTime")}>
            <StatValue value={formatStatDuration(globalData.total_duration_ms)} />
          </TotalItem>
          {showUsage && (
            <UsageCostTotal usage={usage} data={usageData} money={money} onRetry={onRetryUsage} />
          )}
          <CodeChangesTotal git={git} data={gitData} onRetry={onRetryGit} />
          <TotalItem label={t("stats:sessions")}>
            <StatValue value={formatStatCount(globalData.total_sessions)} />
          </TotalItem>
        </div>
        {global.kind === "error" && (
          <div className="mt-3">
            <RetryNotice
              message={global.message}
              onRetry={onRetryGlobal}
              retrying={global.retrying}
            />
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function OverviewTotalsSkeleton() {
  return (
    <div className="grid grid-cols-2 gap-3 rounded-sm border bg-card p-4 md:grid-cols-3 xl:grid-cols-5">
      {[...Array(5)].map((_, index) => (
        <div key={index} className="space-y-2">
          <div className="h-3 w-20 animate-pulse rounded bg-muted" />
          <div className="h-6 w-24 animate-pulse rounded bg-muted" />
        </div>
      ))}
    </div>
  );
}

function OverviewTotalsError({
  status,
  onRetry,
}: {
  status: SectionStatus<GlobalStatsDTO>;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  const message = status.kind === "error" ? status.message : t("stats:failedToLoadSection");
  const retrying = status.kind === "error" && status.retrying;
  return (
    <Card className="rounded-sm">
      <CardContent className="p-4">
        <RetryNotice message={message} onRetry={onRetry} retrying={retrying} />
      </CardContent>
    </Card>
  );
}

function UsageCostTotal({
  usage,
  data,
  money,
  onRetry,
}: {
  usage: SectionStatus<TokenUsageResponse | null>;
  data: TokenUsageResponse | null | undefined;
  money: ReturnType<typeof formatMoneySubcents> | null;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  return (
    <TotalItem
      label={t("stats:cost")}
      testId="stats-overview-cost-total"
      detail={
        usage.kind === "error" ? (
          <RetryNotice
            message={usage.message}
            onRetry={usage.retryable ? onRetry : undefined}
            retrying={usage.retrying}
            visibleMessage={!usage.retryable}
            id="stats-overview-cost-error"
          />
        ) : undefined
      }
    >
      <UsageCostValue usage={usage} data={data} money={money} />
    </TotalItem>
  );
}

function UsageCostValue({
  usage,
  data,
  money,
}: {
  usage: SectionStatus<TokenUsageResponse | null>;
  data: TokenUsageResponse | null | undefined;
  money: ReturnType<typeof formatMoneySubcents> | null;
}) {
  const { t } = useTranslation();
  if (usage.kind === "loading" || (data && usageIsPreparing(data))) {
    return (
      <span className="text-sm font-normal text-muted-foreground">
        {t("stats:preparingUsageHistory")}
      </span>
    );
  }
  if (usage.kind === "error" && !data) {
    return <StatValue value={formatMoneySubcents("", "")} />;
  }
  return <StatValue value={money ?? formatMoneySubcents("", "")} />;
}

function CodeChangesTotal({
  git,
  data,
  onRetry,
}: {
  git: SectionStatus<GitStatsDTO>;
  data: GitStatsDTO | undefined;
  onRetry: () => void;
}) {
  const { t } = useTranslation();
  return (
    <TotalItem
      label={t("stats:codeChanges")}
      detail={
        git.kind === "error" ? (
          <RetryNotice
            message={git.message}
            onRetry={git.retryable ? onRetry : undefined}
            retrying={git.retrying}
          />
        ) : undefined
      }
    >
      <CodeChangesValue git={git} data={data} />
    </TotalItem>
  );
}

function CodeChangesValue({
  git,
  data,
}: {
  git: SectionStatus<GitStatsDTO>;
  data: GitStatsDTO | undefined;
}) {
  const { t } = useTranslation();
  if (data) {
    return (
      <span className="whitespace-nowrap text-base">
        <span className="text-emerald-600 dark:text-emerald-400">+</span>
        <StatValue value={formatStatCount(data.total_insertions)} />
        <span className="ml-2 text-red-600 dark:text-red-400">−</span>
        <StatValue value={formatStatCount(data.total_deletions)} />
      </span>
    );
  }
  const label = git.kind === "loading" ? t("stats:loadingStats") : t("common:unavailable");
  return <span className="text-sm font-normal text-muted-foreground">{label}</span>;
}

export { RepositoriesTable } from "./overview-repository-table";

export function TasksByTime({ tasks }: { tasks: TaskStatsDTO[] }) {
  const { t } = useTranslation();
  const [direction, setDirection] = useState<SortDirection>("desc");
  const sorted = useMemo(
    () =>
      [...tasks]
        .filter((task) => task.active_duration_ms > 0)
        .sort((left, right) =>
          direction === "desc"
            ? right.active_duration_ms - left.active_duration_ms
            : left.active_duration_ms - right.active_duration_ms,
        )
        .slice(0, 5),
    [direction, tasks],
  );

  return (
    <div className="space-y-3" data-testid="stats-tasks-by-time">
      <div className="flex gap-2" role="group" aria-label={t("stats:taskTimeOrder")}>
        <Button
          type="button"
          size="sm"
          variant={direction === "desc" ? "secondary" : "outline"}
          className="min-h-11 [@media(pointer:fine)]:h-8 [@media(pointer:fine)]:min-h-8"
          aria-pressed={direction === "desc"}
          onClick={() => setDirection("desc")}
        >
          {t("stats:longest")}
        </Button>
        <Button
          type="button"
          size="sm"
          variant={direction === "asc" ? "secondary" : "outline"}
          className="min-h-11 [@media(pointer:fine)]:h-8 [@media(pointer:fine)]:min-h-8"
          aria-pressed={direction === "asc"}
          onClick={() => setDirection("asc")}
        >
          {t("stats:quickest")}
        </Button>
      </div>
      {sorted.length === 0 ? (
        <p className="py-2 text-sm text-muted-foreground">{t("stats:noTaskTimeDataYet")}</p>
      ) : (
        <ol className="space-y-3">
          {sorted.map((task, index) => (
            <li key={task.task_id} className="flex min-w-0 items-center gap-3">
              <span className="w-4 shrink-0 text-xs text-muted-foreground">{index + 1}.</span>
              <div className="min-w-0 flex-1">
                <div className="truncate text-sm font-medium" title={task.task_title}>
                  {task.task_title}
                </div>
                <div className="text-xs text-muted-foreground">
                  {t("stats:turnsMessagesMiddot", {
                    turns: task.turn_count,
                    messages: task.message_count,
                  })}
                </div>
              </div>
              <div className="shrink-0 text-right text-sm font-medium tabular-nums">
                {formatStatDuration(task.active_duration_ms).exact}
              </div>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}
