import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import {
  fetchTokenUsage,
  type TokenUsageGroup,
  type TokenUsageQuery,
} from "@/lib/api/domains/stats-api";
import type { TokenUsageRow } from "@/lib/types/http";
import type { RangeKey } from "./stats-utils";
import type { TokenUsageAggregate, TokenUsageView } from "./token-usage-utils";
import { usageAgentFilterValue } from "./usage-agent-names";
import { usageModelFilterValue, usageProviderFilterValue } from "./token-usage-metadata";

type DetailsQuery = { group: TokenUsageGroup; query: TokenUsageQuery };
type DetailsQueries = { tasks?: DetailsQuery; models?: DetailsQuery };
type DetailsQueryOptions = {
  row: TokenUsageAggregate;
  view: TokenUsageView;
  provider: string;
  agent: string;
  timezone: string;
  rangeStart?: string | null;
  rangeEnd?: string | null;
};

export function buildTokenUsageDetailsQueries({
  row,
  view,
  provider,
  agent,
  timezone,
  rangeStart,
  rangeEnd,
}: DetailsQueryOptions): DetailsQueries {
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
  const period = periodQuery(row.period, view, timezone, rangeStart, rangeEnd);
  if (view === "models") {
    return {
      tasks: {
        group: "task",
        query: {
          ...filters,
          model: usageModelFilterValue(row.model),
          provider:
            filters.provider ??
            (row.provider === "mixed" ? undefined : usageProviderFilterValue(row.provider)),
        },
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
  rangeStart?: string | null,
  rangeEnd?: string | null,
): Pick<TokenUsageQuery, "start" | "end"> {
  if (view !== "daily" && view !== "monthly") return {};
  const startDate = view === "monthly" ? `${period.slice(0, 7)}-01` : period.slice(0, 10);
  const nextDate = nextPeriodDate(startDate, view === "monthly");
  const start = localMidnight(startDate, timezone);
  const end = localMidnight(nextDate, timezone);
  return {
    start: laterInstant(rangeStart, start),
    end: earlierInstant(rangeEnd, end),
  };
}

function laterInstant(candidate: string | null | undefined, fallback: string): string {
  const candidateTime = candidate ? Date.parse(candidate) : Number.NaN;
  return Number.isFinite(candidateTime) && candidateTime > Date.parse(fallback)
    ? candidate!
    : fallback;
}

function earlierInstant(candidate: string | null | undefined, fallback: string): string {
  const candidateTime = candidate ? Date.parse(candidate) : Number.NaN;
  return Number.isFinite(candidateTime) && candidateTime < Date.parse(fallback)
    ? candidate!
    : fallback;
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

export type DetailListState =
  | { status: "loading" }
  | { status: "ready"; rows: TokenUsageRow[] }
  | { status: "error"; message: string; retryable: boolean };

export function useDetailList(
  workspaceId: string,
  range: RangeKey,
  detail: DetailsQuery | undefined,
  retry: number,
  failure: string,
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
            message: denied ? t("stats:statsAccessDenied") : failure,
            retryable: !denied,
          },
        });
      });
    return () => controller.abort();
  }, [detail, failure, key, range, t, workspaceId]);
  if (!detail) return null;
  if (saved?.key !== key) return { status: "loading" };
  return saved.state;
}
