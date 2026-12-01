"use client";

import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { usePathname, useRouter } from "@/lib/routing/client-router";
import { IconPlus, IconRobot, IconSitemap } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useAppStore } from "@/components/state-provider";
import {
  selectOfficeAgentProfiles,
  selectOfficeInboxItems,
} from "@/lib/state/slices/office/selectors";
import { useInOffice } from "@/hooks/use-in-office";
import { cn } from "@/lib/utils";
import type { AgentProfile } from "@/lib/state/slices/office/types";
import { selectActiveSessionsForAgent } from "@/lib/state/slices/session/selectors";
import { AgentAvatar } from "@/app/office/components/agent-avatar";
import { AgentStatusDot } from "@/app/office/agents/components/agent-status-dot";
import { LiveAgentIndicator } from "@/app/office/agents/components/live-agent-indicator";
import {
  APP_SIDEBAR_SECTION_IDS,
  SIDEBAR_ITEM_ACTIVE,
  SIDEBAR_ITEM_INACTIVE,
} from "../app-sidebar-constants";
import { AppSidebarSection } from "../app-sidebar-section";

type AgentsSectionProps = {
  collapsed: boolean;
};

// This section owns no fetching: `useOfficeWorkspaceData` (mounted in
// `AppSidebar`) loads the agents, keyed by workspace, and the selector only
// ever exposes the active workspace's list — nothing to clear on a switch.

function AgentsSectionHeaderAction({ router }: { router: { push: (path: string) => void } }) {
  const { t } = useTranslation();
  return (
    <div className="flex items-center gap-0.5">
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            asChild
            variant="ghost"
            size="icon"
            className="h-5 w-5 cursor-pointer"
            aria-label={t("sidebar:agentTopology")}
          >
            <Link href="/office/workspace/org">
              <IconSitemap className="h-3 w-3 text-muted-foreground/60" />
            </Link>
          </Button>
        </TooltipTrigger>
        <TooltipContent>{t("sidebar:agentTopology")}</TooltipContent>
      </Tooltip>
      <Tooltip>
        <TooltipTrigger asChild>
          <Button
            variant="ghost"
            size="icon"
            className="h-5 w-5 cursor-pointer"
            aria-label={t("sidebar:addAgent")}
            onClick={() => router.push("/office/agents")}
          >
            <IconPlus className="h-3 w-3 text-muted-foreground/60" />
          </Button>
        </TooltipTrigger>
        <TooltipContent>{t("sidebar:addAgent")}</TooltipContent>
      </Tooltip>
    </div>
  );
}

export function AgentsSection({ collapsed }: AgentsSectionProps) {
  const { t } = useTranslation();
  const router = useRouter();
  const inOffice = useInOffice();
  const visibleAgents = useAppStore(selectOfficeAgentProfiles);

  if (!inOffice) return null;

  return (
    <AppSidebarSection
      id={APP_SIDEBAR_SECTION_IDS.agents}
      label={t("common:agents")}
      collapsed={collapsed}
      icon={IconRobot}
      headerAction={<AgentsSectionHeaderAction router={router} />}
      headerActionVisibility="always"
      defaultExpanded
    >
      {visibleAgents.length === 0 ? (
        <p className="px-3 py-2 text-xs text-muted-foreground">{t("sidebar:noAgentsYet")}</p>
      ) : (
        visibleAgents.map((agent) => <AgentRow key={agent.id} agent={agent} />)
      )}
    </AppSidebarSection>
  );
}

function AgentRow({ agent }: { agent: AgentProfile }) {
  const { t } = useTranslation();
  const pathname = usePathname();
  const href = `/office/agents/${agent.id}`;
  const isActive = pathname === href;
  const liveCount = useAppStore((s) => selectActiveSessionsForAgent(s, agent.id));
  const inboxItems = useAppStore(selectOfficeInboxItems);
  const errors = inboxItems.filter(
    (item) => item.type === "agent_run_failed" && item.payload?.agent_profile_id === agent.id,
  );
  const runId = errors[0]?.payload?.run_id;
  const runsHref = `${href}/runs`;
  const errorHref = typeof runId === "string" && runId ? `${runsHref}/${runId}` : runsHref;
  const isAutoPaused = (agent.pauseReason ?? "").startsWith("Auto-paused:");
  const badgeClass =
    "rounded-full bg-red-500/15 text-red-600 dark:text-red-400 px-1.5 py-0.5 text-[10px] font-medium";

  return (
    <div
      className={cn(
        "relative flex items-center gap-2.5 px-2.5 py-1.5 text-[13px] font-medium rounded-md",
        isActive ? SIDEBAR_ITEM_ACTIVE : SIDEBAR_ITEM_INACTIVE,
      )}
    >
      <Link
        href={href}
        title={isAutoPaused ? agent.pauseReason : undefined}
        className="flex min-w-0 flex-1 cursor-pointer items-center gap-2.5 after:absolute after:inset-0"
      >
        <AgentAvatar role={agent.role} name={agent.name} size="sm" />
        <span className="truncate">{agent.name}</span>
      </Link>
      {isAutoPaused ? (
        <span data-testid="sidebar-agent-paused-badge" className={badgeClass}>
          {t("sidebar:pausedBadge")}
        </span>
      ) : null}
      {!isAutoPaused && errors.length > 0 ? (
        <Link
          href={errorHref}
          className={cn(badgeClass, "relative cursor-pointer hover:underline")}
        >
          {t("sidebar:runErrors", { count: errors.length })}
        </Link>
      ) : null}
      {liveCount > 0 && <LiveAgentIndicator count={liveCount} />}
      {liveCount === 0 && !isAutoPaused && errors.length === 0 && (
        <AgentStatusDot status={agent.status} />
      )}
    </div>
  );
}
