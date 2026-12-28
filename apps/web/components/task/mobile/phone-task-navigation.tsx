"use client";

import { useContext, useRef, useState, type ComponentProps } from "react";
import { useTranslation } from "react-i18next";
import { IconChartBar, IconShare } from "@tabler/icons-react";
import { Button } from "@kandev/ui/button";
import { AppNavSheet } from "@/components/navigation/app-nav-sheet";
import { useAppStore } from "@/components/state-provider";
import { useConversationUsage } from "@/hooks/domains/session/use-conversation-usage";
import { useWorkflowUsage } from "@/hooks/domains/session/use-workflow-usage";
import { useSessionSubscriptionUsage } from "@/hooks/domains/session/use-session-subscription-usage";
import { ConversationUsageDrawer, hasConversationUsage } from "../chat/conversation-usage-display";
import { shareableSessionStateClient } from "../share/share-button";
import { ShareDialog } from "../share/share-dialog";
import { PhoneChatSession } from "./phone-chat-session";

type NavigationProps = ComponentProps<typeof AppNavSheet>;
type Action = "usage" | "share";
const row = "min-h-11 w-full justify-start gap-3 px-3 text-sm";

export function PhoneTaskNavigation({
  taskId,
  sessionId,
  ...nav
}: NavigationProps & { taskId?: string | null; sessionId?: string | null }) {
  const chatSession = useContext(PhoneChatSession);
  if (!taskId || !sessionId || sessionId !== chatSession) return <AppNavSheet {...nav} />;
  return <ChatNavigation key={sessionId} taskId={taskId} sessionId={sessionId} nav={nav} />;
}

function ChatNavigation({
  taskId,
  sessionId,
  nav,
}: {
  taskId: string;
  sessionId: string;
  nav: NavigationProps;
}) {
  const sessionState = useAppStore((state) => state.taskSessions.items[sessionId]?.state);
  const usage = useConversationUsage(taskId, sessionId);
  const subscriptionBilling = useSessionSubscriptionUsage(sessionId);
  const canShare = shareableSessionStateClient(sessionState);
  const hasSessionUsage = hasConversationUsage(usage);
  const workflow = useWorkflowUsage(hasSessionUsage ? null : taskId, false);
  const showUsage = hasSessionUsage || (workflow.data?.visit_count ?? 0) > 0;
  const [action, setAction] = useState<Action | null>(null);
  const pending = useRef<Action | null>(null);
  const opener = useRef<HTMLButtonElement | null>(null);

  function select(next: Action, close: () => void) {
    pending.current = next;
    close();
  }
  function onMenuClosed(trigger: HTMLButtonElement | null) {
    const next = pending.current;
    pending.current = null;
    if (!next) return;
    opener.current = trigger;
    setAction(next);
    if (next === "usage") {
      void usage.refresh();
      if (usage.latestTurn) void usage.loadTurnDetail(usage.latestTurn.turn_id);
    }
  }
  function closeFocus(event: Event) {
    event.preventDefault();
    queueMicrotask(() => opener.current?.focus({ preventScroll: true }));
  }
  function onOpenChange(open: boolean) {
    if (!open) setAction(null);
  }

  return (
    <>
      <AppNavSheet
        {...nav}
        onMenuClosed={onMenuClosed}
        taskActions={(close) => {
          const existing =
            typeof nav.taskActions === "function" ? nav.taskActions(close) : nav.taskActions;
          if (!showUsage && !canShare) return existing;
          return (
            <>
              <SessionActions
                canShare={canShare}
                showUsage={showUsage}
                onSelect={(next) => select(next, close)}
              />
              {existing}
            </>
          );
        }}
      />
      <ConversationUsageDrawer
        taskId={taskId}
        open={action === "usage"}
        setOpen={onOpenChange}
        usage={usage}
        subscriptionBilling={subscriptionBilling}
        closeFocus={closeFocus}
      />
      {canShare && (
        <ShareDialog
          open={action === "share"}
          taskId={taskId}
          sessionId={sessionId}
          onOpenChange={onOpenChange}
          onCloseAutoFocus={closeFocus}
        />
      )}
    </>
  );
}

function SessionActions({
  canShare,
  showUsage,
  onSelect,
}: {
  canShare: boolean;
  showUsage: boolean;
  onSelect: (action: Action) => void;
}) {
  const { t } = useTranslation();
  return (
    <div className="flex flex-col">
      {showUsage && (
        <Button
          type="button"
          variant="ghost"
          className={row}
          data-testid="conversation-usage-trigger"
          aria-haspopup="dialog"
          onClick={() => onSelect("usage")}
        >
          <IconChartBar aria-hidden="true" />
          {t("task:conversationUsage.open")}
        </Button>
      )}
      {canShare && (
        <Button
          type="button"
          variant="ghost"
          className={row}
          data-testid="share-task-button"
          aria-label={t("task:shareThisTask")}
          aria-haspopup="dialog"
          onClick={() => onSelect("share")}
        >
          <IconShare aria-hidden="true" />
          {t("task:share")}
        </Button>
      )}
    </div>
  );
}
