"use client";

import { useMemo } from "react";
import { Badge } from "@kandev/ui/badge";
import { Button } from "@kandev/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@kandev/ui/card";
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@kandev/ui/select";
import { Tabs, TabsList, TabsTrigger } from "@kandev/ui/tabs";
import { IconAlertTriangle } from "@tabler/icons-react";
import { useTranslation } from "react-i18next";
import { useOptionalAppStore } from "@/components/state-provider";
import type { TokenUsageMetrics, TokenUsageResponse } from "@/lib/types/http";
import { usageAmount } from "@/lib/api/domains/token-usage-amounts";
import { intlLocale } from "@/lib/i18n/formats";
import {
  cacheReadShare,
  tokenUsageAgentEntryKey,
  tokenUsageEntryKey,
  type BusiestUsageDay,
} from "./token-usage-series";
import { formatTokenPeriod, formatCost, formatTokens } from "./token-usage-utils";
import { usageAgentLabel } from "./usage-agent-names";
import type { TokenUsageLimitationKey } from "./token-usage-limitations";
import { TokenUsageTables } from "./token-usage-table";
import type {
  SortDirection,
  TokenUsageAggregate,
  TokenUsageSortKey,
  TokenUsageView,
} from "./token-usage-utils";

const VIEW_KEYS: TokenUsageView[] = ["models", "agents", "tasks", "sessions", "daily", "monthly"];
const UNKNOWN_PROVIDER = "__unknown_provider__";
const NO_AGENTS: Array<{ name: string; display_name: string }> = [];

export function TokenUsageSummary({
  metrics,
  busiestDay,
}: {
  metrics: TokenUsageMetrics;
  busiestDay: BusiestUsageDay | null;
}) {
  const { t } = useTranslation();
  const unavailable = t("common:unavailable");
  const cacheShare = cacheReadShare(metrics);
  const percent = new Intl.NumberFormat(intlLocale(), {
    style: "percent",
    maximumFractionDigits: 1,
  });
  const busiestTokens = busiestDay
    ? formatTokens(busiestDay.amount, unavailable) +
      (busiestDay.incomplete ? ` · ${t("stats:chartIncomplete")}` : "")
    : unavailable;
  const busiestLabel = busiestDay
    ? t("stats:busiestDayValue", {
        date: formatTokenPeriod(busiestDay.period, "daily"),
        tokens: busiestTokens,
      })
    : unavailable;

  return (
    <section
      className="grid divide-y rounded-sm border sm:grid-cols-2 sm:divide-x sm:divide-y-0 xl:grid-cols-4"
      data-testid="token-usage-summary"
      aria-label={t("stats:tokenUsage")}
    >
      <SummaryValue
        label={t("stats:cost")}
        value={formatCost(usageAmount(metrics, "cost_subcents"), metrics.currency, unavailable)}
      />
      <SummaryValue
        label={t("stats:totalTokens")}
        value={formatTokens(usageAmount(metrics, "total_tokens"), unavailable)}
      />
      <SummaryValue
        label={t("stats:cacheReadShare")}
        value={cacheShare === null ? unavailable : percent.format(cacheShare)}
      />
      <SummaryValue label={t("stats:busiestDay")} value={busiestLabel} />
    </section>
  );
}

function SummaryValue({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0 px-3 py-3 sm:px-4">
      <div className="text-xs text-muted-foreground">{label}</div>
      <div className="mt-1 truncate text-base font-semibold tabular-nums" title={value}>
        {value}
      </div>
    </div>
  );
}

