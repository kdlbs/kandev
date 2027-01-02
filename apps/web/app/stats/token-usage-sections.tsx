"use client";

import { useMemo } from "react";
import { Button } from "@kandev/ui/button";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Tabs, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { useTranslation } from "react-i18next";
import { useOptionalAppStore } from "@/components/state-provider";
import type { TokenUsageResponse } from "@/lib/types/http";
import { StatsSection } from "./stats-section";
import {
  UNKNOWN_PROVIDER_FILTER,
  usageProviderLabel,
  type UsageTranslate,
} from "./token-usage-metadata";
import { tokenUsageAgentEntryKey, tokenUsageEntryKey } from "./token-usage-series";
import { MobileSortControl } from "./token-usage-sort";
import { TokenUsageTables } from "./token-usage-table";
import type {
  SortDirection,
  TokenUsageAggregate,
  TokenUsageSortKey,
  TokenUsageView,
} from "./token-usage-utils";
import { usageAgentLabel } from "./usage-agent-names";

const VIEW_KEYS: TokenUsageView[] = ["models", "agents", "tasks", "sessions", "daily", "monthly"];
const NO_AGENTS: Array<{ name: string; display_name: string }> = [];

type TokenUsageBreakdownProps = {
  response: TokenUsageResponse;
  view: TokenUsageView;
  onViewChange: (view: TokenUsageView) => void;
  provider: string;
  onProviderChange: (provider: string) => void;
  agent: string;
  onAgentChange: (agent: string) => void;
  agentOptions: string[];
  providers: string[];
  onSort: (key: TokenUsageSortKey, direction?: SortDirection) => void;
  sortKey: TokenUsageSortKey;
  sortDirection: SortDirection;
  offset: number;
  limit: number;
  onPageChange: (offset: number) => void;
  onClearFilters: () => void;
  entryColors: ReadonlyMap<string, number>;
  selectedRowKey?: string | null;
  onSelectRow?: (row: TokenUsageAggregate, trigger: HTMLButtonElement) => void;
};

export function TokenUsageBreakdown(props: TokenUsageBreakdownProps) {
  const { t } = useTranslation();
  const availableAgents = useOptionalAppStore((state) => state.availableAgents.items, NO_AGENTS);
  const rows = useMemo(
    () => presentRows(props.response, props.view, availableAgents, t),
    [availableAgents, props.response, props.view, t],
  );
  const emptyForFilters =
    props.response.total_rows === 0 && (props.agent !== "all" || props.provider !== "all");

  return (
    <StatsSection testId="token-usage-breakdown">
      <div className="mb-2 flex min-w-0 flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <ViewTabs view={props.view} onChange={props.onViewChange} />
        <div className="flex min-w-0 flex-wrap items-center gap-2">
          <AgentSelector
            agent={props.agent}
            onChange={props.onAgentChange}
            options={props.agentOptions}
            availableAgents={availableAgents}
          />
          <ProviderSelector
            provider={props.provider}
            onChange={props.onProviderChange}
            providers={props.providers}
          />
          <MobileSortControl
            view={props.view}
            sortKey={props.sortKey}
            sortDirection={props.sortDirection}
            onSort={props.onSort}
          />
        </div>
      </div>
      {emptyForFilters && (
        <NoMatchingUsage
          agent={props.agent}
          provider={props.provider}
          availableAgents={availableAgents}
          onClearFilters={props.onClearFilters}
        />
      )}
      {!emptyForFilters && rows.length === 0 && (
        <p className="py-6 text-sm text-muted-foreground">{t("stats:noTokenUsageInRange")}</p>
      )}
      {rows.length > 0 && (
        <TokenUsageTables
          rows={rows}
          totals={props.response.totals}
          view={props.view}
          onSort={props.onSort}
          sortKey={props.sortKey}
          sortDirection={props.sortDirection}
          hasMore={props.response.has_more}
          totalRows={props.response.total_rows}
          offset={props.offset}
          limit={props.limit}
          onPageChange={props.onPageChange}
          entryColors={props.entryColors}
          selectedRowKey={props.selectedRowKey}
          onSelectRow={props.onSelectRow}
        />
      )}
    </StatsSection>
  );
}

function NoMatchingUsage({
  agent,
  provider,
  availableAgents,
  onClearFilters,
}: {
  agent: string;
  provider: string;
  availableAgents: typeof NO_AGENTS;
  onClearFilters: () => void;
}) {
  const { t } = useTranslation();
  const agentName = agentFilterLabel(agent, availableAgents, t);
  const providerName = providerFilterLabel(provider, t);
  let title = t("stats:noUsageForFilter", { name: agent === "all" ? providerName : agentName });
  if (agent !== "all" && provider !== "all") {
    title = t("stats:noUsageForAgentAndProvider", { agent: agentName, provider: providerName });
  }
  return (
    <div className="flex flex-col items-center gap-1 py-10 text-center text-sm">
      <p>{title}</p>
      <p className="text-xs text-muted-foreground">{t("stats:otherUsageInPeriod")}</p>
      <Button
        type="button"
        variant="outline"
        className="mt-2 cursor-pointer"
        onClick={onClearFilters}
      >
        {t("stats:clearFilters")}
      </Button>
    </div>
  );
}

