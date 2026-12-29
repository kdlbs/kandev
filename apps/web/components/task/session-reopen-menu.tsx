"use client";

import { useCallback, useMemo } from "react";
import { IconMessagePlus, IconStar } from "@tabler/icons-react";
import {
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
} from "@kandev/ui/dropdown-menu";
import { useAppStore } from "@/components/state-provider";
import { useDockviewStore } from "@/lib/state/dockview-store";
import { useTaskSessions } from "@/hooks/use-task-sessions";
import { addSessionPanel } from "@/lib/state/dockview-panel-actions";
import { getSessionStateIcon } from "@/lib/ui/state-icons";
import { AgentLogo } from "@/components/agent-logo";
import { markSessionTabUserActivationIntent } from "@/components/task/session-tab-activation-intent";
import { clearHiddenSessionPanel } from "./dockview-hidden-session-panels";
import { useSessionTitles } from "./use-session-titles";
import { useSessionPendingInput } from "@/hooks/use-task-pending-input";
import type { ForegroundActivity, TaskSession, TaskSessionState } from "@/lib/types/http";
import type { AgentProfileOption } from "@/lib/state/slices";
import { useTranslation } from "react-i18next";
import { t } from "@/lib/i18n";

type AgentInfo = { label: string; agentName: string };

/**
 * Whether the reopen-menu row should render a state icon for `session`.
 *
 * An actionable pending prompt surfaces for RUNNING and WAITING_FOR_INPUT
 * sessions. Background-running also reads distinctly (the shared background
 * spinner), never as done. STARTING stays icon-less, and stale pending data
 * cannot override terminal lifecycle icons. A generating RUNNING session or a
 * plain WAITING_FOR_INPUT session with no pending prompt stays silent.
 */
export function shouldShowReopenStateIcon(
  state: TaskSessionState,
  foregroundActivity?: ForegroundActivity | null,
  hasPendingClarification = false,
  hasPendingPermission = false,
  parkedOnBackgroundWork = false,
): boolean {
  if (state === "STARTING") return false;
  const canRequestInput = state === "RUNNING" || state === "WAITING_FOR_INPUT";
  if (canRequestInput && (hasPendingClarification || hasPendingPermission)) return true;
  if (canRequestInput && foregroundActivity === "background") return true;
  if (canRequestInput && parkedOnBackgroundWork) return true;
  if (canRequestInput) return false;
  return true;
}

/** Dockview panel id for a session tab — a protocol identifier, not copy. */
function sessionPanelId(id: string): string {
  return `session:${id}`;
}

function resolveAgentInfo(
  session: TaskSession,
  profilesById: Record<string, AgentProfileOption>,
  sessionTitle?: string,
): AgentInfo {
  const profile = session.agent_profile_id ? profilesById[session.agent_profile_id] : null;
  const agentName = profile?.agent_name ?? "";
  const title = sessionTitle || session.name;
  if (title) return { label: title, agentName };
  if (!profile) return { label: t("task:unknownAgent"), agentName: "" };
  const parts = profile.label.split(" \u2022 ");
  return { label: parts[1] || parts[0] || profile.label, agentName };
}

/**
 * Renders session items inside the + dropdown menu.
 * Each item shows session number, agent label, primary star, and state icon.
 * Clicking focuses an existing tab or re-opens a closed one.
 */
