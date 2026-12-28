"use client";

import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { formatDateTime } from "@/lib/i18n/formats";
import type { WorkflowUsageMeasure, WorkflowUsageVisit } from "@/lib/types/workflow-usage";
import {
  formatCompactTokens,
  formatMetric,
  formatWorkflowDuration,
  markPartial,
  type WorkflowUsageMetric,
} from "@/lib/utils/workflow-usage";
import { formatUsageCost } from "@/lib/utils/conversation-usage";
import { visitEnd, visitRangeText } from "./workflow-usage-visit-time";

/** Explains an unknown or incomplete value instead of showing it as zero. */
export function UsageMeasureNotes({ measure }: { measure: WorkflowUsageMeasure }) {
  const { t } = useTranslation();
  const notes: string[] = [];
  const cost = measure.usage.cost;
  if (!cost) {
    notes.push(t("task:workflowUsage.noPrice"));
  } else if (cost.partial) {
    notes.push(
      t("task:workflowUsage.unpricedTurns", {
        unpriced: measure.unpriced_turns,
        count: measure.turns,
      }),
    );
  }
  if (measure.closing_unknown) notes.push(t("task:workflowUsage.closingUnknown"));
  else if (measure.turns === 0 && measure.waiting) {
    notes.push(
      t("task:workflowUsage.waitingNoTurns", {
        duration: formatWorkflowDuration(t, measure.waiting.ms),
      }),
    );
  }
  if (notes.length === 0) return null;
  return (
    <span className="block text-xs text-muted-foreground">
      {notes.map((note) => (
        <span key={note} className="block">
          {note}
        </span>
      ))}
    </span>
  );
}

function VisitFact({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline justify-between gap-3">
      <dt className="shrink-0 text-muted-foreground">{label}</dt>
      <dd className="min-w-0 break-words text-right tabular-nums">{value}</dd>
    </div>
  );
}

function endedText(t: TFunction, visit: WorkflowUsageVisit) {
  const end = visitEnd(visit);
  if (end) return formatDateTime(end);
  return visit.current ? t("task:workflowUsage.now") : t("task:workflowUsage.unknown");
}

function useVisitFacts(visit: WorkflowUsageVisit): [string, string][] {
  const { t } = useTranslation();
  const profiles = useAppStore((state) => state.agentProfiles.items);
  const { measure } = visit;
  const unknown = t("task:workflowUsage.unknown");
  const duration = (value?: { ms: number; partial?: boolean }) =>
    value ? markPartial(formatWorkflowDuration(t, value.ms), value.partial) : unknown;
  const names = visit.agent_profile_ids.map(
    (id) => profiles.find((profile) => profile.id === id)?.label ?? id,
  );
  const facts: [string, string][] = [
    [t("task:workflowUsage.started"), formatDateTime(visit.entered_at)],
    [t("task:workflowUsage.ended"), endedText(t, visit)],
    [t("task:workflowUsage.active"), duration(measure.active)],
    [t("task:workflowUsage.waiting"), duration(measure.waiting)],
    [t("task:workflowUsage.turns"), String(measure.turns)],
    [t("task:workflowUsage.tokens"), formatCompactTokens(measure.usage.tokens.total)],
    [t("task:workflowUsage.estCost"), formatMetric(t, measure, "cost")],
    [t("task:workflowUsage.sessions"), String(visit.session_ids.length)],
  ];
  if (names.length > 0) facts.push([t("task:workflowUsage.agents"), names.join(", ")]);
  if (visit.models.length > 0) {
    facts.push([t("task:workflowUsage.models"), visit.models.join(", ")]);
  }
  return facts;
}

