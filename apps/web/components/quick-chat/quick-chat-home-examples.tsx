import { useTranslation } from "react-i18next";
import { Button } from "@kandev/ui/button";
import { useAppStore } from "@/components/state-provider";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { useVisualViewportOffset } from "@/hooks/use-visual-viewport-offset";
import { isQuickChatSetupSessionId } from "@/lib/state/slices/ui/quick-chat-session";
import { useChatCard } from "@/lib/plugins/chat-card-read-model";

const EXAMPLES = [
  "settings:workspaceHomeExampleTodo",
  "settings:workspaceHomeExampleBoard",
  "settings:workspaceHomeExampleStandup",
] as const;

function useMobileKeyboardOpen(): boolean {
  const { isMobile } = useResponsiveBreakpoint();
  const { keyboardOpen } = useVisualViewportOffset();
  return isMobile && keyboardOpen;
}

export function QuickChatHomeExamples({
  workspaceId,
  message,
  hasAvailableAgent,
  onSelect,
}: {
  workspaceId: string;
  message: string;
  hasAvailableAgent: boolean;
  onSelect: (message: string) => void;
}) {
  const { t } = useTranslation();
  const mobileKeyboardOpen = useMobileKeyboardOpen();
  const snapshot = useChatCard();
  const sessions = useAppStore((state) => state.quickChat?.sessions);
  const chatListLoaded = useAppStore(
    (state) => state.quickChat?.selectionReadyByWorkspace[workspaceId] === true,
  );
  const cards = (snapshot.cards ?? (snapshot.phase === "empty" ? [] : [snapshot])).filter(
    (card) => card.phase !== "empty",
  );
  const cardStateLoaded = snapshot.workspaceId === workspaceId && snapshot.state !== null;
  const hasRecentChat =
    sessions?.some(
      (session) =>
        session.workspaceId === workspaceId &&
        (session.kind ?? "chat") === "chat" &&
        Boolean(session.taskId) &&
        !isQuickChatSetupSessionId(session.sessionId),
    ) ?? false;

  if (
    !hasAvailableAgent ||
    mobileKeyboardOpen ||
    message.trim() ||
    !chatListLoaded ||
    !cardStateLoaded ||
    snapshot.loadFailed ||
    snapshot.accessRefused ||
    hasRecentChat ||
    cards.length > 0
  ) {
    return null;
  }

  return (
    <div
      role="group"
      aria-label={t("settings:workspaceHomeExamples")}
      data-testid="workspace-home-examples"
      className="mt-3 flex flex-wrap items-center justify-center gap-2 md:flex-nowrap"
    >
      {EXAMPLES.map((key) => {
        const prompt = t(key);
        return (
          <Button
            key={key}
            type="button"
            variant="outline"
            size="sm"
            className="control-face max-md:-my-1.5 rounded-full px-3 text-muted-foreground hover:text-foreground [@media(pointer:coarse)]:h-11 [@media(pointer:coarse)]:min-h-11"
            onClick={() => onSelect(prompt)}
          >
            {prompt}
          </Button>
        );
      })}
    </div>
  );
}
