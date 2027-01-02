import { useCallback, useMemo, useState } from "react";
import type { TokenUsageGroup } from "@/lib/api/domains/stats-api";
import type { TokenUsageResponse } from "@/lib/types/http";
import { isUsagePreparing, useTokenUsage, type TokenUsageLoadOptions } from "./token-usage-data";
import type { RangeKey } from "./stats-utils";
import {
  type SortDirection,
  type TokenUsageSortKey,
  type TokenUsageView,
} from "./token-usage-utils";

export const TOKEN_USAGE_PAGE_SIZE = 200;

const TOKEN_USAGE_SORT_ALIASES: Partial<Record<TokenUsageSortKey, string>> = {
  input_tokens: "input",
  output_tokens: "output",
  cache_read_tokens: "cache_read",
  cache_write_tokens: "cache_write",
  reasoning_tokens: "reasoning",
};

export type TokenUsageRequestState = ReturnType<typeof useTokenUsage>;

export function readyReport(state: TokenUsageRequestState): TokenUsageResponse | null {
  return state.status === "ready" && !isUsagePreparing(state.data) ? state.data : null;
}

export function useTokenUsageControls() {
  const [breakdownView, setBreakdownView] = useState<TokenUsageView>("models");
  const [provider, setProvider] = useState("all");
  const [agent, setAgent] = useState("all");
  const [sortKey, setSortKey] = useState<TokenUsageSortKey>("cost_subcents");
  const [sortDirection, setSortDirection] = useState<SortDirection>("desc");
  const [offset, setOffset] = useState(0);

  const handleViewChange = useCallback((nextView: TokenUsageView) => {
    setBreakdownView(nextView);
    setOffset(0);
    if (nextView === "daily" || nextView === "monthly") {
      setSortKey("period");
    } else {
      setSortKey("cost_subcents");
    }
    setSortDirection("desc");
  }, []);

  const handleProviderChange = useCallback((nextProvider: string) => {
    setProvider(nextProvider);
    setOffset(0);
  }, []);
  const handleAgentChange = useCallback((nextAgent: string) => {
    setAgent(nextAgent);
    setOffset(0);
  }, []);

  const handleSort = useCallback(
    (nextKey: TokenUsageSortKey, requestedDirection?: SortDirection) => {
      if (requestedDirection) {
        setSortKey(nextKey);
        setSortDirection(requestedDirection);
        setOffset(0);
        return;
      }
      if (sortKey === nextKey) {
        setSortDirection((direction) => (direction === "asc" ? "desc" : "asc"));
      } else {
        setSortKey(nextKey);
        setSortDirection(nextKey === "label" || nextKey === "period" ? "asc" : "desc");
      }
      setOffset(0);
    },
    [sortKey],
  );

  return {
    breakdownView,
    provider,
    agent,
    sortKey,
    sortDirection,
    offset,
    handleViewChange,
    handleProviderChange,
    handleAgentChange,
    handleSort,
    setOffset,
  };
}

export function useTokenUsagePageRequests({
  workspaceId,
  range,
  retryKey,
  breakdownView,
  provider,
  agent,
  sortKey,
  sortDirection,
  offset,
  timezone,
}: {
  workspaceId?: string;
  range: RangeKey;
  retryKey: number;
  breakdownView: TokenUsageView;
  provider: string;
  agent: string;
  timezone: string;
  sortKey: TokenUsageSortKey;
  sortDirection: SortDirection;
  offset: number;
}): {
  state: TokenUsageRequestState;
  trendState: TokenUsageRequestState;
  agentState: TokenUsageRequestState;
} {
  const breakdownQuery = useMemo<TokenUsageLoadOptions>(
    () => ({
      provider: provider === "all" ? undefined : provider,
      agent: agent === "all" ? undefined : agent,
      timezone,
      split: breakdownView === "models" ? "model" : "none",
      sortBy: apiSortKey(breakdownView, sortKey),
      sortDirection,
      limit: TOKEN_USAGE_PAGE_SIZE,
      offset,
    }),
    [agent, breakdownView, offset, provider, sortDirection, sortKey, timezone],
  );
  const state = useTokenUsage(workspaceId, range, {
    retryKey,
    group: usageGroupForView(breakdownView),
    queryOptions: breakdownQuery,
  });
  const trendQuery = useMemo<TokenUsageLoadOptions>(
    () => ({
      provider: provider === "all" ? undefined : provider,
      agent: agent === "all" ? undefined : agent,
      timezone,
      sortBy: "period",
      sortDirection: "asc",
      split: breakdownView === "agents" ? "agent" : "model",
      limit: 1000,
      offset: 0,
      allPages: true,
    }),
    [agent, breakdownView, provider, timezone],
  );
  const trendState = useTokenUsage(workspaceId, range, {
    retryKey,
    group: "day",
    queryOptions: trendQuery,
  });
  const agentQuery = useMemo<TokenUsageLoadOptions>(
    () => ({
      provider: provider === "all" ? undefined : provider,
      timezone,
      split: "none",
      limit: 1000,
      offset: 0,
      allPages: true,
    }),
    [provider, timezone],
  );
  const agentState = useTokenUsage(workspaceId, range, {
    retryKey,
    group: "agent",
    queryOptions: agentQuery,
    enabled: breakdownView !== "agents",
  });
  return { state, trendState, agentState };
}

function usageGroupForView(view: TokenUsageView): TokenUsageGroup {
  switch (view) {
    case "agents":
      return "agent";
    case "daily":
      return "day";
    case "monthly":
      return "month";
    case "tasks":
      return "task";
    case "sessions":
      return "session";
    default:
      return "model";
  }
}

function apiSortKey(view: TokenUsageView, key: TokenUsageSortKey): string {
  if (key === "period") return "period";
  if (key === "label") return labelSortKey(view);
  if (key === "effective_cost_per_million") return "rate";
  return TOKEN_USAGE_SORT_ALIASES[key] ?? key;
}

function labelSortKey(view: TokenUsageView): string {
  switch (view) {
    case "daily":
    case "monthly":
      return "period";
    case "tasks":
      return "task";
    case "sessions":
      return "session";
    case "agents":
      return "agent";
    default:
      return "model";
  }
}