export function TokenUsagePartialData({
  limitations,
  onOpenDetails,
}: {
  limitations: TokenUsageLimitationKey[];
  onOpenDetails?: (trigger: HTMLButtonElement) => void;
}) {
  const { t } = useTranslation();
  if (limitations.length === 0) return null;
  return (
    <div
      className="rounded-sm border border-warning/40 bg-warning/5 text-sm"
      data-testid="token-usage-partial-data"
    >
      <Button
        type="button"
        variant="ghost"
        className="flex min-h-9 w-full cursor-pointer items-center justify-start gap-2 px-3 text-warning-foreground [@media(pointer:coarse)]:min-h-11"
        onClick={(event) => onOpenDetails?.(event.currentTarget)}
      >
        <IconAlertTriangle className="size-4 shrink-0" aria-hidden="true" />
        <span className="font-medium">{t("stats:partialData")}</span>
        <Badge variant="outline" className="ml-auto tabular-nums">
          {limitations.length}
        </Badge>
      </Button>
    </div>
  );
}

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
  const unavailable = t("common:unavailable");
  const rows = useMemo(
    () => presentRows(props.response, props.view, availableAgents, t),
    [availableAgents, props.response, props.view, t],
  );
  const viewLabels = viewLabelMap(t);
  const emptyForFilters = props.response.has_range_data && props.response.total_rows === 0;

  return (
    <Card className="rounded-sm" data-testid="token-usage-breakdown">
      <CardHeader className="gap-3 pb-2">
        <BreakdownControls
          view={props.view}
          onViewChange={props.onViewChange}
          provider={props.provider}
          onProviderChange={props.onProviderChange}
          agent={props.agent}
          onAgentChange={props.onAgentChange}
          agentOptions={props.agentOptions}
          availableAgents={availableAgents}
          providers={props.providers}
          viewLabels={viewLabels}
        />
      </CardHeader>
      <CardContent className="pt-0">
        {rows.length === 0 ? (
          <div className="flex flex-col items-start gap-2 py-6 text-sm text-muted-foreground">
            <p>{t(emptyForFilters ? "stats:noMatchingUsage" : "stats:noTokenUsageInRange")}</p>
            {emptyForFilters && (
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="min-h-9 cursor-pointer [@media(pointer:coarse)]:min-h-11"
                onClick={props.onClearFilters}
              >
                {t("stats:clearFilters")}
              </Button>
            )}
          </div>
        ) : (
          <TokenUsageTables
            rows={rows}
            totals={props.response.totals}
            view={props.view}
            unavailable={unavailable}
            onSort={props.onSort}
            sortKey={props.sortKey}
            sortDirection={props.sortDirection}
            viewLabels={viewLabels}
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
      </CardContent>
    </Card>
  );
}

function presentRows(
  response: TokenUsageResponse,
  view: TokenUsageView,
  agents: typeof NO_AGENTS,
  t: (key: string) => string,
): TokenUsageAggregate[] {
  return response.rows.map((row) => {
    const datedLabel = view === "monthly" ? row.period.slice(0, 7) : row.period;
    return {
      ...row,
      key:
        row.key ||
        (view === "agents" ? tokenUsageAgentEntryKey(row.agent) : tokenUsageEntryKey(row)),
      label: usageLabel(row, view, datedLabel, agents, t),
      secondary: view === "sessions" ? row.model : "",
      period: view === "daily" || view === "monthly" ? datedLabel : row.period,
    };
  });
}

function usageLabel(
  row: TokenUsageResponse["rows"][number],
  view: TokenUsageView,
  datedLabel: string,
  agents: typeof NO_AGENTS,
  t: (key: string) => string,
): string {
  if (view === "tasks") return row.task_title || row.task_id;
  if (view === "sessions") return row.session_id;
  if (view === "daily" || view === "monthly") return datedLabel;
  if (view === "agents") return usageAgentLabel(row.agent, agents, t);
  return row.model;
}

function viewLabelMap(t: (key: string) => string): Record<TokenUsageView, string> {
  return {
    models: t("stats:models"),
    agents: t("stats:agents"),
    daily: t("stats:days"),
    monthly: t("stats:months"),
    tasks: t("stats:tasks"),
    sessions: t("stats:sessions"),
  };
}

function BreakdownControls({
  view,
  onViewChange,
  provider,
  onProviderChange,
  agent,
  onAgentChange,
  agentOptions,
  availableAgents,
  providers,
  viewLabels,
}: {
  view: TokenUsageView;
  onViewChange: (view: TokenUsageView) => void;
  provider: string;
  onProviderChange: (provider: string) => void;
  agent: string;
  onAgentChange: (agent: string) => void;
  agentOptions: string[];
  availableAgents: typeof NO_AGENTS;
  providers: string[];
  viewLabels: Record<TokenUsageView, string>;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-wrap items-center justify-between gap-2">
      <CardTitle className="text-sm font-medium text-muted-foreground">
        {t("stats:tokenUsageBreakdown")}
      </CardTitle>
      <div className="flex min-w-0 items-center gap-2">
        <ViewSelector view={view} onChange={onViewChange} viewLabels={viewLabels} />
        <AgentSelector
          agent={agent}
          onChange={onAgentChange}
          options={agentOptions}
          availableAgents={availableAgents}
        />
        <ProviderSelector provider={provider} onChange={onProviderChange} providers={providers} />
      </div>
    </div>
  );
}

function ViewSelector({
  view,
  onChange,
  viewLabels,
}: {
  view: TokenUsageView;
  onChange: (view: TokenUsageView) => void;
  viewLabels: Record<TokenUsageView, string>;
}) {
  const { t } = useTranslation();
  return (
    <>
      <div className="hidden min-w-0 overflow-x-auto md:block">
        <Tabs value={view} onValueChange={(value) => onChange(value as TokenUsageView)}>
          <TabsList className="h-7" variant="line">
            {VIEW_KEYS.map((key) => (
              <TabsTrigger key={key} value={key} className="h-6 cursor-pointer px-2 text-xs">
                {viewLabels[key]}
              </TabsTrigger>
            ))}
          </TabsList>
        </Tabs>
      </div>
      <div className="md:hidden">
        <Select value={view} onValueChange={(value) => onChange(value as TokenUsageView)}>
          <SelectTrigger className="min-h-11 w-24" aria-label={t("stats:view")}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {VIEW_KEYS.map((key) => (
              <SelectItem key={key} value={key}>
                {viewLabels[key]}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>
    </>
  );
}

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
      <SelectTrigger className="min-h-11 w-32 md:min-h-0" aria-label={t("stats:provider")}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value="all">{t("stats:allProviders")}</SelectItem>
        {providers.map((value) => (
          <SelectItem key={value} value={value}>
            {value === UNKNOWN_PROVIDER ? t("common:unknown") : value}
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
      <SelectTrigger className="min-h-11 w-36 md:min-h-0" aria-label={t("stats:agentFilter")}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        <SelectItem value="all">{t("stats:allAgents")}</SelectItem>
        {listed.map((value) => (
          <SelectItem key={value} value={value}>
            {value === "unknown" ? t("common:unknown") : usageAgentLabel(value, availableAgents, t)}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  );
}
