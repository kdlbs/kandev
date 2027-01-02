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
import { useResponsiveBreakpoint } from "@/hooks/use-responsive-breakpoint";
import { usePathname, useRouter } from "@/lib/routing/client-router";
import {
  allowChatCard,
  declineChatCard,
  dismissRemovedCard,
  removeChatCard,
  reorderChatCard,
  retryChatCard,
  setChatCardHomeHidden,
  setChatCardPage,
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
      className="flex min-h-11 w-full cursor-pointer items-center justify-between gap-3 rounded-md border border-border bg-card px-4 py-2 text-start text-sm font-medium text-card-foreground hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
    >
      <span className="min-w-0 truncate">{title}</span>
      <IconChevronRight className="h-4 w-4 shrink-0 text-muted-foreground" aria-hidden="true" />
    </button>
  );
}

type CardActions = {
  onUndo: () => void;
  onRemove: () => void;
  onSetPage: (page: boolean) => void;
  onSetHomeHidden: (hidden: boolean) => void;
  onRetry: () => void;
  onAllow: () => void;
  onDecline: () => void;
  onBackToChat: () => void;
};

type SetPage = (id: string, page: boolean) => void;

function actionsFor(cardId: string | undefined, setPage: SetPage): CardActions {
  return {
    onUndo: () => void undoChatCard(cardId),
    onRemove: () => void removeChatCard(cardId),
    onSetPage: (page) => cardId && setPage(cardId, page),
    onSetHomeHidden: (hidden) => cardId && void setChatCardHomeHidden(cardId, hidden),
    onRetry: () => retryChatCard(cardId),
    onAllow: () => void allowChatCard(cardId),
    onDecline: () => void declineChatCard(cardId),
    onBackToChat: () => {
      dismissRemovedCard(cardId);
      focusHomeComposer();
    },
  };
}

function cardIdentity(card: ChatCardSnapshot): string | undefined {
  return card.id ?? card.card?.id;
}

function cardKey(card: ChatCardSnapshot, index: number): string {
  const id = cardIdentity(card);
  return id || `card-${index}`;
}

function isReorderableCard(card: ChatCardSnapshot): boolean {
  return Boolean(card.phase !== "removed" && cardIdentity(card) && (card.card || card.pending));
}

function reorderMeta(cards: ChatCardSnapshot[], card: ChatCardSnapshot) {
  if (!isReorderableCard(card)) return { canReorder: false, index: -1, count: 0 };
  const reorderable = cards.filter(isReorderableCard);
  const index = reorderable.indexOf(card);
  return { canReorder: reorderable.length > 1 && index >= 0, index, count: reorderable.length };
}

function CardPanel({
  card,
  variant,
  onBack,
  setPage,
  cards,
}: {
  card: ChatCardSnapshot;
  variant: "desktop" | "phone" | "phone-full";
  onBack?: () => void;
  setPage: SetPage;
  cards: ChatCardSnapshot[];
}) {
  const id = cardIdentity(card);
  const { canReorder, index, count } = reorderMeta(cards, card);
  return (
    <ChatCardPanel
      snapshot={card}
      variant={variant}
      onBack={onBack}
      {...actionsFor(id, setPage)}
      {...(canReorder && id
        ? {
            canMoveUp: index > 0,
            canMoveDown: index < count - 1,
            onMoveUp: () => void reorderChatCard(id, "up"),
            onMoveDown: () => void reorderChatCard(id, "down"),
          }
        : {})}
    />
  );
}

