import { useSyncExternalStore } from "react";
import { EMPTY_CHAT_CARD_SNAPSHOT, type ChatCardSnapshot } from "./chat-card-types";

const listeners = new Set<() => void>();
let snapshot: ChatCardSnapshot = EMPTY_CHAT_CARD_SNAPSHOT;

export function publishChatCardSnapshot(next: ChatCardSnapshot): void {
  snapshot = next;
  listeners.forEach((listener) => listener());
}

export function subscribeToChatCardSnapshot(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useChatCard(): ChatCardSnapshot {
  return useSyncExternalStore(
    subscribeToChatCardSnapshot,
    () => snapshot,
    () => snapshot,
  );
}
