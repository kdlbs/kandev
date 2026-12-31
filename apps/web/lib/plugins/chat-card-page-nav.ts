import { pluginRegistry } from "./registry";
import type { ChatCardSnapshot } from "./chat-card-types";

export const CHAT_CARD_PAGE_OWNER = "kandev-card-page";
export type ChatCardPageContext = { account: string; workspaceId: string | null };
export type ChatCardPageNavState = { context: ChatCardPageContext | null };
const defaultNavState: ChatCardPageNavState = { context: null };

function sameContext(left: ChatCardPageContext | null, right: ChatCardPageContext): boolean {
  return left?.account === right.account && left.workspaceId === right.workspaceId;
}

function registerPages(snapshot: ChatCardSnapshot): void {
  const cards = snapshot.cards ?? (snapshot.id ? [snapshot] : []);
  const pages = cards.filter((card) => card.page && card.card && card.id);
  pluginRegistry.runAtomicMutation(() => {
    pluginRegistry.unregisterPlugin(CHAT_CARD_PAGE_OWNER);
    for (const card of pages) {
      pluginRegistry.registerNavItem(CHAT_CARD_PAGE_OWNER, {
        id: card.id!,
        label: card.title ?? card.card!.title,
        path: `/pages/${encodeURIComponent(card.id!)}`,
        ...(card.card?.data === "tasks" ? { icon: "checklist" } : {}),
      });
    }
  });
}

export function updateChatCardPageNav(
  snapshot: ChatCardSnapshot,
  context: ChatCardPageContext,
  navState: ChatCardPageNavState = defaultNavState,
): void {
  const changedContext = !sameContext(navState.context, context);
  if (changedContext || snapshot.accessRefused) {
    pluginRegistry.unregisterPlugin(CHAT_CARD_PAGE_OWNER);
    navState.context = context;
    return;
  }
  if (snapshot.accountId != null && snapshot.accountId !== context.account) {
    pluginRegistry.unregisterPlugin(CHAT_CARD_PAGE_OWNER);
    return;
  }
  if (snapshot.accessRefused || snapshot.workspaceId !== context.workspaceId || !snapshot.state)
    return;
  registerPages(snapshot);
}

export function clearChatCardPageNav(): void {
  pluginRegistry.unregisterPlugin(CHAT_CARD_PAGE_OWNER);
  defaultNavState.context = null;
}
