"use client";

import { useMemo } from "react";
import { Badge } from "@kandev/ui/badge";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useAppStore } from "@/components/state-provider";
import { selectOfficeAgentProfiles } from "@/lib/state/slices/office/selectors";
import type { Task, TaskDecision } from "@/app/office/tasks/[id]/types";
import { useTranslation } from "react-i18next";

// computePendingApprovers returns the names of approvers who have not
// recorded an active "approved" decision. Used to render the gated
// status badge tooltip when the task sits in `in_review`.
export function computePendingApprovers(
  task: Pick<Task, "approvers" | "decisions" | "requiresHumanApproval">,
  agentNames: Record<string, string>,
  humanLabel: string,
): string[] {
  const approvedAgents = new Set(
    task.decisions
      .filter(
        (d) => d.deciderType === "agent" && d.role === "approver" && d.decision === "approved",
      )
      .map((d) => d.deciderId),
  );
  const humanApproved = task.decisions.some(
    (d) => d.deciderType === "user" && d.role === "approver" && d.decision === "approved",
  );
  const pending = task.approvers
    .filter((id) => !approvedAgents.has(id))
    .map((id) => agentNames[id] ?? id);
  if (task.requiresHumanApproval && !humanApproved) {
    pending.push(humanLabel);
  }
  return pending;
}

// pickActiveDecisions reduces a decisions list to the most recent
// active (non-superseded) decision per (decider, role). The server
// already only sends active rows, but this helper is exported so
// component tests can reuse the same selector logic.
export function pickActiveDecisions(decisions: TaskDecision[]): TaskDecision[] {
  const seen = new Map<string, TaskDecision>();
  for (const d of decisions) {
    const key = `${d.deciderType}:${d.deciderId}:${d.role}`;
    const prev = seen.get(key);
    if (!prev || prev.createdAt < d.createdAt) seen.set(key, d);
  }
  return Array.from(seen.values());
}

type PendingApprovalBadgeProps = {
  task: Task;
};

export function PendingApprovalBadge({ task }: PendingApprovalBadgeProps) {
  const { t } = useTranslation();
  const agents = useAppStore(selectOfficeAgentProfiles);
  const agentLookup = useMemo(() => {
    const map: Record<string, string> = {};
    for (const a of agents) map[a.id] = a.name;
    return map;
  }, [agents]);

  const humanLabel = t("common:you");
  const pending = useMemo(
    () => computePendingApprovers(task, agentLookup, humanLabel),
    [task, agentLookup, humanLabel],
  );

  if (task.status !== "in_review" || pending.length === 0) return null;

  const label = t("task:awaitingApprovalFromAgents", { count: pending.length });

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Badge
          variant="outline"
          className="h-auto min-h-5 max-w-full cursor-help whitespace-normal break-words text-xs"
          data-testid="pending-approval-badge"
        >
          {label}
        </Badge>
      </TooltipTrigger>
      <TooltipContent data-testid="pending-approval-tooltip">{pending.join(", ")}</TooltipContent>
    </Tooltip>
  );
}
