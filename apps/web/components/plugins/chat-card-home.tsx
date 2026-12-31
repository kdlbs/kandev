"use client";

import { useEffect, useState, type ReactNode, type RefObject } from "react";
import { useTranslation } from "react-i18next";
import { IconChevronRight } from "@tabler/icons-react";
import { cn } from "@kandev/ui/utils";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  dismissRemovedCard,
  retryChatCard,
  undoChatCard,
  useChatCard,
  type ChatCardSnapshot,
} from "@/lib/plugins/chat-card";
import { ChatCardPanel } from "./chat-card-panel";

const HOME_COLUMN =
  "relative mx-auto w-full max-w-2xl [@media(min-height:561px)]:mt-[max(-16dvh,calc(-1*var(--home-error,0px)))]";
const HOME_COLUMN_WITH_CARD = cn(HOME_COLUMN, "md:max-w-6xl");
const RECENT_POSITION = "absolute inset-x-0 top-full mt-6 md:[@media(max-height:560px)]:static";

type ChatCardHomeColumnProps = {
  columnRef: RefObject<HTMLDivElement | null>;
  workspaceId: string;
  keyboardOpen: boolean;
  body: ReactNode;
  recent: ReactNode;
};

function focusHomeComposer(): void {
  const composer = document.querySelector<HTMLElement>('[data-testid="workspace-home-composer"]');
  const target = composer?.querySelector<HTMLElement>(
    "textarea, input, [contenteditable='true'], button",
  );
  (target ?? composer)?.focus();
}

function PhoneCardRow({ snapshot, onOpen }: { snapshot: ChatCardSnapshot; onOpen: () => void }) {
  const { t } = useTranslation("plugins");
  const title = snapshot.title ?? "";
  return (
    <button
      type="button"
      data-testid="chat-card-row"
      aria-label={t("chatCardOpenCard", { title })}
      onClick={onOpen}
      className="flex min-h-11 w-full cursor-pointer items-center justify-between gap-3 rounded-md border border-border bg-card px-4 py-2 text-start text-sm font-medium text-card-foreground hover:bg-accent hover:text-accent-foreground"
    >
      <span className="min-w-0 truncate">{title}</span>
      <IconChevronRight className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
    </button>
  );
}

/** Places the live chat card beside chat on desktop and in flow on a phone. */
export function ChatCardHomeColumn({
  columnRef,
  workspaceId,
  keyboardOpen,
  body,
  recent,
}: ChatCardHomeColumnProps) {
  const snapshot = useChatCard();
  const { isMobile } = useResponsiveBreakpoint();
  const [openCardId, setOpenCardId] = useState<string | null>(null);
  useEffect(() => {
    if (!isMobile || snapshot.phase !== "live") setOpenCardId(null);
  }, [isMobile, snapshot.phase]);
  const owned = snapshot.workspaceId === null || snapshot.workspaceId === workspaceId;
  const active = owned && snapshot.phase !== "empty";
  if (!active) {
    return (
      <div ref={columnRef} data-home-column="" className={HOME_COLUMN}>
        {body}
        {!keyboardOpen && <div className={RECENT_POSITION}>{recent}</div>}
      </div>
    );
  }
  const onUndo = () => void undoChatCard();
  const onRetry = () => retryChatCard();
  const onBackToChat = () => {
    dismissRemovedCard();
    focusHomeComposer();
  };
  const liveId = snapshot.phase === "live" ? (snapshot.card?.id ?? null) : null;
  const fullViewOpen = isMobile && liveId !== null && openCardId === liveId;
  if (fullViewOpen) {
    return (
      <div ref={columnRef} data-home-column="" className={HOME_COLUMN}>
        {body}
        <div
          data-testid="chat-card-full-view"
          className="fixed inset-0 z-50 flex flex-col overflow-y-auto bg-background px-4 pt-[max(1rem,env(safe-area-inset-top))] pb-[max(1rem,env(safe-area-inset-bottom))]"
        >
          <ChatCardPanel
            snapshot={snapshot}
            variant="phone-full"
            onBack={() => setOpenCardId(null)}
            onUndo={onUndo}
            onRetry={onRetry}
            onBackToChat={onBackToChat}
          />
        </div>
      </div>
    );
  }
  if (isMobile) {
    return (
      <div ref={columnRef} data-home-column="" className={HOME_COLUMN}>
        {body}
        <div className="mt-6">
          {liveId !== null ? (
            <PhoneCardRow snapshot={snapshot} onOpen={() => setOpenCardId(liveId)} />
          ) : (
            <ChatCardPanel
              snapshot={snapshot}
              variant="phone"
              onUndo={onUndo}
              onRetry={onRetry}
              onBackToChat={onBackToChat}
            />
          )}
        </div>
        {!keyboardOpen && <div className={RECENT_POSITION}>{recent}</div>}
      </div>
    );
  }
  return (
    <div ref={columnRef} data-home-column="" className={HOME_COLUMN_WITH_CARD}>
      <div className="grid grid-cols-2 items-start gap-6">
        <div className="relative min-w-0">
          {body}
          {!keyboardOpen && <div className={RECENT_POSITION}>{recent}</div>}
        </div>
        <ChatCardPanel
          snapshot={snapshot}
          variant="desktop"
          onUndo={onUndo}
          onRetry={onRetry}
          onBackToChat={onBackToChat}
        />
      </div>
    </div>
  );
}
