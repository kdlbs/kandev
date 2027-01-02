"use client";

import { Button } from "@kandev/ui/button";
import { useTranslation } from "react-i18next";
import type { GitStatsDTO, GlobalStatsDTO, TokenUsageResponse } from "@/lib/types/http";
import { formatNumber } from "@/lib/i18n/formats";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";
import { LinesChanged } from "./lines-changed";
import {
  formatMoneySubcents,
  formatStatCount,
  formatStatDuration,
  formatUsageCount,
} from "./stats-format";
import { StatValue } from "./stat-value";
import type { SectionStatus } from "./stats-data";
import { StatsTotal, StatsTotals } from "./stats-section";
import { OverviewTotalsSkeleton } from "./stats-skeletons";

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
          variant="outline"
          className="cursor-pointer text-foreground"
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

  return (
    <div className="space-y-2">
      <OverviewTotalsGrid
        globalData={globalData}
        git={git}
        gitData={gitData}
        usage={usage}
        usageData={usageData}
        money={money}
        showUsage={showUsage}
        onRetryUsage={onRetryUsage}
        onRetryGit={onRetryGit}
      />
      {global.kind === "error" && (
        <RetryNotice message={global.message} onRetry={onRetryGlobal} retrying={global.retrying} />
      )}
    </div>
  );
}

function OverviewTotalsGrid({
  globalData,
  git,
  gitData,
  usage,
  usageData,
  money,
  showUsage,
  onRetryUsage,
  onRetryGit,
}: {
  globalData?: GlobalStatsDTO;
  git: SectionStatus<GitStatsDTO>;
  gitData?: GitStatsDTO;
  usage: SectionStatus<TokenUsageResponse | null>;
  usageData: TokenUsageResponse | null | undefined;
  money: ReturnType<typeof formatMoneySubcents> | null;
  showUsage: boolean;
  onRetryUsage: () => void;
  onRetryGit: () => void;
}) {
  const { t } = useTranslation();
  const turnsPerSession = globalData
    ? globalData.total_turns / Math.max(globalData.total_sessions, 1)
    : 0;
  const unavailable = t("common:unavailable");
  return (
    <StatsTotals
      testId="stats-overview-totals"
      label={t("stats:totals")}
      className={
        showUsage
          ? "md:grid-cols-3 xl:grid-cols-5 md:max-xl:[&>:last-child]:col-span-2"
          : "md:grid-cols-4"
      }
    >
      <StatsTotal
        label={t("stats:completedTasksOfTotal")}
        detail={
          globalData
            ? [
                t("stats:ofTotal", { total: formatStatCount(globalData.total_tasks).exact }),
                t("stats:inProgressCount", { count: globalData.in_progress_tasks }),
              ].join(" · ")
            : undefined
        }
      >
        {globalData ? (
          <StatValue value={formatStatCount(globalData.completed_tasks)} />
        ) : (
          <UnavailableTotal value={unavailable} />
        )}
      </StatsTotal>
      <StatsTotal
        label={t("stats:agentTime")}
        detail={
          globalData &&
          globalData.avg_duration_ms_per_task > 0 &&
          t("stats:durationPerTask", {
            duration: formatStatDuration(globalData.avg_duration_ms_per_task).short,
          })
        }
      >
        {globalData ? (
          <StatValue value={formatStatDuration(globalData.total_duration_ms)} />
        ) : (
          <UnavailableTotal value={unavailable} />
        )}
      </StatsTotal>
      {showUsage && (
        <UsageCostTotal usage={usage} data={usageData} money={money} onRetry={onRetryUsage} />
      )}
      <CodeChangesTotal git={git} data={gitData} onRetry={onRetryGit} />
      <StatsTotal
        label={t("stats:sessions")}
        detail={
          globalData &&
          globalData.total_sessions > 0 &&
          t("stats:turnsEach", {
            turns: formatNumber(turnsPerSession, { maximumFractionDigits: 1 }),
          })
        }
      >
        {globalData ? (
          <StatValue value={formatStatCount(globalData.total_sessions)} />
        ) : (
          <UnavailableTotal value={unavailable} />
        )}
      </StatsTotal>
    </StatsTotals>
  );
}

function UnavailableTotal({ value }: { value: string }) {
  return <span className="text-sm font-normal text-muted-foreground">{value}</span>;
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
    <StatsTotal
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
        ) : (
          usageTokensDetail(data, t)
        )
      }
    >
      <UsageCostValue usage={usage} data={data} money={money} />
    </StatsTotal>
  );
}

function usageTokensDetail(
  data: TokenUsageResponse | null | undefined,
  t: (key: string, options?: Record<string, unknown>) => string,
): string | undefined {
  if (!data || usageIsPreparing(data)) return undefined;
  const tokens = usageAmount(data.totals, "total_tokens");
  return tokens === null
    ? undefined
    : t("stats:tokensAmount", { amount: formatUsageCount(tokens).short });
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
    <StatsTotal
      label={t("stats:codeChanges")}
      detail={
        <>
          {data && (
            <span className="inline-flex flex-wrap gap-x-1.5">
              <LinesChanged insertions={data.total_insertions} deletions={data.total_deletions} />
              {t("stats:linesUnit")}
            </span>
          )}
          {git.kind === "error" && (
            <RetryNotice
              message={git.message}
              onRetry={git.retryable ? onRetry : undefined}
              retrying={git.retrying}
            />
          )}
        </>
      }
    >
      <CodeChangesValue git={git} data={data} />
    </StatsTotal>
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
    const commits = formatStatCount(data.total_commits);
    return (
      <>
        <StatValue value={commits} /> {t("stats:commitsUnit", { count: data.total_commits })}
      </>
    );
  }
  const label = git.kind === "loading" ? t("stats:loadingStats") : t("common:unavailable");
  return <span className="text-sm font-normal text-muted-foreground">{label}</span>;
}
