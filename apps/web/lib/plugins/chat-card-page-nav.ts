import { pluginRegistry } from "./registry";
import type { ChatCardSnapshot } from "./chat-card-types";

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
    .filter((card) => card.page && card.card && card.id)
    .map((card) => ({
      id: card.id!,
      title: card.title ?? card.card!.title,
      ...(card.card?.data === "tasks" ? { icon: "checklist" as const } : {}),
    }));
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
