"use client";

import Link from "@/components/routing/app-link";
import { Badge } from "@kandev/ui/badge";
import { Card, CardContent } from "@kandev/ui/card";
import type { AgentProfile } from "@/lib/state/slices/office/types";
import { AgentAvatar } from "../../components/agent-avatar";
// (path from /agents/components/ → /office/components/ resolves correctly)
import { AgentStatusDot } from "./agent-status-dot";
import { AgentRoleBadge } from "./agent-role-badge";
import { BudgetGauge } from "./budget-gauge";
import { useTranslation } from "react-i18next";

type AgentCardProps = {
  agent: AgentProfile;
};

export function AgentCard({ agent }: AgentCardProps) {
  const { t } = useTranslation();
  const isPending = agent.status === "pending_approval";
  return (
    <Link href={`/office/agents/${agent.id}`} className="cursor-pointer">
      <Card
        className={`hover:border-primary/50 transition-colors${isPending ? " opacity-70" : ""}`}
      >
        <CardContent className="flex items-start gap-3 pt-4 pb-4">
          <AgentAvatar role={agent.role} name={agent.name} size="lg" />
          <div className="flex-1 min-w-0">
            <div className="flex items-center gap-2">
              <span className="text-sm font-medium truncate">{agent.name}</span>
              <AgentStatusDot status={agent.status} />
              {isPending && (
                <Badge className="bg-orange-100 text-orange-700 dark:bg-orange-900/50 dark:text-orange-300 text-xs">
                  {t("office:pendingApproval")}
                </Badge>
              )}
            </div>
            <div className="flex items-center gap-2 mt-1">
              <AgentRoleBadge role={agent.role} />
              {agent.desiredSkills && agent.desiredSkills.length > 0 && (
                <span className="text-xs text-muted-foreground">
                  {t("office:skillCount", { count: agent.desiredSkills.length })}
                </span>
              )}
            </div>
            <BudgetGauge budgetCents={agent.budgetMonthlyCents} className="mt-2" />
          </div>
        </CardContent>
      </Card>
    </Link>
  );
}