function CompactContent({
  cards,
  isMobile,
  openCardId,
  setOpenCardId,
  keyboardOpen,
  body,
  recent,
  setPage,
}: {
  cards: ChatCardSnapshot[];
  isMobile: boolean;
  openCardId: string | null;
  setOpenCardId: (id: string | null) => void;
  keyboardOpen: boolean;
  body: ReactNode;
  recent: ReactNode;
  setPage: SetPage;
}) {
  const openCardIndex = cards.findIndex(
    (card) => card.phase === "live" && cardIdentity(card) === openCardId,
  );
  const openCard = openCardIndex >= 0 ? cards[openCardIndex] : undefined;
  return (
    <div className="relative mx-auto w-full max-w-2xl">
      {body}
      <div className="mt-6 flex flex-col gap-3">
        {cards.map((card, index) => {
          const id = cardIdentity(card);
          return card.phase === "live" && id ? (
            <PhoneCardRow
              key={cardKey(card, index)}
              snapshot={card}
              onOpen={() => setOpenCardId(id)}
            />
          ) : (
            <CardPanel
              key={cardKey(card, index)}
              card={card}
              variant={isMobile ? "phone" : "desktop"}
              setPage={setPage}
              cards={cards}
            />
          );
        })}
      </div>
      {openCard ? (
        <div
          data-testid="chat-card-full-view"
          className="fixed inset-0 z-50 flex flex-col overflow-y-auto bg-background pt-[max(1rem,env(safe-area-inset-top))] pb-[max(1rem,env(safe-area-inset-bottom))]"
        >
          <CardPanel
            card={openCard}
            variant="phone-full"
            onBack={() => setOpenCardId(null)}
            setPage={setPage}
            cards={cards}
          />
        </div>
      ) : null}
      {!keyboardOpen && <div className={RECENT_POSITION}>{recent}</div>}
    </div>
  );
}

function WideContent({
  cards,
  keyboardOpen,
  body,
  recent,
  setPage,
}: {
  cards: ChatCardSnapshot[];
  keyboardOpen: boolean;
  body: ReactNode;
  recent: ReactNode;
  setPage: SetPage;
}) {
  return (
    <div className="relative mx-auto w-full max-w-[63.5rem]">
      <div className="relative w-full max-w-2xl min-w-0">
        {body}
        {!keyboardOpen && <div className={RECENT_POSITION}>{recent}</div>}
      </div>
      <div className="absolute top-0 right-0 flex w-80 flex-col gap-3" data-testid="chat-card-side">
        {cards.map((card, index) => (
          <CardPanel
            key={cardKey(card, index)}
            card={card}
            variant="desktop"
            setPage={setPage}
            cards={cards}
          />
        ))}
      </div>
    </div>
  );
}

/** Places the live chat cards beside chat on wide containers and in flow below it otherwise. */
export function ChatCardHomeColumn({
  columnRef,
  workspaceId,
  keyboardOpen,
  body,
  recent,
}: ChatCardHomeColumnProps) {
  const snapshot = useChatCard();
  const router = useRouter();
  const pathname = usePathname();
  const { isMobile } = useResponsiveBreakpoint();
  const cards = (snapshot.cards ?? (snapshot.phase === "empty" ? [] : [snapshot])).filter(
    (card) => card.phase !== "empty" && !(card.homeHidden && card.page),
  );
  const owned = snapshot.workspaceId === null || snapshot.workspaceId === workspaceId;
  const active = owned && cards.length > 0;
  const currentLocation = useRef({ pathname, workspaceId });
  currentLocation.current = { pathname, workspaceId };
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const setPage: SetPage = (id, page) => {
    const requestedWorkspaceId = workspaceId;
    void setChatCardPage(id, page).then((accepted) => {
      const location = currentLocation.current;
      if (
        page &&
        accepted &&
        mounted.current &&
        location.pathname === "/" &&
        location.workspaceId === requestedWorkspaceId
      ) {
        router.push(`/pages/${encodeURIComponent(id)}`);
      }
    });
  };
  const wide = useWideContainer(columnRef, active);
  const compact = isMobile || !wide;
  const [openCardId, setOpenCardId] = useState<string | null>(null);
  const wasActive = useRef(false);
  const liveKey = cards
    .filter((card) => card.phase === "live")
    .map((card) => cardIdentity(card) ?? "")
    .join("|");
  useEffect(() => {
    if (!compact) setOpenCardId(null);
    else if (openCardId && !liveKey.split("|").includes(openCardId)) setOpenCardId(null);
  }, [compact, liveKey, openCardId]);
  useEffect(() => {
    if (wasActive.current && !active) focusHomeComposer();
    wasActive.current = active;
  }, [active]);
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
        cards={cards}
        isMobile={isMobile}
        openCardId={openCardId}
        setOpenCardId={setOpenCardId}
        keyboardOpen={keyboardOpen}
        body={body}
        recent={recent}
        setPage={setPage}
      />
    );
  } else {
    content = (
      <WideContent
        cards={cards}
        keyboardOpen={keyboardOpen}
        body={body}
        recent={recent}
        setPage={setPage}
      />
    );
  }
  return (
    <div ref={columnRef} data-home-column="" className={active ? HOME_COLUMN_ROOT : HOME_COLUMN}>
      {content}
    </div>
  );
}
