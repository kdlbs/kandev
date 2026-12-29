"use client";

import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { IconChevronDown, IconChevronRight } from "@tabler/icons-react";
import { useAppStore } from "@/components/state-provider";
import { formatDateTime, formatNumber } from "@/lib/i18n/formats";
import type {
  WorkflowUsageAmounts,
  WorkflowUsageMeasure,
  WorkflowUsageVisit,
} from "@/lib/types/workflow-usage";
import {
  formatCompactTokens,
  formatMetric,
  hasAgentWork,
  markPartial,
  type WorkflowUsageMetric,
} from "@/lib/utils/workflow-usage";
import { formatUsageCost } from "@/lib/utils/conversation-usage";

type Facts = [label: string, value: string][];

/** Says why a cost is unknown or incomplete. */
export function UsageCostNote({ measure }: { measure: WorkflowUsageMeasure }) {
  const { t } = useTranslation();
  const { cost, unpriced_events: unpricedEvents } = measure.usage;
  if (!cost && unpricedEvents === 0) return null;
  if (cost && (!cost.partial || measure.unpriced_turns === 0)) return null;
  return (
    <span className="block text-xs text-muted-foreground">
      {cost
        ? t("task:workflowUsage.unpricedTurns", {
            unpriced: measure.unpriced_turns,
            count: measure.turns,
          })
        : t("task:workflowUsage.noPrice")}
    </span>
  );
}

function endedText(t: TFunction, visit: WorkflowUsageVisit) {
  const end = visit.exited_at ?? visit.closed_at;
  if (end) return formatDateTime(end);
  return visit.current ? t("task:workflowUsage.now") : t("task:workflowUsage.unknown");
}

function useVisitFacts(visit: WorkflowUsageVisit): Facts {
  const { t } = useTranslation();
  const profiles = useAppStore((state) => state.agentProfiles.items);
  const names = visit.agent_profile_ids.map(
    (id) => profiles.find((profile) => profile.id === id)?.label ?? id,
  );
  const facts: Facts = [
    [t("task:workflowUsage.started"), formatDateTime(visit.entered_at)],
    [t("task:workflowUsage.ended"), endedText(t, visit)],
    [t("task:workflowUsage.sessions"), formatNumber(visit.session_ids.length)],
  ];
  if (names.length > 0) facts.push([t("task:workflowUsage.agents"), names.join(", ")]);
  if (visit.models.length > 0) {
    facts.push([t("task:workflowUsage.models"), visit.models.join(", ")]);
  }
  return facts;
}

function useAmountFacts({ measure }: WorkflowUsageVisit): Facts {
  const { t } = useTranslation();
  return [
    [t("task:workflowUsage.agentTime"), formatMetric(t, measure, "time")],
    [t("task:workflowUsage.turns"), formatMetric(t, measure, "turns")],
    [t("task:workflowUsage.tokens"), formatMetric(t, measure, "tokens")],
    [t("task:workflowUsage.estCost"), formatMetric(t, measure, "cost")],
  ];
}

function useTokenFacts({ measure }: WorkflowUsageVisit): Facts {
  const { t } = useTranslation();
  if (measure.usage.events === 0 || measure.usage.tokens_unavailable) return [];
  const { tokens, tokens_partial: partial } = measure.usage;
  const format = (value: string) => markPartial(formatCompactTokens(value), partial);
  const facts: Facts = [
    [t("task:conversationUsage.cachedRead"), format(tokens.cached_read)],
    [t("task:conversationUsage.input"), format(tokens.in)],
    [t("task:conversationUsage.cachedWrite"), format(tokens.cached_write)],
    [t("task:conversationUsage.output"), format(tokens.out)],
  ];
  if (Number(tokens.thought) > 0) {
    facts.push([t("task:conversationUsage.reasoningTokens"), format(tokens.thought)]);
  }
  if (Number(tokens.reasoning_included ?? 0) > 0) {
    facts.push([
      t("task:workflowUsage.reasoningIncluded"),
      format(tokens.reasoning_included ?? "0"),
    ]);
  }
  return facts;
}