function useCategoryFacts(visit: WorkflowUsageVisit): [string, string][] {
  const { t } = useTranslation();
  const { tokens, cost_sources: sources } = visit.measure.usage;
  const facts: [string, string][] = [
    [t("task:conversationUsage.input"), formatCompactTokens(tokens.in)],
    [t("task:conversationUsage.cachedRead"), formatCompactTokens(tokens.cached_read)],
    [t("task:conversationUsage.cachedWrite"), formatCompactTokens(tokens.cached_write)],
    [t("task:conversationUsage.output"), formatCompactTokens(tokens.out)],
    [t("task:conversationUsage.reasoning"), formatCompactTokens(tokens.thought)],
  ];
  if (Number(tokens.reasoning_included ?? 0) > 0) {
    facts.push([
      t("task:workflowUsage.reasoningIncluded"),
      formatCompactTokens(tokens.reasoning_included ?? "0"),
    ]);
  }
  if (visit.child) {
    const childCost = formatUsageCost(visit.child.cost?.subcents);
    facts.push([
      t("task:conversationUsage.child"),
      t("task:workflowUsage.childAmount", {
        tokens: formatCompactTokens(visit.child.tokens.total),
        cost: childCost
          ? markPartial(childCost, visit.child.cost?.partial)
          : t("task:workflowUsage.unknown"),
      }),
    ]);
  }
  if (sources) {
    const labels: Record<string, string> = {
      models_dev_list: t("task:conversationUsage.estimatedCost"),
      provider_reported: t("task:conversationUsage.providerReportedCost"),
    };
    const names = Object.keys(sources).map(
      (source) => labels[source] ?? t("task:conversationUsage.costUnavailable"),
    );
    facts.push([t("task:conversationUsage.priceSource"), [...new Set(names)].join(", ")]);
  }
  return facts;
}

/** Waiting split by recorded reason; the rest is unclassified. */
function useWaitingFacts(visit: WorkflowUsageVisit): [string, string][] {
  const { t } = useTranslation();
  const waiting = visit.measure.waiting?.ms;
  if (!waiting) return [];
  const labels: Record<string, string> = {
    permission: t("task:workflowUsage.reasonPermission"),
    user_input: t("task:workflowUsage.reasonUserInput"),
    external: t("task:workflowUsage.reasonExternal"),
  };
  let rest = waiting;
  const facts: [string, string][] = [];
  for (const [reason, ms] of Object.entries(visit.waiting_reasons ?? {})) {
    rest -= ms;
    facts.push([labels[reason] ?? reason, formatWorkflowDuration(t, ms)]);
  }
  if (rest >= 1000) {
    facts.push([t("task:workflowUsage.reasonUnclassified"), formatWorkflowDuration(t, rest)]);
  }
  return facts;
}

function DetailFacts({ visit }: { visit: WorkflowUsageVisit }) {
  const facts = [...useWaitingFacts(visit), ...useCategoryFacts(visit)];
  return facts.map(([label, value]) => <VisitFact key={label} label={label} value={value} />);
}

export function VisitDetails({
  visit,
  detailed,
}: {
  visit: WorkflowUsageVisit;
  detailed?: boolean;
}) {
  const facts = useVisitFacts(visit);
  return (
    <dl className="space-y-1 pb-2 text-xs" data-testid="workflow-usage-visit-details">
      {facts.map(([label, value]) => (
        <VisitFact key={label} label={label} value={value} />
      ))}
      {detailed && <DetailFacts visit={visit} />}
    </dl>
  );
}

export function WorkflowUsageVisitRow({
  visit,
  metric,
  open,
  onToggle,
  detailed,
}: {
  visit: WorkflowUsageVisit;
  metric: WorkflowUsageMetric;
  open: boolean;
  onToggle: () => void;
  detailed?: boolean;
}) {
  const { t } = useTranslation();
  const { start, end } = visitRangeText(t, visit);
  return (
    <li data-testid="workflow-usage-visit">
      <button
        type="button"
        className="flex min-h-11 w-full cursor-pointer items-center justify-between gap-3 text-left text-xs focus-visible:ring-1 focus-visible:ring-ring pointer-fine:min-h-7"
        aria-expanded={open}
        onClick={onToggle}
      >
        <span className="min-w-0">
          <span className="font-medium">
            {t("task:workflowUsage.visitNumber", { number: visit.number })}
          </span>
          <span className="ml-2 text-muted-foreground">{`${start} - ${end}`}</span>
          {visit.number > 1 && (
            <span className="ml-2 text-muted-foreground">{t("task:workflowUsage.return")}</span>
          )}
        </span>
        <span className="shrink-0 tabular-nums">{formatMetric(t, visit.measure, metric)}</span>
      </button>
      {open && <VisitDetails visit={visit} detailed={detailed} />}
    </li>
  );
}
