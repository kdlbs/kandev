import type { StatsRange } from "@/lib/api/domains/stats-api";
import type { StatsResponse, TokenUsageMetrics } from "@/lib/types/http";
import { t } from "@/lib/i18n";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";
import {
  formatMoneySubcents,
  formatStatCount,
  formatStatDuration,
  formatStatPercent,
} from "./stats-format";

export type RangeKey = StatsRange;

export const RANGE_KEYS = ["week", "month", "all"] as const satisfies readonly RangeKey[];
export const DEFAULT_RANGE: RangeKey = "month";

export function isRangeKey(value: string | null | undefined): value is RangeKey {
  return value === "week" || value === "month" || value === "all";
}

export function getRangeLabel(range: RangeKey): string {
  switch (range) {
    case "week":
      return t("stats:rangeLastWeek");
    case "month":
      return t("stats:rangeLastMonth");
    case "all":
      return t("stats:rangeAllTime");
  }
}

export function formatDuration(ms: number): string {
  return formatStatDuration(ms).exact;
}

export type StatsState = {
  stats: StatsResponse | null;
  error: string | null;
};

export type StatsAction =
  | { type: "fetch" }
  | { type: "success"; stats: StatsResponse }
  | { type: "failure"; error: string };

export function statsReducer(state: StatsState, action: StatsAction): StatsState {
  switch (action.type) {
    case "fetch":
      return { stats: null, error: null };
    case "success":
      return { stats: action.stats, error: null };
    case "failure":
      return { stats: null, error: action.error };
  }
}

export type PanelState =
  | { kind: "loading" }
  | { kind: "error"; message: string }
  | { kind: "ready"; stats: StatsResponse };

export function toPanelState(stats: StatsResponse | null, error: string | null): PanelState {
  if (error) return { kind: "error", message: error };
  if (stats) return { kind: "ready", stats };
  return { kind: "loading" };
}

export function buildStatsSummary(
  resolvedStats: StatsResponse,
  rangeLabel: string,
  completedInRange: number,
  usageTotals?: TokenUsageMetrics,
): string {
  const { global, repository_stats, git_stats } = resolvedStats;
  const completion =
    global.total_tasks > 0 ? formatStatPercent(global.completed_tasks / global.total_tasks) : "-";
  const topRepo = repository_stats
    .filter((r) => r.total_tasks > 0)
    .sort((a, b) => b.total_tasks - a.total_tasks)[0];
  const topRepoLabel = topRepo
    ? t("stats:summaryTopRepo", {
        repository: topRepo.repository_name,
        count: topRepo.total_tasks,
        countText: formatStatCount(topRepo.total_tasks).exact,
      })
    : "-";
  const hasGitStats =
    git_stats && (git_stats.total_commits > 0 || git_stats.total_files_changed > 0);
  const gitLine = hasGitStats
    ? t("stats:summaryGitActivity", {
        count: git_stats.total_commits,
        countText: formatStatCount(git_stats.total_commits).exact,
        insertions: formatStatCount(git_stats.total_insertions).exact,
        deletions: formatStatCount(git_stats.total_deletions).exact,
      })
    : t("stats:noGitActivity");
  const costAmount = usageTotals ? usageAmount(usageTotals, "cost_subcents") : null;
  const costLine = usageTotals
    ? t("stats:summaryCost", {
        cost:
          costAmount === null
            ? t("common:unavailable")
            : formatMoneySubcents(costAmount, usageTotals.currency).exact,
      })
    : null;
  // The whole report, not only the range and the empty-git fragment. A summary
  // the user pastes elsewhere must not be half English and half translated.
  return [
    t("stats:summaryHeading", { range: rangeLabel }),
    t("stats:summaryTasks", {
      total: formatStatCount(global.total_tasks).exact,
      done: formatStatCount(global.completed_tasks).exact,
      inProgress: formatStatCount(global.in_progress_tasks).exact,
      completion,
    }),
    t("stats:summaryCompletedInRange", {
      range: rangeLabel,
      completed: formatStatCount(completedInRange).exact,
    }),
    t("stats:summaryTime", {
      total: formatDuration(global.total_duration_ms),
      average: formatDuration(global.avg_duration_ms_per_task),
    }),
    t("stats:summaryRepos", {
      count: repository_stats.length,
      countText: formatStatCount(repository_stats.length).exact,
      topRepo: topRepoLabel,
    }),
    t("stats:summaryGit", { git: gitLine }),
    ...(costLine ? [costLine] : []),
  ].join("\n");
}