/** The visit's own part and its child agents' part, then where prices came from. */
function useSourceFacts(visit: WorkflowUsageVisit): Facts {
  const { t } = useTranslation();
  const { usage } = visit.measure;
  const facts: Facts = [];
  const amount = (tokens: string | null, cost: WorkflowUsageAmounts["cost"]) => {
    const text = formatUsageCost(cost?.subcents);
    return t("task:workflowUsage.childAmount", {
      tokens: tokens ?? t("task:workflowUsage.unknown"),
      cost: text ? markPartial(text, cost?.partial) : t("task:workflowUsage.unknown"),
    });
  };
  if (visit.child) {
    const { child } = visit;
    const childTokens = Number(child.tokens.total);
    const ownCost = usage.cost && {
      subcents: String(Number(usage.cost.subcents) - Number(child.cost?.subcents ?? 0)),
      partial: usage.cost.partial,
    };
    // A child without tokens leaves the own share a lower bound.
    const ownTokens = usage.tokens_unavailable
      ? null
      : markPartial(
          formatCompactTokens(String(Number(usage.tokens.total) - childTokens)),
          usage.tokens_partial || child.tokens_unavailable,
        );
    const childText = child.tokens_unavailable
      ? null
      : markPartial(formatCompactTokens(String(childTokens)), child.tokens_partial);
    facts.push([t("task:workflowUsage.ownUsage"), amount(ownTokens, ownCost)]);
    facts.push([t("task:conversationUsage.child"), amount(childText, child.cost)]);
  }
  if (usage.cost_sources) {
    const labels: Record<string, string> = {
      models_dev_list: t("task:conversationUsage.estimatedCost"),
      estimated: t("task:conversationUsage.estimatedCost"),
      reported: t("task:conversationUsage.providerReportedCost"),
      provider_reported: t("task:conversationUsage.providerReportedCost"),
    };
    const names = Object.keys(usage.cost_sources).map(
      (source) => labels[source] ?? t("task:conversationUsage.costUnavailable"),
    );
    facts.push([t("task:conversationUsage.priceSource"), [...new Set(names)].join(", ")]);
  }
  return facts;
}

function FactGroup({ facts }: { facts: Facts }) {
  return (
    <dl className="min-w-0 space-y-1">
      {facts.map(([label, value]) => (
        <div key={label} className="flex items-baseline justify-between gap-3">
          <dt className="shrink-0 text-muted-foreground">{label}</dt>
          <dd className="min-w-0 break-words text-right tabular-nums">{value}</dd>
        </div>
      ))}
    </dl>
  );
}

export function VisitDetails({ visit }: { visit: WorkflowUsageVisit }) {
  const groups = [
    useVisitFacts(visit),
    useAmountFacts(visit),
    useTokenFacts(visit),
    useSourceFacts(visit),
  ];
  return (
    <div
      className="mb-2 grid grid-cols-[repeat(auto-fit,minmax(min(13rem,100%),1fr))] gap-x-6 gap-y-3 rounded-md bg-muted/50 px-3 py-2.5 text-xs"
      data-testid="workflow-usage-visit-details"
    >
      {groups
        .filter((facts) => facts.length > 0)
        .map((facts) => (
          <FactGroup key={facts[0][0]} facts={facts} />
        ))}
    </div>
  );
}

function visitSummary(t: TFunction, visit: WorkflowUsageVisit) {
  if (!hasAgentWork(visit.measure)) return t("task:workflowUsage.noAgentWork");
  const duration = formatMetric(t, visit.measure, "time");
  return visit.number > 1
    ? t("task:workflowUsage.agentTimeReturned", { duration })
    : t("task:workflowUsage.agentTimeAmount", { duration });
}

export function WorkflowUsageVisitRow({
  visit,
  metric,
  open,
  onToggle,
}: {
  visit: WorkflowUsageVisit;
  metric: WorkflowUsageMetric;
  open: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslation();
  const Chevron = open ? IconChevronDown : IconChevronRight;
  return (
    <li data-testid="workflow-usage-visit">
      <button
        type="button"
        className="flex min-h-11 w-full cursor-pointer items-center gap-2 text-left text-xs focus-visible:ring-1 focus-visible:ring-ring pointer-fine:min-h-6"
        aria-expanded={open}
        onClick={onToggle}
      >
        <span className="min-w-0 flex-1 truncate">
          {t("task:workflowUsage.visitNumber", { number: visit.number })}
          <span className="ml-2 text-muted-foreground">{visitSummary(t, visit)}</span>
        </span>
        {hasAgentWork(visit.measure) && (
          <span className="shrink-0 font-medium tabular-nums">
            {formatMetric(t, visit.measure, metric)}
          </span>
        )}
        <Chevron className="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
      </button>
      {open && <VisitDetails visit={visit} />}
    </li>
  );
}
