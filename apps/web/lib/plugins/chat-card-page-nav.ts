import { pluginRegistry } from "./registry";
import { normalizeCardEntries, type ChatCardSnapshot } from "./chat-card-types";
import { cardReadsTasks } from "./chat-card-data-access";

export const CHAT_CARD_PAGE_OWNER = "kandev-card-page";
export type ChatCardPageContext = { account: string; workspaceId: string | null };
type RegisteredPage = { id: string; title: string; icon?: "checklist" };
export type ChatCardPageNavState = {
  context: ChatCardPageContext | null;
  pages: RegisteredPage[];
};
const defaultNavState: ChatCardPageNavState = { context: null, pages: [] };

function sameContext(left: ChatCardPageContext | null, right: ChatCardPageContext): boolean {
  return left?.account === right.account && left.workspaceId === right.workspaceId;
}

export function isChatCardPageNavLoading(
  snapshot: ChatCardSnapshot,
  context: ChatCardPageContext,
): boolean {
  if (!context.workspaceId || snapshot.accessRefused) return false;
  if (snapshot.workspaceId !== context.workspaceId) return true;
  if (snapshot.accountId != null && snapshot.accountId !== context.account) return true;
  return snapshot.state === null;
}

function pagesFromSnapshot(snapshot: ChatCardSnapshot): RegisteredPage[] {
  const cards = snapshot.cards ?? (snapshot.id ? [snapshot] : []);
  return cards
    .filter(
      (card) =>
        card.page &&
        !card.pageRemoved &&
        !card.removed &&
        card.phase !== "removed" &&
        card.card &&
        card.id,
    )
    .map((card) => ({
      id: card.id!,
      title: card.title ?? card.card!.title,
      ...(cardReadsTasks(card.card?.data) ? { icon: "checklist" as const } : {}),
    }));
}

export type ChatCardPageStartState = "loading" | "available" | "unavailable";

function hasAvailablePage(snapshot: ChatCardSnapshot, id: string): boolean {
  const entry =
    snapshot.cards?.find((card) => card.id === id) ?? (snapshot.id === id ? snapshot : null);
  if (
    !entry ||
    entry.page !== true ||
    entry.pageRemoved ||
    entry.removed ||
    entry.phase === "removed"
  ) {
    return false;
  }
  const saved = normalizeCardEntries(snapshot.state).find((card) => card.id === id);
  return Boolean(entry.card || saved?.card || saved?.pending);
}

export function resolveChatCardPageStart(
  snapshot: ChatCardSnapshot,
  id: string,
  context: ChatCardPageContext,
): ChatCardPageStartState {
  if (!context.workspaceId || snapshot.accessRefused) return "unavailable";
  if (isChatCardPageNavLoading(snapshot, context)) return "loading";
  if (snapshot.workspaceId !== context.workspaceId) return "unavailable";
  if (snapshot.accountId != null && snapshot.accountId !== context.account) return "unavailable";
  return hasAvailablePage(snapshot, id) ? "available" : "unavailable";
}

function samePages(left: RegisteredPage[], right: RegisteredPage[]): boolean {
  return (
    left.length === right.length &&
    left.every((page, index) => {
      const next = right[index];
      return next && page.id === next.id && page.title === next.title && page.icon === next.icon;
    })
  );
}

function unregisterPages(navState: ChatCardPageNavState): void {
  if (navState.pages.length > 0) pluginRegistry.unregisterPlugin(CHAT_CARD_PAGE_OWNER);
  navState.pages = [];
}

function registerPages(snapshot: ChatCardSnapshot, navState: ChatCardPageNavState): void {
  const pages = pagesFromSnapshot(snapshot);
  if (samePages(navState.pages, pages)) return;
  pluginRegistry.runAtomicMutation(() => {
    pluginRegistry.unregisterPlugin(CHAT_CARD_PAGE_OWNER);
    for (const card of pages) {
      pluginRegistry.registerNavItem(CHAT_CARD_PAGE_OWNER, {
        id: card.id,
        label: card.title,
        path: `/pages/${encodeURIComponent(card.id)}`,
        ...(card.icon ? { icon: card.icon } : {}),
      });
    }
  });
  navState.pages = pages;
}

export function updateChatCardPageNav(
  snapshot: ChatCardSnapshot,
  context: ChatCardPageContext,
  navState: ChatCardPageNavState = defaultNavState,
): void {
  const changedContext = !sameContext(navState.context, context);
  if (changedContext || snapshot.accessRefused) {
    unregisterPages(navState);
    navState.context = context;
    return;
  }
  if (snapshot.accountId != null && snapshot.accountId !== context.account) {
    unregisterPages(navState);
    return;
  }
  if (snapshot.accessRefused || snapshot.workspaceId !== context.workspaceId || !snapshot.state)
    return;
  registerPages(snapshot, navState);
}

export function clearChatCardPageNav(): void {
  pluginRegistry.unregisterPlugin(CHAT_CARD_PAGE_OWNER);
  defaultNavState.pages = [];
  defaultNavState.context = null;
}
