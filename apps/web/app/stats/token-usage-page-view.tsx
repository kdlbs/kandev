"use client";

import { useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { usePlugins } from "@/hooks/domains/plugins/use-plugins";
import type { TokenUsageResponse } from "@/lib/types/http";
import { isUsagePreparing } from "./token-usage-data";
import { StatsShell } from "./stats-shell";
import { TokenUsageBreakdown } from "./token-usage-sections";
import { TokenUsagePartialData, TokenUsageSummary } from "./token-usage-summary";
import {
  TokenUsageChartLoading,
  TokenUsageEmpty,
  TokenUsageError,
  TokenUsageLoading,
  TokenUsagePreparing,
  TokenUsageProjectionNotice,
} from "./token-usage-states";
import { TokenUsageChart } from "./token-usage-chart";
import { tokenUsageLimitations } from "./token-usage-limitations";
import { TokenUsageDetailPanel } from "./token-usage-panel";
import { assignUsageEntryColors } from "./usage-entry-colors";
import {
  busiestUsageDay,
  rankTokenUsageEntries,
  tokenUsageAgentEntryKey,
  tokenUsageEntryKey,
} from "./token-usage-series";
import { usageAgentFilterValue } from "./usage-agent-names";
import {
  readyReport,
  TOKEN_USAGE_PAGE_SIZE,
  type TokenUsageRequestState,
} from "./token-usage-page-requests";
import type { RangeKey } from "./stats-utils";
import {
  type SortDirection,
  type TokenUsageAggregate,
  type TokenUsageSortKey,
  type TokenUsageView,
} from "./token-usage-utils";

export type TokenUsagePageViewProps = {
  workspaceId?: string;
  initialError?: string | null;
  range: RangeKey;
  state: TokenUsageRequestState;
  trendState: TokenUsageRequestState;
  agentState: TokenUsageRequestState;
  breakdownView: TokenUsageView;
  provider: string;
  agent: string;
  timezone: string;
  sortKey: TokenUsageSortKey;
  sortDirection: SortDirection;
  offset: number;
  copyText: string;
  copied: boolean;
  onRetry: () => void;
  onRangeChange: (range: RangeKey) => void;
  onCopy: () => void;
  onViewChange: (view: TokenUsageView) => void;
  onProviderChange: (provider: string) => void;
  onAgentChange: (agent: string) => void;
  onSort: (key: TokenUsageSortKey, direction?: SortDirection) => void;
  onPageChange: (offset: number) => void;
  onClearFilters: () => void;
  selectedRow: TokenUsageAggregate | null;
  onSelectRow: (row: TokenUsageAggregate, trigger: HTMLButtonElement) => void;
  partialDetailsOpen: boolean;
  onOpenPartialDetails: (trigger: HTMLButtonElement) => void;
  onCloseDetails: () => void;
};

export function TokenUsagePageView(props: TokenUsagePageViewProps) {
  return (
    <StatsShell
      range={props.range}
      copied={props.copied}
      copyDisabled={!props.copyText}
      onRangeChange={props.onRangeChange}
      onCopy={props.onCopy}
      topbarTestId="token-usage-topbar"
    >
      <div
        className="min-h-0 flex-1 overflow-y-auto bg-background"
        data-testid="token-usage-scroll-body"
      >
        <div className="mx-auto min-w-0 max-w-7xl space-y-4 p-4 pb-[max(1rem,env(safe-area-inset-bottom))] md:p-6">
          <TokenUsagePageState {...props} />
        </div>
      </div>
    </StatsShell>
  );
}

function TokenUsagePageState(
  props: Omit<TokenUsagePageViewProps, "copyText" | "copied" | "onCopy">,
) {
  const { items: plugins } = usePlugins();
  const sessionCost = plugins.find(
    (plugin) => plugin.id === "kandev-session-cost" && plugin.status !== "uninstalled",
  );
  const pluginSettingsHref = sessionCost
    ? `/settings/plugins/${encodeURIComponent(sessionCost.id)}`
    : "/settings/plugins";
  if (props.initialError)
    return <TokenUsageError message={props.initialError} onRetry={props.onRetry} />;
  if (!props.workspaceId || props.state.status === "no-workspace") {
    return (
      <TokenUsageEmpty
        hasHistory={false}
        onAllTime={() => undefined}
        pluginSettingsHref={pluginSettingsHref}
      />
    );
  }
  if (props.state.status === "loading") return <TokenUsageLoading />;
  if (props.state.status === "error") {
    return <TokenUsageError message={props.state.message} onRetry={props.onRetry} />;
  }
  if (props.state.status !== "ready") return <TokenUsageLoading />;
  if (isUsagePreparing(props.state.data)) {
    return <TokenUsagePreparing onRetry={props.onRetry} refreshing={props.state.refreshing} />;
  }
  return (
    <TokenUsageReadyState {...props} state={props.state} pluginSettingsHref={pluginSettingsHref} />
  );
}

function TokenUsageReadyState({
  state,
  pluginSettingsHref,
  ...props
}: Omit<TokenUsagePageViewProps, "copyText" | "copied" | "onCopy"> & {
  state: Extract<TokenUsageRequestState, { status: "ready" }>;
  pluginSettingsHref: string;
}) {
  if (!state.data.has_history) {
    return (
      <TokenUsageSavedValues state={state} onRetry={props.onRetry}>
        <TokenUsageEmpty
          hasHistory={false}
          onAllTime={() => props.onRangeChange("all")}
          pluginSettingsHref={pluginSettingsHref}
        />
      </TokenUsageSavedValues>
    );
  }
  if (!state.data.has_range_data && !state.data.undated_coverage && state.data.total_rows === 0) {
    return (
      <TokenUsageSavedValues state={state} onRetry={props.onRetry}>
        <TokenUsageEmpty hasHistory onAllTime={() => props.onRangeChange("all")} />
      </TokenUsageSavedValues>
    );
  }
  return (
    <TokenUsageSavedValues state={state} onRetry={props.onRetry}>
      <TokenUsageContent
        data={state.data}
        trendState={props.trendState}
        agentState={props.agentState}
        workspaceId={props.workspaceId!}
        range={props.range}
        timezone={props.timezone}
        onRetry={props.onRetry}
        view={props.breakdownView}
        onViewChange={props.onViewChange}
        provider={props.provider}
        agent={props.agent}
        onAgentChange={props.onAgentChange}
        selectedRow={props.selectedRow}
        onSelectRow={props.onSelectRow}
        partialDetailsOpen={props.partialDetailsOpen}
        onOpenPartialDetails={props.onOpenPartialDetails}
        onCloseDetails={props.onCloseDetails}
        onProviderChange={props.onProviderChange}
        onSort={props.onSort}
        sortKey={props.sortKey}
        sortDirection={props.sortDirection}
        offset={props.offset}
        onPageChange={props.onPageChange}
        onClearFilters={props.onClearFilters}
      />
    </TokenUsageSavedValues>
  );
}

function TokenUsageSavedValues({
  state,
  onRetry,
  children,
}: {
  state: Extract<TokenUsageRequestState, { status: "ready" }>;
  onRetry: () => void;
  children: ReactNode;
}) {
  return (
    <>
      <TokenUsageProjectionNotice
        response={state.data}
        refreshing={state.refreshing}
        onRetry={onRetry}
      />
      {state.error && <TokenUsageError message={state.error} onRetry={onRetry} />}
      {children}
    </>
  );
}

type TokenUsageContentProps = {
  data: TokenUsageResponse;
  trendState: TokenUsageRequestState;
  agentState: TokenUsageRequestState;
  workspaceId: string;
  range: RangeKey;
  timezone: string;
  onRetry: () => void;
  view: TokenUsageView;
  onViewChange: (view: TokenUsageView) => void;
  provider: string;
  agent: string;
  onAgentChange: (agent: string) => void;
  selectedRow: TokenUsageAggregate | null;
  onSelectRow: (row: TokenUsageAggregate, trigger: HTMLButtonElement) => void;
  partialDetailsOpen: boolean;
  onOpenPartialDetails: (trigger: HTMLButtonElement) => void;
  onCloseDetails: () => void;
  onProviderChange: (provider: string) => void;
  onSort: (key: TokenUsageSortKey, direction?: SortDirection) => void;
  sortKey: TokenUsageSortKey;
  sortDirection: SortDirection;
  offset: number;
  onPageChange: (offset: number) => void;
  onClearFilters: () => void;
};

function TokenUsageContent(props: TokenUsageContentProps) {
  const colorScope = `${props.workspaceId}:${props.range}`;
  const colorAssignments = useRef({ scope: colorScope, colors: new Map<string, number>() });
  if (colorAssignments.current.scope !== colorScope) {
    colorAssignments.current = { scope: colorScope, colors: new Map() };
  }
  const trendData = currentTrendData(props.trendState, props.data);
  const entryColors = assignUsageEntryColors(
    rankTokenUsageEntries(trendData?.rows ?? [], props.view === "agents" ? "agent" : "model"),
    colorAssignments.current.colors,
  );
  colorAssignments.current.colors = entryColors;
  const agentOptionsData = readyReport(props.agentState);
  const agentOptions = agentOptionsData
    ? [...new Set(agentOptionsData.rows.map((row) => usageAgentFilterValue(row.agent)))]
    : [];
  if (props.agent !== "all" && !agentOptions.includes(props.agent)) agentOptions.push(props.agent);
  const limitations = tokenUsageLimitations(props.data, trendData?.rows ?? []);
  const selectedEntryKey = selectedEntryColorKey(props.selectedRow, props.view);
  return (
    <TokenUsageContentLayout
      {...props}
      trendData={trendData}
      entryColors={entryColors}
      agentOptions={agentOptions}
      limitations={limitations}
      selectedEntryKey={selectedEntryKey}
    />
  );
}

type TokenUsageContentLayoutProps = TokenUsageContentProps & {
  trendData: TokenUsageResponse | null;
  entryColors: ReadonlyMap<string, number>;
  agentOptions: string[];
  limitations: ReturnType<typeof tokenUsageLimitations>;
  selectedEntryKey: string | null;
};

function TokenUsageContentLayout(props: TokenUsageContentLayoutProps) {
  const {
    data,
    trendState,
    workspaceId,
    range,
    timezone,
    onRetry,
    view,
    onViewChange,
    provider,
    agent,
    onAgentChange,
    selectedRow,
    onSelectRow,
    partialDetailsOpen,
    onOpenPartialDetails,
    onCloseDetails,
    onProviderChange,
    onSort,
    sortKey,
    sortDirection,
    offset,
    onPageChange,
    onClearFilters,
    trendData,
    entryColors,
    agentOptions,
    limitations,
    selectedEntryKey,
  } = props;
  const detailsOpen = selectedRow !== null || partialDetailsOpen;
  return (
    <>
      <TokenUsageSummary
        metrics={data.totals}
        busiestDay={busiestUsageDay(trendData?.rows ?? [])}
      />
      <TokenUsagePartialData
        limitations={limitations}
        lastUpdated={data.last_updated}
        onOpenDetails={onOpenPartialDetails}
      />
      <div
        className={`grid items-start gap-4 ${detailsOpen ? "lg:grid-cols-[minmax(0,1fr)_18rem] xl:grid-cols-[minmax(0,1fr)_21rem]" : ""}`}
        data-testid="token-usage-content-grid"
      >
        <div className="min-w-0 space-y-4">
          {(data.total_rows > 0 || !data.has_range_data) && (
            <TokenUsageTrendState
              state={trendState}
              fallback={data}
              onRetry={onRetry}
              range={range}
              timezone={timezone}
              entryColors={entryColors}
              split={view === "agents" ? "agent" : "model"}
              selectedEntryKey={selectedEntryKey}
            />
          )}
          <TokenUsageBreakdown
            response={data}
            view={view}
            onViewChange={onViewChange}
            provider={provider}
            onProviderChange={onProviderChange}
            agent={agent}
            onAgentChange={onAgentChange}
            agentOptions={agentOptions}
            providers={data.providers}
            onSort={onSort}
            sortKey={sortKey}
            sortDirection={sortDirection}
            offset={offset}
            limit={TOKEN_USAGE_PAGE_SIZE}
            onPageChange={onPageChange}
            onClearFilters={onClearFilters}
            entryColors={entryColors}
            selectedRowKey={selectedRow?.key}
            onSelectRow={onSelectRow}
          />
        </div>
        <TokenUsageContentDetails
          open={detailsOpen}
          workspaceId={workspaceId}
          range={range}
          data={data}
          timezone={timezone}
          provider={provider}
          agent={agent}
          entryColors={entryColors}
          selectedRow={selectedRow}
          view={view}
          limitations={limitations}
          onCloseDetails={onCloseDetails}
        />
      </div>
    </>
  );
}

function TokenUsageContentDetails({
  open,
  workspaceId,
  range,
  data,
  timezone,
  provider,
  agent,
  entryColors,
  selectedRow,
  view,
  limitations,
  onCloseDetails,
}: Pick<
  TokenUsageContentLayoutProps,
  | "workspaceId"
  | "range"
  | "timezone"
  | "provider"
  | "agent"
  | "entryColors"
  | "selectedRow"
  | "view"
  | "limitations"
  | "onCloseDetails"
> & { open: boolean; data: TokenUsageResponse }) {
  if (!open) return null;
  return (
    <TokenUsageDetailPanel
      workspaceId={workspaceId}
      range={range}
      rangeStart={data.range_start}
      rangeEnd={data.range_end}
      timezone={timezone}
      provider={provider}
      agent={agent}
      totals={data.totals}
      entryColors={entryColors}
      row={selectedRow}
      view={view}
      limitations={limitations}
      open
      onClose={onCloseDetails}
    />
  );
}

function currentTrendData(
  state: TokenUsageRequestState,
  fallback: TokenUsageResponse,
): TokenUsageResponse | null {
  if (state.status !== "ready" || isUsagePreparing(state.data)) return null;
  return state.data.projection_generation === fallback.projection_generation ? state.data : null;
}

function selectedEntryColorKey(
  row: TokenUsageAggregate | null,
  view: TokenUsageView,
): string | null {
  if (!row) return null;
  if (view === "agents") return tokenUsageAgentEntryKey(row.agent);
  if (view === "models") return tokenUsageEntryKey(row);
  return null;
}

function TokenUsageTrendState({
  state,
  fallback,
  onRetry,
  range,
  timezone,
  entryColors,
  split,
  selectedEntryKey,
}: {
  state: TokenUsageRequestState;
  fallback: TokenUsageResponse;
  onRetry: () => void;
  range: RangeKey;
  timezone: string;
  entryColors: ReadonlyMap<string, number>;
  split: "model" | "agent";
  selectedEntryKey: string | null;
}) {
  const { t } = useTranslation();
  if (state.status === "loading") return <TokenUsageChartLoading />;
  if (state.status === "error") {
    return <TokenUsageError message={state.message} onRetry={onRetry} />;
  }
  if (state.status !== "ready") return <TokenUsageChartLoading />;
  const data = state.data;
  if (isUsagePreparing(data)) {
    return <TokenUsagePreparing onRetry={onRetry} refreshing={state.refreshing} />;
  }
  if (data.projection_generation !== fallback.projection_generation) {
    return <TokenUsageError message={t("stats:usageGenerationChanged")} onRetry={onRetry} />;
  }
  return (
    <>
      {state.error && <TokenUsageError message={state.error} onRetry={onRetry} />}
      <TokenUsageChart
        rows={data.rows}
        range={range}
        rangeStart={data.range_start}
        rangeEnd={data.range_end}
        timezone={timezone}
        entryColors={entryColors}
        split={split}
        selectedEntryKey={selectedEntryKey}
      />
    </>
  );
}
