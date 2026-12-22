"use client";

import { useId } from "react";
import { useTranslation } from "react-i18next";
import Link from "@/components/routing/app-link";
import { usePathname, useRouter } from "@/lib/routing/client-router";
import { IconMessageCircle, IconPlus, IconRobot, IconSitemap } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@kandev/ui/dropdown-menu";
import { Tooltip, TooltipContent, TooltipTrigger } from "@kandev/ui/tooltip";
import { useAppStore } from "@/components/state-provider";
import {
  selectOfficeAgentProfiles,
  selectOfficeInboxItems,
} from "@/lib/state/slices/office/selectors";
import { useAgentChatStatuses } from "@/hooks/domains/office/use-agent-chat-status";
import { agentChatPath } from "@/lib/api/domains/office-agent-chat";
import { useInOffice } from "@/hooks/use-in-office";
import { hasScope, SCOPE } from "@/lib/types/team-access";
import { cn } from "@/lib/utils";
import type { AgentProfile, InboxItem } from "@/lib/state/slices/office/types";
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

const AGENT_ALERT_BADGE =
  "inline-flex items-center rounded-full bg-red-500/15 text-red-600 dark:text-red-400 px-1.5 py-0.5 text-[10px] font-medium";
const AGENT_ERROR_BADGE_CONTROL =
  "relative z-10 inline-flex shrink-0 items-center justify-center cursor-pointer [@media(pointer:coarse)]:min-h-11 [@media(pointer:coarse)]:min-w-11";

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

  const workspaceId = useAppStore(
    (s) =>
      s.workspaces.items.find(
        (w) => w.id === s.workspaces.activeId && hasScope(w.scopes, SCOPE.workspaceManage),
      )?.id,
  );
  const chatStatus = useAgentChatStatuses(inOffice ? workspaceId : undefined);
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
        visibleAgents.map((agent) => (
          <AgentRow
            key={agent.id}
            agent={agent}
            chat={chatStatus(agent.id, agentChatPath(agent.workspaceId, agent.id))}
          />
        ))
      )}
    </AppSidebarSection>
  );
}

type ChatIndicator = { status?: string; unread: boolean };
function chatAppearance(chat: ChatIndicator) {
  switch (chat.status) {
    case "claimed":
    case "queued":
      return ["text-amber-500", "chat:queued"];
    case "retrying":
      return ["text-amber-500", "office:retrying"];
    case "running":
      return ["text-cyan-500 dark:text-cyan-400", "task:working"];
    case "undelivered":
    case "failed":
      return ["text-red-600 dark:text-red-400", "office:failed"];
    case "cancelled":
      return ["text-muted-foreground", "office:runStatusCancelled"];
    default:
      return chat.unread ? ["text-blue-500", "task:newMessages"] : ["text-muted-foreground", ""];
  }
}
function AgentRow({ agent, chat }: { agent: AgentProfile; chat: ChatIndicator }) {
  const { t } = useTranslation();
  const agentNameId = useId();
  const pathname = usePathname();
  const href = `/office/agents/${agent.id}`;
  const chatHref = href + "/chat";
  const isActive = pathname === href || pathname === chatHref;
  const liveCount = useAppStore((s) => selectActiveSessionsForAgent(s, agent.id));
  const inboxItems = useAppStore(selectOfficeInboxItems);
  const errors = inboxItems.filter(
    (item) => item.type === "agent_run_failed" && item.payload?.agent_profile_id === agent.id,
  );
  const isAutoPaused = (agent.pauseReason ?? "").startsWith("Auto-paused:");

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
        <span id={agentNameId} className="truncate">
          {agent.name}
        </span>
      </Link>
      {isAutoPaused ? (
        <span data-testid="sidebar-agent-paused-badge" className={AGENT_ALERT_BADGE}>
          {t("sidebar:pausedBadge")}
        </span>
      ) : (
        <AgentErrorBadge errors={errors} runsHref={`${href}/runs`} agentNameId={agentNameId} />
      )}
      {liveCount > 0 && <LiveAgentIndicator count={liveCount} />}
      {liveCount === 0 && !isAutoPaused && errors.length === 0 && (
        <AgentStatusDot status={agent.status} />
      )}
      <AgentChatLink agent={agent} chat={chat} href={chatHref} active={pathname === chatHref} />
    </div>
  );
}

function AgentChatLink({
  agent,
  chat,
  href,
  active,
}: {
  agent: AgentProfile;
  chat: ChatIndicator;
  href: string;
  active: boolean;
}) {
  const { t } = useTranslation();
  const [chatColor, statusLabel] = chatAppearance(chat);
  const description = [
    statusLabel && t(statusLabel),
    chat.unread && statusLabel !== "task:newMessages" && t("task:newMessages"),
  ]
    .filter(Boolean)
    .join(" · ");
  const canChat = useAppStore((s) =>
    hasScope(
      s.workspaces.items.find((w) => w.id === agent.workspaceId)?.scopes,
      SCOPE.workspaceManage,
    ),
  );
  if (!canChat) return null;
  return (
    <Link
      href={href + "?workspaceId=" + encodeURIComponent(agent.workspaceId)}
      aria-current={active ? "page" : undefined}
      aria-label={agent.name + " " + t("task:chat")}
      title={[t("task:chat"), description].filter(Boolean).join(" · ")}
      aria-description={description || undefined}
      className={cn(
        AGENT_ERROR_BADGE_CONTROL,
        "size-6 rounded hover:bg-accent focus-visible:ring-2 max-md:min-h-11 max-md:min-w-11",
        chatColor,
      )}
    >
      <IconMessageCircle size={16} />
      {chat.unread && (
        <span
          aria-hidden="true"
          className="absolute right-0.5 top-0.5 size-1.5 rounded-full bg-blue-500"
        />
      )}
    </Link>
  );
}

function AgentErrorBadge({
  errors,
  runsHref,
  agentNameId,
}: {
  errors: InboxItem[];
  runsHref: string;
  agentNameId: string;
}) {
  const { t } = useTranslation();
  const badgeLabelId = useId();
  const runs = errors.map((error) => {
    const runId = typeof error.payload?.run_id === "string" ? error.payload.run_id : "";
    return {
      key: error.id,
      href: runId ? `${runsHref}/${runId}` : runsHref,
      label: error.description || error.title,
      shortId: runId.slice(0, 8),
    };
  });
  const firstRun = runs[0];
  if (!firstRun) return null;

  const label = t("sidebar:runErrors", { count: runs.length });
  const labelledBy = `${agentNameId} ${badgeLabelId}`;
  const className = cn(AGENT_ERROR_BADGE_CONTROL, "hover:underline");
  if (runs.length === 1) {
    return (
      <Link href={firstRun.href} className={className} aria-labelledby={labelledBy}>
        <span id={badgeLabelId} className={AGENT_ALERT_BADGE}>
          {label}
        </span>
      </Link>
    );
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button type="button" className={className} aria-labelledby={labelledBy}>
          <span id={badgeLabelId} className={AGENT_ALERT_BADGE}>
            {label}
          </span>
        </button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-72">
        {runs.map((run) => (
          <DropdownMenuItem asChild key={run.key}>
            <Link
              href={run.href}
              className="min-h-7 cursor-pointer [@media(pointer:coarse)]:min-h-11"
            >
              <span className="min-w-0 flex-1 truncate" title={run.label}>
                {run.label}
              </span>
              {run.shortId && (
                <span className="shrink-0 font-mono text-xs text-muted-foreground">
                  {run.shortId}
                </span>
              )}
            </Link>
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  );
}