function presentRows(
  response: TokenUsageResponse,
  view: TokenUsageView,
  agents: typeof NO_AGENTS,
  t: UsageTranslate,
): TokenUsageAggregate[] {
  return response.rows.map((row) => {
    const datedLabel = view === "monthly" ? row.period.slice(0, 7) : row.period;
    return {
      ...row,
      key:
        row.key ||
        (view === "agents" ? tokenUsageAgentEntryKey(row.agent) : tokenUsageEntryKey(row)),
      label: usageLabel(row, view, datedLabel, agents, t),
      secondary: secondaryLabel(row, view, t),
      period: view === "daily" || view === "monthly" ? datedLabel : row.period,
    };
  });
}

function secondaryLabel(
  row: TokenUsageResponse["rows"][number],
  view: TokenUsageView,
  t: UsageTranslate,
): string {
  if (view === "models") return usageProviderLabel(row.provider, t);
  if (view === "agents" && row.model_count !== null && row.model_count !== undefined) {
    return t("stats:modelsCount", { count: Number(row.model_count) });
  }
  return view === "sessions" ? row.model : "";
}

function usageLabel(
  row: TokenUsageResponse["rows"][number],
  view: TokenUsageView,
  datedLabel: string,
  agents: typeof NO_AGENTS,
  t: UsageTranslate,
): string {
  if (view === "tasks") return row.task_title || row.task_id;
  if (view === "sessions") return row.session_id;
  if (view === "daily" || view === "monthly") return datedLabel;
  if (view === "agents") return usageAgentLabel(row.agent, agents, t);
  return row.model;
}

function viewLabelMap(t: UsageTranslate): Record<TokenUsageView, string> {
  return {
    models: t("stats:models"),
    agents: t("stats:agents"),
    daily: t("stats:days"),
    monthly: t("stats:months"),
    tasks: t("stats:tasks"),
    sessions: t("stats:sessions"),
  };
}

/** Joined tabs on desktop and an underlined strip that scrolls by itself on phones. */
function ViewTabs({
  view,
  onChange,
}: {
  view: TokenUsageView;
  onChange: (view: TokenUsageView) => void;
}) {
  const { t } = useTranslation();
  const labels = viewLabelMap(t);
  return (
    <Tabs
      value={view}
      onValueChange={(value) => onChange(value as TokenUsageView)}
      className="min-w-0 max-w-full overflow-x-auto [scrollbar-width:none] max-md:-mx-4 max-md:w-[calc(100%+2rem)] max-md:max-w-none max-md:border-b max-md:px-2"
      data-testid="token-usage-view-strip"
    >
      <TabsList
        variant="line"
        aria-label={t("stats:view")}
        className="gap-0 p-0 max-md:!h-11 md:!h-7 md:!rounded-md md:border pointer-coarse:!h-11"
      >
        {VIEW_KEYS.map((key) => (
          <TabsTrigger
            key={key}
            value={key}
            data-testid={`token-usage-tab-${key}`}
            className="h-full cursor-pointer rounded-none px-2.5 text-xs font-normal max-md:min-w-11 max-md:after:!bottom-0 md:first:!rounded-l-[5px] md:last:!rounded-r-[5px] md:after:hidden md:data-active:!bg-muted"
          >
            {labels[key]}
          </TabsTrigger>
        ))}
      </TabsList>
    </Tabs>
  );
}

function providerFilterLabel(provider: string, t: UsageTranslate): string {
  if (provider === "all") return t("stats:allProviders");
  return provider === UNKNOWN_PROVIDER_FILTER ? t("common:unknown") : provider;
}

function agentFilterLabel(
  agent: string,
  availableAgents: typeof NO_AGENTS,
  t: UsageTranslate,
): string {
  if (agent === "all") return t("stats:allAgents");
  return agent === "unknown" ? t("common:unknown") : usageAgentLabel(agent, availableAgents, t);
}

const FILTER_CLASS = "max-w-44";

function ProviderSelector({
  provider,
  onChange,
  providers,
}: {
  provider: string;
  onChange: (provider: string) => void;
  providers: string[];
}) {
  const { t } = useTranslation();
  return (
    <Select value={provider} onValueChange={onChange}>
      <SelectTrigger
        className={FILTER_CLASS}
        aria-label={t("stats:provider")}
        data-testid="token-usage-provider-filter"
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {["all", ...providers].map((value) => (
          <SelectItem
            key={value}
            value={value}
            data-testid={`token-usage-provider-option-${value}`}
          >
            {providerFilterLabel(value, t)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}

function AgentSelector({
  agent,
  onChange,
  options,
  availableAgents,
}: {
  agent: string;
  onChange: (agent: string) => void;
  options: string[];
  availableAgents: typeof NO_AGENTS;
}) {
  const { t } = useTranslation();
  const listed = agent === "all" || options.includes(agent) ? options : [...options, agent];
  return (
    <Select value={agent} onValueChange={onChange}>
      <SelectTrigger
        className={FILTER_CLASS}
        aria-label={t("stats:agentFilter")}
        data-testid="token-usage-agent-filter"
      >
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {["all", ...listed].map((value) => (
          <SelectItem key={value} value={value} data-testid={`token-usage-agent-option-${value}`}>
            {agentFilterLabel(value, availableAgents, t)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
