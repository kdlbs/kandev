"use client";

import { useCallback, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import { useRouter, useSearchParams } from "@/lib/routing/client-router";
import { useCopyToClipboard } from "@/hooks/use-copy-to-clipboard";
import { useOptionalAppStore } from "@/components/state-provider";
import { browserTimeZone } from "@/components/automations/schedule-expression";
import { DEFAULT_RANGE, isRangeKey, type RangeKey } from "./stats-utils";
import { RANGE_LABEL_KEYS } from "./stats-navigation";
import { buildTokenUsageCopySummary } from "./token-usage-copy";
import { isUsagePreparing } from "./token-usage-data";
import { useTokenUsageControls, useTokenUsagePageRequests } from "./token-usage-page-requests";
import { TokenUsagePageView, type TokenUsagePageViewProps } from "./token-usage-page-view";
import type { TokenUsageAggregate, TokenUsageView } from "./token-usage-utils";
import type { UsageAgentOption } from "./usage-agent-names";

const NO_AGENTS: UsageAgentOption[] = [];

type TokenUsagePageClientProps = {
  workspaceId?: string;
  activeRange?: RangeKey;
  initialError?: string | null;
};

type SelectedUsageRow = { row: TokenUsageAggregate; view: TokenUsageView };

export function TokenUsagePageClient(props: TokenUsagePageClientProps) {
  const page = useTokenUsagePageController(props);
  return <TokenUsagePageView {...page} />;
}

function useTokenUsagePageController({
  workspaceId,
  activeRange,
  initialError,
}: TokenUsagePageClientProps): TokenUsagePageViewProps {
  const { t } = useTranslation();
  const router = useRouter();
  const searchParams = useSearchParams();
  const { copied, copy } = useCopyToClipboard();
  const availableAgents = useOptionalAppStore((state) => state.availableAgents.items, NO_AGENTS);
  const [retryKey, setRetryKey] = useState(0);
  const controls = useTokenUsageControls();
  const selection = useTokenUsageSelection(controls.breakdownView);
  const rawRange = searchParams.get("range") ?? activeRange;
  const range = isRangeKey(rawRange) ? rawRange : DEFAULT_RANGE;
  const timezone = useMemo(() => browserTimeZone(), []);
  const { state, trendState, agentState } = useTokenUsagePageRequests({
    workspaceId,
    range,
    retryKey,
    breakdownView: controls.breakdownView,
    provider: controls.provider,
    agent: controls.agent,
    sortKey: controls.sortKey,
    sortDirection: controls.sortDirection,
    offset: controls.offset,
    timezone,
  });
  const rangeLabel = t(RANGE_LABEL_KEYS[range]);
  const copyText = useMemo(() => {
    if (state.status !== "ready" || isUsagePreparing(state.data)) return "";
    return buildTokenUsageCopySummary(
      state.data,
      {
        rangeLabel,
        view: controls.breakdownView,
        provider: controls.provider,
        agent: controls.agent,
        availableAgents,
      },
      t,
    );
  }, [
    availableAgents,
    controls.agent,
    controls.breakdownView,
    controls.provider,
    rangeLabel,
    state,
    t,
  ]);
  const onRetry = useCallback(() => setRetryKey((key) => key + 1), []);
  const actions = useTokenUsagePageActions({
    copyText,
    copy,
    router,
    searchParams,
    controls,
    selection,
  });
  const onSort = useCallback(
    (
      key: TokenUsagePageViewProps["sortKey"],
      direction?: TokenUsagePageViewProps["sortDirection"],
    ) => {
      selection.reset();
      controls.handleSort(key, direction);
    },
    [controls.handleSort, selection.reset],
  );

  return {
    workspaceId,
    initialError,
    range,
    state,
    trendState,
    agentState,
    breakdownView: controls.breakdownView,
    provider: controls.provider,
    agent: controls.agent,
    timezone,
    sortKey: controls.sortKey,
    sortDirection: controls.sortDirection,
    offset: controls.offset,
    copyText,
    copied,
    onRetry,
    ...actions,
    onSort,
    ...selection,
  };
}

function useTokenUsagePageActions({
  copyText,
  copy,
  router,
  searchParams,
  controls,
  selection,
}: {
  copyText: string;
  copy: ReturnType<typeof useCopyToClipboard>["copy"];
  router: ReturnType<typeof useRouter>;
  searchParams: ReturnType<typeof useSearchParams>;
  controls: ReturnType<typeof useTokenUsageControls>;
  selection: ReturnType<typeof useTokenUsageSelection>;
}): Pick<
  TokenUsagePageViewProps,
  | "onCopy"
  | "onRangeChange"
  | "onViewChange"
  | "onProviderChange"
  | "onAgentChange"
  | "onPageChange"
  | "onClearFilters"
> {
  const onCopy = useCallback(() => {
    if (copyText) void copy(copyText);
  }, [copy, copyText]);
  const onRangeChange = useCallback(
    (nextRange: RangeKey) => {
      const params = new URLSearchParams(searchParams.toString());
      params.set("range", nextRange);
      controls.setOffset(0);
      selection.reset();
      router.replace(`/stats/token-usage?${params.toString()}`, { scroll: false });
    },
    [controls.setOffset, router, searchParams, selection.reset],
  );
  const onViewChange = useCallback(
    (view: TokenUsageView) => {
      selection.reset();
      controls.handleViewChange(view);
    },
    [controls.handleViewChange, selection.reset],
  );
  const onProviderChange = useCallback(
    (provider: string) => {
      selection.reset();
      controls.handleProviderChange(provider);
    },
    [controls.handleProviderChange, selection.reset],
  );
  const onAgentChange = useCallback(
    (agent: string) => {
      selection.reset();
      controls.handleAgentChange(agent);
    },
    [controls.handleAgentChange, selection.reset],
  );
  const onPageChange = useCallback(
    (offset: number) => {
      selection.reset();
      controls.setOffset(offset);
    },
    [controls.setOffset, selection.reset],
  );
  const onClearFilters = useCallback(() => {
    selection.reset();
    controls.handleProviderChange("all");
    controls.handleAgentChange("all");
  }, [controls.handleAgentChange, controls.handleProviderChange, selection.reset]);
  return {
    onCopy,
    onRangeChange,
    onViewChange,
    onProviderChange,
    onAgentChange,
    onPageChange,
    onClearFilters,
  };
}

function useTokenUsageSelection(view: TokenUsageView) {
  const [selected, setSelected] = useState<SelectedUsageRow | null>(null);
  const [partialDetailsOpen, setPartialDetailsOpen] = useState(false);
  const detailsTrigger = useRef<HTMLButtonElement | null>(null);
  const reset = useCallback(() => {
    setSelected(null);
    setPartialDetailsOpen(false);
  }, []);
  const onSelectRow = useCallback(
    (row: TokenUsageAggregate, trigger: HTMLButtonElement) => {
      detailsTrigger.current = trigger;
      setPartialDetailsOpen(false);
      setSelected((current) =>
        current?.row.key === row.key && current.view === view ? null : { row, view },
      );
    },
    [view],
  );
  const onOpenPartialDetails = useCallback((trigger: HTMLButtonElement) => {
    detailsTrigger.current = trigger;
    setSelected(null);
    setPartialDetailsOpen(true);
  }, []);
  const onCloseDetails = useCallback(() => {
    const trigger = detailsTrigger.current;
    reset();
    queueMicrotask(() => trigger?.focus());
  }, [reset]);
  return {
    selectedRow: selected?.view === view ? selected.row : null,
    partialDetailsOpen,
    onSelectRow,
    onOpenPartialDetails,
    onCloseDetails,
    reset,
  };
}
