import { useMemo, useRef } from "react";
import { useTranslation } from "react-i18next";
import { useAppStore } from "@/components/state-provider";
import { captureQuickChatLauncherFocus } from "@/components/quick-chat/quick-chat-focus";
import { isQuickChatSetupSessionId } from "@/lib/state/slices/ui/quick-chat-session";
import { formatRelativeTime } from "@/lib/i18n/formats";

export function WorkspaceHomeRecentChats({ workspaceId }: { workspaceId: string }) {
  const { t } = useTranslation();
  const sessions = useAppStore((state) => state.quickChat.sessions);
  const taskSessions = useAppStore((state) => state.taskSessions.items);
  const open = useAppStore((state) => state.openQuickChat);
  const returnFocusRef = useRef<HTMLElement | null>(null);
  const recent = useMemo(
    () =>
      sessions
        .filter(
          (session) =>
            session.workspaceId === workspaceId &&
            (session.kind ?? "chat") === "chat" &&
            Boolean(session.taskId) &&
            !isQuickChatSetupSessionId(session.sessionId),
        )
        .map((session) => ({
          ...session,
          time: taskSessions[session.sessionId]?.updated_at,
        }))
        .sort((a, b) => (Date.parse(b.time ?? "") || 0) - (Date.parse(a.time ?? "") || 0))
        .slice(0, 3),
    [sessions, taskSessions, workspaceId],
  );
  if (!recent.length) return null;
  return (
    <ul className="text-sm text-muted-foreground" aria-label={t("settings:workspaceHomeRecent")}>
      {recent.map(({ name, sessionId, agentProfileId, taskId, time }) => {
        const title = name || t("common:commandQuickChat");
        return (
          <li key={sessionId}>
            <button
              type="button"
              data-testid="workspace-home-recent-chat"
              title={title}
              className="flex min-h-11 w-full cursor-pointer items-center justify-between gap-4 rounded-md px-2 text-start hover:bg-accent hover:text-accent-foreground md:min-h-9"
              onClick={(event) => {
                returnFocusRef.current = event.currentTarget;
                captureQuickChatLauncherFocus({ returnFocusRef });
                open(sessionId, workspaceId, agentProfileId, "chat", taskId);
              }}
            >
              <span className="truncate">{title}</span>
              {time && (
                <time dateTime={time} className="shrink-0">
                  {formatRelativeTime(time)}
                </time>
              )}
            </button>
          </li>
        );
      })}
    </ul>
  );
}
