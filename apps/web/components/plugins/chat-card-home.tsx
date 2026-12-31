"use client";

import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ReactNode,
  type RefObject,
} from "react";
import { useTranslation } from "react-i18next";
import { IconChevronRight } from "@tabler/icons-react";
import { cn } from "@kandev/ui/utils";
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import {
  allowChatCard,
  declineChatCard,
  dismissRemovedCard,
  removeChatCard,
  retryChatCard,
  undoChatCard,
  useChatCard,
  type ChatCardSnapshot,
} from "@/lib/plugins/chat-card";
import { focusHomeComposer } from "@/lib/plugins/chat-card-focus";
import { ChatCardPanel } from "./chat-card-panel";

const WIDE_MIN_WIDTH = 1016;
const HOME_COLUMN =
  "relative mx-auto w-full max-w-2xl [@media(min-height:561px)]:mt-[max(-16dvh,calc(-1*var(--home-error,0px)))]";
const HOME_COLUMN_ROOT =
  "relative mx-auto w-full [@media(min-height:561px)]:mt-[max(-16dvh,calc(-1*var(--home-error,0px)))]";
const RECENT_POSITION = "absolute inset-x-0 top-full mt-6 md:[@media(max-height:560px)]:static";

type ChatCardHomeColumnProps = {
  columnRef: RefObject<HTMLDivElement | null>;
  workspaceId: string;
  keyboardOpen: boolean;
  body: ReactNode;
  recent: ReactNode;
};

function useWideContainer(ref: RefObject<HTMLDivElement | null>, active: boolean): boolean {
  const [wide, setWide] = useState(false);
  useLayoutEffect(() => {
    const element = ref.current;
    if (!element) return;
    const update = () => setWide(active && element.clientWidth >= WIDE_MIN_WIDTH);
    update();
    if (!active) return;
    if (typeof ResizeObserver === "undefined") {
      window.addEventListener("resize", update);
      return () => window.removeEventListener("resize", update);
    }
    const observer = new ResizeObserver(update);
    observer.observe(element);
    return () => observer.disconnect();
  }, [ref, active]);
  return wide;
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

type CardActions = {
  onUndo: () => void;
  onRemove: () => void;
  onRetry: () => void;
  onAllow: () => void;
  onDecline: () => void;
  onBackToChat: () => void;
};

function CompactContent({
  snapshot,
  liveId,
  isMobile,
  openCardId,
  setOpenCardId,
  keyboardOpen,
  body,
  recent,
  actions,
}: {
  snapshot: ChatCardSnapshot;
  liveId: string | null;
  isMobile: boolean;
  openCardId: string | null;
  setOpenCardId: (id: string | null) => void;
  keyboardOpen: boolean;
  body: ReactNode;
  recent: ReactNode;
  actions: CardActions;
}) {
  if (liveId !== null && openCardId === liveId) {
    return (
      <div className="relative mx-auto w-full max-w-2xl">
        {body}
        <div
          data-testid="chat-card-full-view"
          className="fixed inset-0 z-50 flex flex-col overflow-y-auto bg-background pt-[max(1rem,env(safe-area-inset-top))] pb-[max(1rem,env(safe-area-inset-bottom))]"
        >
          <ChatCardPanel
            snapshot={snapshot}
            variant="phone-full"
            onBack={() => setOpenCardId(null)}
            onUndo={actions.onUndo}
            onRemove={actions.onRemove}
            onRetry={actions.onRetry}
            onAllow={actions.onAllow}
            onDecline={actions.onDecline}
            onBackToChat={actions.onBackToChat}
          />
        </div>
      </div>
    );
  }
  return (
    <div className="relative mx-auto w-full max-w-2xl">
      {body}
      <div className="mt-6">
        {liveId !== null ? (
          <PhoneCardRow snapshot={snapshot} onOpen={() => setOpenCardId(liveId)} />
        ) : (
          <ChatCardPanel
            snapshot={snapshot}
            variant={isMobile ? "phone" : "desktop"}
            onUndo={actions.onUndo}
            onRemove={actions.onRemove}
            onRetry={actions.onRetry}
            onAllow={actions.onAllow}
            onDecline={actions.onDecline}
            onBackToChat={actions.onBackToChat}
          />
        )}
      </div>
      {!keyboardOpen && <div className={RECENT_POSITION}>{recent}</div>}
    </div>
  );
}

function WideContent({
  snapshot,
  keyboardOpen,
  body,
  recent,
  actions,
}: {
  snapshot: ChatCardSnapshot;
  keyboardOpen: boolean;
  body: ReactNode;
  recent: ReactNode;
  actions: CardActions;
}) {
  return (
    <div className="mx-auto flex w-full max-w-[63.5rem] items-start justify-center gap-6">
      <div className="relative w-full max-w-2xl min-w-0 shrink-0">
        {body}
        {!keyboardOpen && <div className={RECENT_POSITION}>{recent}</div>}
      </div>
      <div className="w-80 shrink-0" data-testid="chat-card-side">
        <ChatCardPanel
          snapshot={snapshot}
          variant="desktop"
          onUndo={actions.onUndo}
          onRemove={actions.onRemove}
          onRetry={actions.onRetry}
          onAllow={actions.onAllow}
          onDecline={actions.onDecline}
          onBackToChat={actions.onBackToChat}
        />
      </div>
    </div>
  );
}

/** Places the live chat card beside chat on wide containers and in flow below it otherwise. */
export function ChatCardHomeColumn({
  columnRef,
  workspaceId,
  keyboardOpen,
  body,
  recent,
}: ChatCardHomeColumnProps) {
  const snapshot = useChatCard();
  const { isMobile } = useResponsiveBreakpoint();
  const owned = snapshot.workspaceId === null || snapshot.workspaceId === workspaceId;
  const active = owned && snapshot.phase !== "empty";
  const wide = useWideContainer(columnRef, active);
  const compact = isMobile || !wide;
  const [openCardId, setOpenCardId] = useState<string | null>(null);
  const wasActive = useRef(false);
  const liveId = snapshot.phase === "live" ? (snapshot.card?.id ?? null) : null;
  useEffect(() => {
    if (!compact || snapshot.phase !== "live") setOpenCardId(null);
  }, [compact, snapshot.phase]);
  useEffect(() => {
    if (wasActive.current && !active) focusHomeComposer();
    wasActive.current = active;
  }, [active]);
  const actions: CardActions = {
    onUndo: () => void undoChatCard(),
    onRemove: () => void removeChatCard(),
    onRetry: () => retryChatCard(),
    onAllow: () => void allowChatCard(),
    onDecline: () => void declineChatCard(),
    onBackToChat: () => {
      dismissRemovedCard();
      focusHomeComposer();
    },
  };
  let content: ReactNode;
  if (!active) {
    content = (
      <>
        {body}
        {!keyboardOpen && <div className={RECENT_POSITION}>{recent}</div>}
      </>
    );
  } else if (compact) {
    content = (
      <CompactContent
        snapshot={snapshot}
        liveId={liveId}
        isMobile={isMobile}
        openCardId={openCardId}
        setOpenCardId={setOpenCardId}
        keyboardOpen={keyboardOpen}
        body={body}
        recent={recent}
        actions={actions}
      />
    );
  } else {
    content = (
      <WideContent
        snapshot={snapshot}
        keyboardOpen={keyboardOpen}
        body={body}
        recent={recent}
        actions={actions}
      />
    );
  }
  return (
    <div
      ref={columnRef}
      data-home-column=""
      className={active ? cn(HOME_COLUMN_ROOT, "@container") : HOME_COLUMN}
    >
      {content}
    </div>
  );
}