export function SessionReopenMenuItems({
  taskId,
  groupId,
  onNewSession,
}: {
  taskId: string;
  groupId?: string;
  /**
   * Click handler for the leading "New Agent" item rendered as the
   * first row under the section label. Omit to hide the row.
   */
  onNewSession?: () => void;
}) {
  const { t } = useTranslation();
  const { sessions } = useTaskSessions(taskId);
  const api = useDockviewStore((s) => s.api);
  const centerGroupId = useDockviewStore((s) => s.centerGroupId);
  const agentProfiles = useAppStore((s) => s.agentProfiles.items);
  const primarySessionId = useAppStore((s) => {
    const task = s.kanban.tasks.find((t: { id: string }) => t.id === taskId);
    return task?.primarySessionId ?? null;
  });

  const profilesById = useMemo(
    () => Object.fromEntries(agentProfiles.map((p: AgentProfileOption) => [p.id, p])),
    [agentProfiles],
  );

  const sortedSessions = useMemo(
    () =>
      [...sessions].sort(
        (a, b) => new Date(a.started_at).getTime() - new Date(b.started_at).getTime(),
      ),
    [sessions],
  );
  const sessionTitles = useSessionTitles(sortedSessions);

  const handleClick = useCallback(
    (sessionId: string, label: string, groupId?: string) => {
      if (!api) return;
      // Reopening a session within the same task = same env, so the env switch
      // action no-ops naturally. We just create the chat panel.
      markSessionTabUserActivationIntent(sessionId);
      clearHiddenSessionPanel(api, sessionId);
      addSessionPanel(api, groupId ?? centerGroupId, sessionId, label);
    },
    [api, centerGroupId],
  );

  // Render the section even when there are no sessions yet — the leading
  // "New Agent" row should still be reachable from the menu. Hide the
  // whole block only when neither the create handler nor any sessions
  // are present (e.g. unmounted contexts).
  if (sortedSessions.length === 0 && !onNewSession) return null;

  return (
    <>
      <DropdownMenuLabel className="text-xs text-muted-foreground">
        {t("common:agents")}
      </DropdownMenuLabel>
      {onNewSession && (
        <DropdownMenuItem
          onClick={onNewSession}
          className="cursor-pointer text-xs gap-1.5"
          data-testid="new-session-button"
        >
          <IconMessagePlus className="h-3.5 w-3.5 shrink-0" />
          <span className="flex-1 truncate">{t("task:newAgent")}</span>
        </DropdownMenuItem>
      )}
      {sortedSessions.map((session, index) => {
        const panelId = sessionPanelId(session.id);
        return (
          <SessionReopenMenuItem
            key={session.id}
            session={session}
            info={resolveAgentInfo(session, profilesById, sessionTitles[session.id])}
            index={index}
            isPrimary={session.id === primarySessionId}
            isOpen={Boolean(api?.getPanel(panelId))}
            onClick={handleClick}
            groupId={groupId}
          />
        );
      })}
      <DropdownMenuSeparator />
    </>
  );
}

// One reopen-menu row. Split into its own component so each row can read its
// session's loaded-or-projected "needs me" flags
// via the useSessionPendingInput hook without violating the rules of hooks
// inside the sessions map.
function SessionReopenMenuItem({
  session,
  info,
  index,
  isPrimary,
  isOpen,
  onClick,
  groupId,
}: {
  session: TaskSession;
  info: AgentInfo;
  index: number;
  isPrimary: boolean;
  isOpen: boolean;
  onClick: (sessionId: string, label: string, groupId?: string) => void;
  groupId?: string;
}) {
  const pending = useSessionPendingInput(session.id);
  return (
    <DropdownMenuItem
      onClick={() => onClick(session.id, info.label, groupId)}
      className={`cursor-pointer text-xs gap-1.5 ${isOpen ? "opacity-50" : ""}`}
      data-testid={`reopen-session-${session.id}`}
    >
      <span
        data-testid={`reopen-session-seq-${index + 1}`}
        className="shrink-0 text-[11px] font-medium leading-none text-muted-foreground bg-foreground/10 rounded px-1.5 py-0.5"
      >
        #{index + 1}
      </span>
      {info.agentName && <AgentLogo agentName={info.agentName} size={14} className="shrink-0" />}
      <span className="flex-1 truncate">{info.label}</span>
      {isPrimary && <IconStar className="h-3 w-3 fill-foreground/50 stroke-0 shrink-0" />}
      {shouldShowReopenStateIcon(
        session.state,
        session.foreground_activity,
        pending.clarification,
        pending.permission,
        session.parked_on_background_work,
      ) && (
        <span className="shrink-0">
          {getSessionStateIcon(session.state, "h-3 w-3", {
            foregroundActivity: session.foreground_activity,
            hasPendingClarification: pending.clarification,
            hasPendingPermission: pending.permission,
            parkedOnBackgroundWork: session.parked_on_background_work,
          })}
        </span>
      )}
    </DropdownMenuItem>
  );
}
